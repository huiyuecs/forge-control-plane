// Package telemetry records measured process traffic with bounded label values.
package telemetry

import (
	"fmt"
	"io"
	"math"
	"sort"
	"sync"
	"time"
)

var Bounds = []float64{.001, .005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10, 30, 60, 120, 300, 600, 1800, 3600, 86400}

type Histogram struct {
	Count           uint64   `json:"count"`
	Sum             float64  `json:"sum"`
	Buckets         []uint64 `json:"buckets"`
	P95UpperSeconds *float64 `json:"p95UpperSeconds"`
}

func Distribution(values []float64) Histogram {
	h := Histogram{Buckets: make([]uint64, len(Bounds))}
	for _, v := range values {
		h.Count++
		h.Sum += v
		for i, b := range Bounds {
			if v <= b {
				h.Buckets[i]++
			}
		}
	}
	return percentile(h)
}
func percentile(h Histogram) Histogram {
	if h.Count > 0 {
		for i, b := range Bounds {
			if h.Buckets[i] >= uint64(math.Ceil(.95*float64(h.Count))) {
				value := b
				h.P95UpperSeconds = &value
				break
			}
		}
	}
	return h
}

type Traffic struct {
	StartedAt time.Time `json:"startedAt"`
	Requests  uint64    `json:"requests"`
	Errors    uint64    `json:"errors"`
	Latency   Histogram `json:"latency"`
}
type Metrics struct {
	mu               sync.Mutex
	started          time.Time
	requests, errors uint64
	routes           map[string]Histogram
}

func New() *Metrics { return &Metrics{started: time.Now().UTC(), routes: map[string]Histogram{}} }
func (m *Metrics) Observe(route string, status int, d time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.requests++
	if status >= 400 {
		m.errors++
	}
	h := m.routes[route]
	if h.Buckets == nil {
		h.Buckets = make([]uint64, len(Bounds))
	}
	h.Count++
	h.Sum += d.Seconds()
	for i, b := range Bounds {
		if d.Seconds() <= b {
			h.Buckets[i]++
		}
	}
	m.routes[route] = h
}
func (m *Metrics) Snapshot() Traffic {
	m.mu.Lock()
	defer m.mu.Unlock()
	h := Histogram{Buckets: make([]uint64, len(Bounds))}
	for _, r := range m.routes {
		h.Count += r.Count
		h.Sum += r.Sum
		for i, v := range r.Buckets {
			h.Buckets[i] += v
		}
	}
	return Traffic{m.started, m.requests, m.errors, percentile(h)}
}
func WriteHistogram(w io.Writer, name, help string, h Histogram, labels string) {
	fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s histogram\n", name, help, name)
	writeHistogram(w, name, h, labels)
}
func writeHistogram(w io.Writer, name string, h Histogram, labels string) {
	prefix := ""
	if labels != "" {
		prefix = labels + ","
	}
	for i, b := range Bounds {
		var count uint64
		if len(h.Buckets) > i {
			count = h.Buckets[i]
		}
		fmt.Fprintf(w, "%s_bucket{%sle=%q} %d\n", name, prefix, fmt.Sprint(b), count)
	}
	fmt.Fprintf(w, "%s_bucket{%sle=\"+Inf\"} %d\n", name, prefix, h.Count)
	suffix := ""
	if labels != "" {
		suffix = "{" + labels + "}"
	}
	fmt.Fprintf(w, "%s_sum%s %g\n%s_count%s %d\n", name, suffix, h.Sum, name, suffix, h.Count)
}
func (m *Metrics) Write(w io.Writer) {
	m.mu.Lock()
	defer m.mu.Unlock()
	fmt.Fprintf(w, "# HELP forge_http_handler_errors_total Responses with status 400 or above within this tenant handler.\n# TYPE forge_http_handler_errors_total counter\nforge_http_handler_errors_total %d\n# HELP forge_process_start_time_seconds Process handler start time.\n# TYPE forge_process_start_time_seconds gauge\nforge_process_start_time_seconds %g\n", m.errors, float64(m.started.UnixNano())/1e9)
	fmt.Fprintln(w, "# HELP forge_http_duration_seconds Measured tenant handler latency by bounded route.\n# TYPE forge_http_duration_seconds histogram")
	keys := make([]string, 0, len(m.routes))
	for k := range m.routes {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, route := range keys {
		writeHistogram(w, "forge_http_duration_seconds", m.routes[route], fmt.Sprintf("route=%q", route))
	}
}
