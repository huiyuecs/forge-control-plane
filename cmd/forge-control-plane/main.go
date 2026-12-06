package main

import (
	"context"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/huiyuecs/forge-control-plane/internal/access"
	"github.com/huiyuecs/forge-control-plane/internal/api"
	"github.com/huiyuecs/forge-control-plane/internal/cluster"
	"github.com/huiyuecs/forge-control-plane/internal/provider"
	"github.com/huiyuecs/forge-control-plane/internal/store"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP listen address; loopback by default")
	web := flag.String("web", "web", "static dashboard directory")
	mode := flag.String("mode", "simulation", "simulation or kubernetes")
	kubeconfig := flag.String("kubeconfig", "", "explicit kubeconfig path; empty uses in-cluster credentials")
	contextName := flag.String("context", "", "kubeconfig context override")
	namespace := flag.String("namespace", "forge-workloads", "dedicated legacy namespace")
	region := flag.String("region", "us-west", "the single region served by this cluster")
	containerImage := flag.String("container-image", "nginx:1.27-alpine", "operator-selected HTTP image listening on port 80")
	vmImage := flag.String("vm-image", "quay.io/kubevirt/cirros-container-disk-demo:v1.6.0", "operator-selected KubeVirt container disk")
	interval := flag.Duration("reconcile-interval", 5*time.Second, "background discovery and observation interval")
	tenantFile := flag.String("tenants", "", "tenant configuration JSON with credential digests; enables authenticated API")
	leaseNamespace := flag.String("lease-namespace", "forge-workloads", "namespace for the shared API/controller writer lease")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	fatal := func(message string, err error) { slog.Error(message, "error", err); os.Exit(1) }
	var handler http.Handler
	lives := []*cluster.Repository{}
	if *mode == "simulation" {
		if *tenantFile != "" {
			fatal("tenant configuration requires Kubernetes mode", nil)
		}
		handler = api.New(store.New(provider.Simulator{}), *web)
	} else if *mode == "kubernetes" {
		connect := func(o cluster.Options) *cluster.Repository {
			live, err := cluster.Connect(*kubeconfig, *contextName, o)
			if err != nil {
				fatal("cluster configuration failed", err)
			}
			check, cancel := context.WithTimeout(ctx, 20*time.Second)
			err = live.Check(check)
			cancel()
			if err != nil {
				fatal("cluster readiness failed", err)
			}
			lives = append(lives, live)
			return live
		}
		options := cluster.Options{Namespace: *namespace, Region: *region, ContainerImage: *containerImage, VMImage: *vmImage}
		if *tenantFile == "" {
			handler = api.New(connect(options), *web)
		} else {
			config, err := access.Read(*tenantFile)
			if err != nil {
				fatal("tenant configuration failed", err)
			}
			handlers := map[string]http.Handler{}
			for _, tenant := range config.Tenants {
				o := options
				o.Namespace = tenant.Namespace
				o.TenantID = tenant.ID
				q := tenant.Quota
				o.Quota = &q
				handlers[tenant.ID] = api.New(connect(o), *web)
			}
			static := http.NewServeMux()
			static.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.Write([]byte(`{"status":"ok"}`))
			})
			static.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
				for _, live := range lives {
					if live.Check(r.Context()) != nil {
						http.Error(w, "tenant repository unavailable", 503)
						return
					}
				}
				w.Header().Set("Content-Type", "application/json")
				w.Write([]byte(`{"status":"ready","mode":"kubernetes"}`))
			})
			static.Handle("GET /", http.FileServer(http.Dir(*web)))
			handler, err = access.New(config, handlers, static)
			if err != nil {
				fatal("tenant routing failed", err)
			}
		}
	} else {
		fatal("unsupported execution mode", nil)
	}
	serve := func(runCtx context.Context) {
		for _, live := range lives {
			go live.RunController(runCtx, *interval)
		}
		gated := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if runCtx.Err() != nil {
				http.Error(w, "writer lease unavailable", 503)
				return
			}
			handler.ServeHTTP(w, r)
		})
		server := &http.Server{Addr: *addr, Handler: gated, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
		done := make(chan struct{})
		defer close(done)
		go func() {
			select {
			case <-runCtx.Done():
				shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				server.Shutdown(shutdown)
			case <-done:
			}
		}()
		slog.Info("Forge Control Plane", "url", "http://"+*addr, "mode", *mode, "tenant_auth", *tenantFile != "")
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			fatal("server failed", err)
		}
	}
	if len(lives) == 0 {
		serve(ctx)
		return
	}
	if err := lives[0].Lead(ctx, *leaseNamespace, serve, func() {
		if ctx.Err() == nil {
			fatal("writer lease lost; stopping to prevent concurrent writers", nil)
		}
	}); err != nil {
		fatal("writer election failed", err)
	}
}
