package gateway

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

func TestPeerRestrictionUsesSocketAddress(t *testing.T) {
	h, err := New("http://127.0.0.1:8088", []netip.Addr{netip.MustParseAddr("192.168.200.130")})
	if err != nil {
		t.Fatal(err)
	}
	for _, remote := range []string{"192.168.200.129:1234", "127.0.0.1:1234", "malformed"} {
		req := httptest.NewRequest("GET", "http://192.168.200.1:8089/", nil)
		req.RemoteAddr = remote
		req.Header.Set("X-Forwarded-For", "192.168.200.130")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Fatalf("unauthorized %s: %d", remote, w.Code)
		}
	}
}
func TestUpstreamAndGuestValidation(t *testing.T) {
	peer := netip.MustParseAddr("192.168.200.130")
	for _, u := range []string{"http://example.com", "http://192.168.200.1:8088", "https://127.0.0.1:8088", "http://user:secret@127.0.0.1:8088", "http://127.0.0.1:8088/private"} {
		if _, err := New(u, []netip.Addr{peer}); err == nil {
			t.Fatal("unsafe upstream accepted", u)
		}
	}
	if _, err := New("http://127.0.0.1:8088", nil); err == nil {
		t.Fatal("empty peers")
	}
	if _, err := New("http://127.0.0.1:8088", []netip.Addr{netip.MustParseAddr("8.8.8.8")}); err == nil {
		t.Fatal("public peer accepted")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestAllowedGuestPreservesSameOriginAndTargetsLoopback(t *testing.T) {
	called := false
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		called = true
		if r.URL.Host != "127.0.0.1:8088" || r.Host != "192.168.200.1:8089" || r.Header.Get("Origin") != "http://192.168.200.1:8089" {
			t.Fatalf("incorrect forwarding: %s %s %s", r.URL.Host, r.Host, r.Header.Get("Origin"))
		}
		if r.Header.Get("X-Forwarded-For") != "192.168.200.130" || r.Header.Get("Forwarded") != "" {
			t.Fatal("spoofed peer headers retained")
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("forwarded"))}, nil
	})
	h, err := newWithTransport("http://127.0.0.1:8088", []netip.Addr{netip.MustParseAddr("192.168.200.130")}, transport)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "http://192.168.200.1:8089/api/v1/requests", strings.NewReader("{}"))
	req.RemoteAddr = "192.168.200.130:54321"
	req.Header.Set("Origin", "http://192.168.200.1:8089")
	req.Header.Set("Forwarded", "for=spoofed")
	req.Header.Set("X-Forwarded-For", "8.8.8.8")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if !called || w.Code != 200 || w.Body.String() != "forwarded" {
		t.Fatal(w.Code, w.Body)
	}
}
