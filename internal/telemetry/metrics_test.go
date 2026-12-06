package telemetry

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestMeasuredHistogramAndPercentile(t *testing.T) {
	h := Distribution([]float64{.002, .003, .2, 90})
	if h.Count != 4 || h.P95UpperSeconds == nil || *h.P95UpperSeconds != 120 {
		t.Fatal(h)
	}
	if Distribution(nil).P95UpperSeconds != nil {
		t.Fatal("invented empty percentile")
	}
	m := New()
	m.Observe("GET /api/v1/requests/{id}", 200, 2*time.Millisecond)
	m.Observe("GET /api/v1/requests/{id}", 503, 200*time.Millisecond)
	s := m.Snapshot()
	if s.Requests != 2 || s.Errors != 1 || s.Latency.Count != 2 {
		t.Fatal(s)
	}
	var out bytes.Buffer
	m.Write(&out)
	if !strings.Contains(out.String(), `forge_http_duration_seconds_count{route="GET /api/v1/requests/{id}"} 2`) {
		t.Fatal(out.String())
	}
	if !strings.Contains(out.String(), `le="+Inf"} 2`) {
		t.Fatal("missing cumulative infinity bucket")
	}
}
