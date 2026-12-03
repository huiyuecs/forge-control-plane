// Package gateway provides an explicit, peer-restricted private demo bridge.
package gateway

import (
	"errors"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
)

func New(upstream string, peers []netip.Addr) (http.Handler, error) {
	return newWithTransport(upstream, peers, http.DefaultTransport)
}
func newWithTransport(upstream string, peers []netip.Addr, transport http.RoundTripper) (http.Handler, error) {
	target, err := url.Parse(upstream)
	if err != nil || target.Scheme != "http" || target.User != nil || target.RawQuery != "" || target.Fragment != "" || (target.Path != "" && target.Path != "/") {
		return nil, errors.New("upstream must be an HTTP loopback origin")
	}
	ip, err := netip.ParseAddr(target.Hostname())
	if err != nil || !ip.IsLoopback() {
		return nil, errors.New("upstream must use a numeric loopback address")
	}
	if len(peers) == 0 {
		return nil, errors.New("at least one private guest IP is required")
	}
	allowed := map[netip.Addr]bool{}
	for _, peer := range peers {
		peer = peer.Unmap()
		if !peer.IsPrivate() || peer.IsUnspecified() {
			return nil, errors.New("guest IP must be private")
		}
		allowed[peer] = true
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.Transport = transport
	// Preserve Host and Origin together so backend same-origin validation stays intact.
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, _ error) {
		http.Error(w, "local control plane unavailable", http.StatusBadGateway)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			http.Error(w, "guest access denied", http.StatusForbidden)
			return
		}
		peer, err := netip.ParseAddr(host)
		if err != nil || !allowed[peer.Unmap()] {
			http.Error(w, "guest access denied", http.StatusForbidden)
			return
		}
		// Peer identity is derived only from the socket, never a client-supplied forwarding header.
		r.Header.Del("Forwarded")
		r.Header.Del("X-Forwarded-For")
		r.Header.Del("X-Real-IP")
		w.Header().Set("Cache-Control", "no-store")
		proxy.ServeHTTP(w, r)
	}), nil
}
