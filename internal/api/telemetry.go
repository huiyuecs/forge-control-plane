package api

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/huiyuecs/forge-control-plane/internal/store"
	"github.com/huiyuecs/forge-control-plane/internal/telemetry"
)

// This interface keeps simulator behavior explicit while exposing live workers.
type controllerReporter interface {
	ControllerStatus() store.ControllerStatus
}
type environmentMetrics struct {
	States      map[string]int      `json:"states"`
	Reserved    store.Quota         `json:"reserved"`
	Ready       store.Quota         `json:"ready"`
	Quota       *store.Quota        `json:"quota,omitempty"`
	TimeToReady telemetry.Histogram `json:"timeToReady"`
	Overdue     int                 `json:"overdue"`
	Retries     int                 `json:"retries"`
}
type metricSnapshot struct {
	Source       string                  `json:"source"`
	ObservedAt   time.Time               `json:"observedAt"`
	Namespace    string                  `json:"namespace"`
	Traffic      telemetry.Traffic       `json:"traffic"`
	Environments environmentMetrics      `json:"environments"`
	Controller   *store.ControllerStatus `json:"controller,omitempty"`
}

func (s *Server) measure(ctx context.Context) (metricSnapshot, error) {
	config := s.store.Config()
	now := time.Now().UTC()
	result := metricSnapshot{Source: "measured process traffic and persisted lifecycle records", ObservedAt: now, Namespace: config.Namespace, Traffic: s.metrics.Snapshot(), Environments: environmentMetrics{States: map[string]int{"PendingApproval": 0, "Provisioning": 0, "Ready": 0, "Deleting": 0, "Deleted": 0}, Quota: config.Quota}}
	if config.Mode != "kubernetes" {
		result.Source = "measured process traffic; simulated environment records"
	}
	items, err := s.store.ListRequests(ctx)
	if err != nil {
		return result, err
	}
	durations := []float64{}
	for _, item := range items {
		if _, ok := result.Environments.States[item.State]; ok {
			result.Environments.States[item.State]++
		}
		if item.State != "Deleted" {
			result.Environments.Reserved.CPU += item.Spec.CPU
			result.Environments.Reserved.MemoryGiB += item.Spec.MemoryGiB
			result.Environments.Reserved.Environments++
			if !item.ExpiresAt.IsZero() && now.After(item.ExpiresAt) {
				result.Environments.Overdue++
			}
		}
		if item.State == "Ready" {
			result.Environments.Ready.CPU += item.Spec.CPU
			result.Environments.Ready.MemoryGiB += item.Spec.MemoryGiB
			result.Environments.Ready.Environments++
		}
		result.Environments.Retries += item.RetryCount
		if item.ReadyAt != nil && !item.CreatedAt.IsZero() && !item.ReadyAt.Before(item.CreatedAt) {
			durations = append(durations, item.ReadyAt.Sub(item.CreatedAt).Seconds())
		}
	}
	result.Environments.TimeToReady = telemetry.Distribution(durations)
	if reporter, ok := s.store.(controllerReporter); ok {
		status := reporter.ControllerStatus()
		result.Controller = &status
	}
	return result, nil
}
func writeEnvironmentMetrics(w io.Writer, m metricSnapshot) {
	e := m.Environments
	fmt.Fprintln(w, "# HELP forge_environments Persisted requests by current lifecycle state.\n# TYPE forge_environments gauge")
	for _, state := range []string{"PendingApproval", "Provisioning", "Ready", "Deleting", "Deleted"} {
		fmt.Fprintf(w, "forge_environments{state=%q} %d\n", state, e.States[state])
	}
	for _, v := range []struct {
		name, help string
		value      int
	}{{"reserved_cpu", "CPU reserved by non-Deleted requests.", e.Reserved.CPU}, {"reserved_memory_gib", "GiB reserved by non-Deleted requests.", e.Reserved.MemoryGiB}, {"reserved_environments", "Non-Deleted requests including approval and cleanup.", e.Reserved.Environments}, {"overdue_cleanup", "Expired requests whose resources are not yet confirmed absent.", e.Overdue}, {"provider_retries", "Persisted failed controller attempts across retained records.", e.Retries}} {
		fmt.Fprintf(w, "# HELP forge_environment_%s %s\n# TYPE forge_environment_%s gauge\nforge_environment_%s %d\n", v.name, v.help, v.name, v.name, v.value)
	}
	if e.Quota != nil {
		for _, v := range []struct {
			name  string
			value int
		}{{"cpu", e.Quota.CPU}, {"memory_gib", e.Quota.MemoryGiB}, {"environments", e.Quota.Environments}} {
			fmt.Fprintf(w, "# HELP forge_environment_quota_%s Configured admission quota.\n# TYPE forge_environment_quota_%s gauge\nforge_environment_quota_%s %d\n", v.name, v.name, v.name, v.value)
		}
	}
	telemetry.WriteHistogram(w, "forge_environment_time_to_ready_seconds", "Creation to first observed Ready, across retained durable records including approval wait.", e.TimeToReady, "")
	if c := m.Controller; c != nil {
		running := 0
		if c.Running {
			running = 1
		}
		fmt.Fprintf(w, "# HELP forge_controller_running Whether the namespace worker is running.\n# TYPE forge_controller_running gauge\nforge_controller_running %d\n# HELP forge_controller_last_scan_timestamp_seconds Last successful discovery scan.\n# TYPE forge_controller_last_scan_timestamp_seconds gauge\nforge_controller_last_scan_timestamp_seconds %g\n# HELP forge_controller_queue_depth Immediate work queue depth.\n# TYPE forge_controller_queue_depth gauge\nforge_controller_queue_depth %d\n# HELP forge_reconcile_attempts_total Worker attempts since process start.\n# TYPE forge_reconcile_attempts_total counter\nforge_reconcile_attempts_total %d\n# HELP forge_reconcile_errors_total Failed worker attempts since process start.\n# TYPE forge_reconcile_errors_total counter\nforge_reconcile_errors_total %d\n# HELP forge_reconcile_duration_seconds_total Total measured worker time since process start.\n# TYPE forge_reconcile_duration_seconds_total counter\nforge_reconcile_duration_seconds_total %g\n", running, float64(c.LastScan.UnixNano())/1e9, c.QueueDepth, c.Attempts, c.Errors, c.DurationSeconds)
	}
}

type responseStatus struct {
	http.ResponseWriter
	code int
}

func (w *responseStatus) WriteHeader(code int) {
	if w.code == 0 {
		w.code = code
		w.ResponseWriter.WriteHeader(code)
	}
}
func (w *responseStatus) Write(b []byte) (int, error) {
	if w.code == 0 {
		w.WriteHeader(200)
	}
	return w.ResponseWriter.Write(b)
}
func route(r *http.Request) string {
	switch r.Pattern {
	case "GET /healthz", "GET /readyz", "GET /api/v1/config", "GET /api/v1/snapshot", "GET /api/v1/providers", "GET /api/v1/requests", "POST /api/v1/requests", "GET /api/v1/requests/{id}", "DELETE /api/v1/requests/{id}", "POST /api/v1/requests/{id}/approve", "POST /api/v1/requests/{id}/advance", "GET /api/v1/telemetry", "GET /metrics":
		return r.Pattern
	default:
		return "other"
	}
}
