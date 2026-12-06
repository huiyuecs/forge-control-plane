package main

import (
	"context"
	"flag"
	"github.com/huiyuecs/forge-control-plane/internal/api"
	"github.com/huiyuecs/forge-control-plane/internal/cluster"
	"github.com/huiyuecs/forge-control-plane/internal/provider"
	"github.com/huiyuecs/forge-control-plane/internal/store"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP listen address; loopback by default")
	web := flag.String("web", "web", "static dashboard directory")
	mode := flag.String("mode", "simulation", "simulation or kubernetes")
	kubeconfig := flag.String("kubeconfig", "", "explicit kubeconfig path; empty uses in-cluster credentials in live mode")
	contextName := flag.String("context", "", "kubeconfig context override")
	namespace := flag.String("namespace", "forge-workloads", "dedicated workload namespace")
	region := flag.String("region", "us-west", "the single region served by this cluster")
	containerImage := flag.String("container-image", "nginx:1.27-alpine", "operator-selected HTTP image listening on port 80")
	vmImage := flag.String("vm-image", "quay.io/kubevirt/cirros-container-disk-demo:v1.6.0", "operator-selected KubeVirt container disk")
	interval := flag.Duration("reconcile-interval", 5*time.Second, "background scan and observation interval")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var repository store.Repository = store.New(provider.Simulator{})
	if *mode == "kubernetes" {
		live, err := cluster.Connect(*kubeconfig, *contextName, cluster.Options{Namespace: *namespace, Region: *region, ContainerImage: *containerImage, VMImage: *vmImage})
		if err != nil {
			slog.Error("cluster configuration failed", "error", err)
			os.Exit(1)
		}
		check, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		err = live.Check(check)
		cancel()
		if err != nil {
			slog.Error("cluster readiness failed", "error", err)
			os.Exit(1)
		}
		repository = live
		go live.RunController(ctx, *interval)
	} else if *mode != "simulation" {
		slog.Error("unsupported mode")
		os.Exit(1)
	}
	server := &http.Server{Addr: *addr, Handler: api.New(repository, *web), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		server.Shutdown(shutdown)
	}()
	slog.Info("Forge Control Plane", "url", "http://"+*addr, "mode", repository.Config().Mode)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		slog.Error("server failed", "error", err)
		os.Exit(1)
	}
}
