package main

import (
	"context"
	"flag"
	"github.com/huiyuecs/forge-control-plane/internal/api"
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
	flag.Parse()
	server := &http.Server{Addr: *addr, Handler: api.New(store.New(provider.Simulator{}), *web), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		server.Shutdown(shutdown)
	}()
	slog.Info("Forge Control Plane", "url", "http://"+*addr, "mode", "simulation")
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		slog.Error("server failed", "error", err)
		os.Exit(1)
	}
}
