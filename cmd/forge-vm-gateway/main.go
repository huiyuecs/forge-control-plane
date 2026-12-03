// The gateway is for a trusted guest on a private VM network, not Internet hosting.
package main

import (
	"context"
	"flag"
	"github.com/huiyuecs/forge-control-plane/internal/gateway"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

func main() {
	addr := flag.String("addr", "", "specific private host interface address and port, e.g. 192.168.200.1:8089")
	allow := flag.String("allow-guest", "", "exact guest IP, or comma-separated trusted guest IPs")
	upstream := flag.String("upstream", "http://127.0.0.1:8088", "loopback control-plane origin")
	flag.Parse()
	host, _, err := net.SplitHostPort(*addr)
	ip, ipErr := netip.ParseAddr(host)
	if err != nil || ipErr != nil || !ip.IsPrivate() || ip.IsUnspecified() {
		slog.Error("choose a specific private interface; wildcard/public listeners are rejected")
		os.Exit(1)
	}
	var peers []netip.Addr
	for _, value := range strings.Split(*allow, ",") {
		peer, err := netip.ParseAddr(strings.TrimSpace(value))
		if err != nil {
			slog.Error("invalid guest IP")
			os.Exit(1)
		}
		peers = append(peers, peer)
	}
	handler, err := gateway.New(*upstream, peers)
	if err != nil {
		slog.Error("invalid gateway configuration", "error", err)
		os.Exit(1)
	}
	server := &http.Server{Addr: *addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 * 1024}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		server.Shutdown(shutdown)
	}()
	slog.Info("private VM demo gateway", "address", *addr, "allowed_guests", len(peers), "upstream", *upstream)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		slog.Error("gateway failed", "error", err)
		os.Exit(1)
	}
}
