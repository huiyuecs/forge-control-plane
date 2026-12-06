package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/huiyuecs/forge-control-plane/internal/demo"
	"github.com/huiyuecs/forge-control-plane/internal/domain"
	"github.com/huiyuecs/forge-control-plane/internal/store"
	"github.com/huiyuecs/forge-control-plane/internal/telemetry"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
)

type Server struct {
	store    store.Repository
	metrics  *telemetry.Metrics
	requests atomic.Uint64
	advances atomic.Uint64
}

func New(s store.Repository, webRoot string) http.Handler {
	server := &Server{store: s, metrics: telemetry.New()}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { write(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if err := server.store.Check(r.Context()); err != nil {
			failure(w, err)
			return
		}
		write(w, 200, map[string]string{"status": "ready", "mode": server.store.Config().Mode})
	})
	mux.HandleFunc("GET /api/v1/snapshot", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write(demo.Snapshot)
	})
	mux.HandleFunc("GET /api/v1/config", func(w http.ResponseWriter, r *http.Request) { write(w, 200, server.store.Config()) })
	mux.HandleFunc("GET /api/v1/providers", func(w http.ResponseWriter, r *http.Request) { write(w, 200, server.store.Capabilities(r.Context())) })
	mux.HandleFunc("GET /api/v1/requests", func(w http.ResponseWriter, r *http.Request) {
		items, err := server.store.ListRequests(r.Context())
		if err != nil {
			failure(w, err)
			return
		}
		write(w, 200, items)
	})
	mux.HandleFunc("DELETE /api/v1/requests/{id}", func(w http.ResponseWriter, r *http.Request) {
		item, err := server.store.DeleteRequest(r.Context(), r.PathValue("id"))
		if err != nil {
			failure(w, err)
			return
		}
		code := 202
		if item.State == "Deleted" {
			code = 200
		}
		write(w, code, item)
	})
	mux.HandleFunc("POST /api/v1/requests", server.create)
	mux.HandleFunc("GET /api/v1/requests/{id}", func(w http.ResponseWriter, r *http.Request) {
		item, err := server.store.GetRequest(r.Context(), r.PathValue("id"))
		if err != nil {
			failure(w, err)
			return
		}
		write(w, 200, item)
	})
	for _, action := range []string{"approve", "advance"} {
		mux.HandleFunc("POST /api/v1/requests/{id}/"+action, func(w http.ResponseWriter, r *http.Request) {
			item, err := server.store.Transition(r.Context(), r.PathValue("id"), action)
			if err != nil {
				failure(w, err)
				return
			}
			if action == "advance" {
				server.advances.Add(1)
			}
			write(w, 200, item)
		})
	}
	mux.HandleFunc("GET /api/v1/telemetry", func(w http.ResponseWriter, r *http.Request) {
		snapshot, err := server.measure(r.Context())
		if err != nil {
			failure(w, err)
			return
		}
		write(w, 200, snapshot)
	})
	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, r *http.Request) {
		snapshot, err := server.measure(r.Context())
		if err != nil {
			failure(w, err)
			return
		}
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		server.metrics.Write(w)
		writeEnvironmentMetrics(w, snapshot)
		fmt.Fprintf(w, "# HELP forge_http_requests_total HTTP requests received by this process.\n# TYPE forge_http_requests_total counter\nforge_http_requests_total %d\n# HELP forge_workflow_advance_calls_total Successful advance calls including idempotent replays.\n# TYPE forge_workflow_advance_calls_total counter\nforge_workflow_advance_calls_total %d\n", server.requests.Load(), server.advances.Load())
	})
	mux.Handle("GET /", http.FileServer(http.Dir(webRoot)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		status := &responseStatus{ResponseWriter: w}
		w = status
		defer func() {
			code := status.code
			if code == 0 {
				code = 200
			}
			server.metrics.Observe(route(r), code, time.Since(start))
		}()
		server.requests.Add(1)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		if (r.Method == "POST" || r.Method == "DELETE" || r.Method == "PUT" || r.Method == "PATCH") && ((r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+r.Host) || r.Header.Get("Sec-Fetch-Site") == "cross-site") {
			write(w, 403, map[string]string{"error": "cross-origin mutation rejected"})
			return
		}
		mux.ServeHTTP(w, r)
		slog.Info("http request", "method", r.Method, "path", r.URL.Path, "duration_ms", time.Since(start).Milliseconds())
	})
}
func (s *Server) create(w http.ResponseWriter, r *http.Request) {
	key := r.Header.Get("Idempotency-Key")
	if len(key) < 1 || len(key) > 128 || strings.IndexFunc(key, func(c rune) bool { return c < 33 || c > 126 }) >= 0 {
		write(w, 400, map[string]string{"error": "a printable Idempotency-Key of 1–128 characters is required"})
		return
	}
	if !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
		write(w, 415, map[string]string{"error": "Content-Type must be application/json"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16*1024)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var spec domain.Spec
	if err := decoder.Decode(&spec); err != nil {
		decodeFailure(w, err)
		return
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			err = errors.New("only one JSON object is allowed")
		}
		decodeFailure(w, err)
		return
	}
	if err := spec.Validate(); err != nil {
		write(w, 400, map[string]string{"error": err.Error()})
		return
	}
	item, created, err := s.store.CreateRequest(r.Context(), key, spec)
	if err != nil {
		failure(w, err)
		return
	}
	code := 200
	if created {
		code = 202
	}
	w.Header().Set("Location", "/api/v1/requests/"+item.ID)
	write(w, code, item)
}
func decodeFailure(w http.ResponseWriter, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		write(w, 413, map[string]string{"error": "body exceeds 16 KiB"})
		return
	}
	write(w, 400, map[string]string{"error": "invalid request JSON"})
}
func failure(w http.ResponseWriter, err error) {
	code := 500
	switch {
	case errors.Is(err, store.ErrQuota):
		code = 409
	case errors.Is(err, store.ErrNotFound):
		code = 404
	case errors.Is(err, store.ErrConflict):
		code = 409
	case errors.Is(err, store.ErrInvalid):
		code = 400
	case errors.Is(err, store.ErrUnavailable):
		code = 503
	case errors.Is(err, store.ErrCapacity):
		code = 503
	}
	message := err.Error()
	if code == 500 {
		message = "internal provider error"
	}
	write(w, code, map[string]string{"error": message})
}
func write(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(value)
}
