package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/huiyuecs/forge-control-plane/internal/domain"
	"github.com/huiyuecs/forge-control-plane/internal/provider"
	"github.com/huiyuecs/forge-control-plane/internal/store"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

const valid = `{"name":"research-vm","kind":"vm","region":"us-west","cpu":4,"memoryGiB":16,"ttlMinutes":60}`

func call(h http.Handler, method, path, body, key string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	r.Header.Set("Content-Type", "application/json")
	if key != "" {
		r.Header.Set("Idempotency-Key", key)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}
func handler() http.Handler { return New(store.New(provider.Simulator{}), "../../web") }
func TestIdempotencyAndApprovalBoundary(t *testing.T) {
	h := handler()
	first := call(h, "POST", "/api/v1/requests", valid, "key")
	if first.Code != 202 {
		t.Fatal(first.Code, first.Body)
	}
	var item domain.Request
	json.Unmarshal(first.Body.Bytes(), &item)
	path := "/api/v1/requests/" + item.ID
	if w := call(h, "POST", path+"/advance", "", "key"); w.Code != 409 {
		t.Fatal(w.Code)
	}
	if w := call(h, "POST", "/api/v1/requests", valid, "key"); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if w := call(h, "POST", "/api/v1/requests", strings.Replace(valid, `"cpu":4`, `"cpu":8`, 1), "key"); w.Code != 409 {
		t.Fatal(w.Code)
	}
	if w := call(h, "POST", path+"/approve", "", ""); w.Code != 200 {
		t.Fatal(w.Code)
	}
	for i := 0; i < 5; i++ {
		w := call(h, "POST", path+"/advance", "", "")
		if w.Code != 200 {
			t.Fatal(w.Code)
		}
		json.Unmarshal(w.Body.Bytes(), &item)
	}
	if item.State != "Ready" || !item.Simulated {
		t.Fatal(item)
	}
	for _, step := range item.Steps {
		if step.State != "Completed" {
			t.Fatal(step)
		}
	}
}
func TestInvalidInput(t *testing.T) {
	for _, tc := range []struct {
		name, body, key string
		code            int
	}{{"missing key", valid, "", 400}, {"invalid cpu", strings.Replace(valid, `"cpu":4`, `"cpu":0`, 1), "key", 400}, {"unknown field", strings.Replace(valid, `"cpu":4`, `"extra":1,"cpu":4`, 1), "key", 400}, {"trailing JSON", valid + ` {}`, "key", 400}, {"invalid name", strings.Replace(valid, "research-vm", "../bad", 1), "key", 400}, {"invalid provider", strings.Replace(valid, `"vm"`, `"gpu"`, 1), "key", 400}, {"invalid region", strings.Replace(valid, "us-west", "other", 1), "key", 400}, {"missing field", `{"name":"a"}`, "key", 400}, {"large body", `{"name":"` + strings.Repeat("x", 20000) + `"}`, "key", 413}} {
		t.Run(tc.name, func(t *testing.T) {
			w := call(handler(), "POST", "/api/v1/requests", tc.body, tc.key)
			if w.Code != tc.code {
				t.Fatal(w.Code, w.Body)
			}
		})
	}
}
func TestConcurrentCreateOnlyOneOperation(t *testing.T) {
	h := handler()
	var wg sync.WaitGroup
	codes := make(chan int, 40)
	for i := 0; i < 40; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); codes <- call(h, "POST", "/api/v1/requests", valid, "shared").Code }()
	}
	wg.Wait()
	close(codes)
	created := 0
	for code := range codes {
		if code == 202 {
			created++
		} else if code != 200 {
			t.Fatal(code)
		}
	}
	if created != 1 {
		t.Fatal("created", created)
	}
	var items []domain.Request
	json.Unmarshal(call(h, "GET", "/api/v1/requests", "", "").Body.Bytes(), &items)
	if len(items) != 1 {
		t.Fatal(items)
	}
}
func TestCrossOriginMutationRejected(t *testing.T) {
	r := httptest.NewRequest("POST", "http://localhost/api/v1/requests", strings.NewReader(valid))
	r.Header.Set("Origin", "https://untrusted.example")
	w := httptest.NewRecorder()
	handler().ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
}
func TestMetricsAndSnapshotAreSeparate(t *testing.T) {
	h := handler()
	snapshot := call(h, "GET", "/api/v1/snapshot", "", "")
	var data map[string]any
	if err := json.Unmarshal(snapshot.Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	if data["mode"] != "simulation" {
		t.Fatal(data)
	}
	w := call(h, "GET", "/metrics", "", "")
	if !strings.Contains(w.Body.String(), "forge_http_requests_total 2\n") || strings.Contains(w.Body.String(), "gpu_util") {
		t.Fatal(w.Body)
	}
}
func TestMissingResource(t *testing.T) {
	if w := call(handler(), "GET", "/api/v1/requests/missing", "", ""); w.Code != 404 {
		t.Fatal(w.Code)
	}
}
func TestStoreReturnsCopies(t *testing.T) {
	s := store.New(provider.Simulator{})
	var spec domain.Spec
	json.Unmarshal([]byte(valid), &spec)
	r, _, err := s.Create("key", spec)
	if err != nil {
		t.Fatal(err)
	}
	r.Steps[0].State = "corrupt"
	saved, _ := s.Get(r.ID)
	if saved.Steps[0].State == "corrupt" {
		t.Fatal("mutable storage leaked")
	}
}
func TestCapacityLimit(t *testing.T) {
	s := store.New(provider.Simulator{})
	var spec domain.Spec
	json.Unmarshal([]byte(valid), &spec)
	for i := 0; i < 1000; i++ {
		if _, _, err := s.Create(fmt.Sprint(i), spec); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := s.Create("overflow", spec); err != store.ErrCapacity {
		t.Fatal(err)
	}
	if _, created, err := s.Create("0", spec); err != nil || created {
		t.Fatal("replay must work at capacity")
	}
}

func TestDeleteAndConfiguration(t *testing.T) {
	h := handler()
	created := call(h, "POST", "/api/v1/requests", valid, "delete-key")
	var item domain.Request
	json.Unmarshal(created.Body.Bytes(), &item)
	path := "/api/v1/requests/" + item.ID
	deleted := call(h, "DELETE", path, "", "")
	if deleted.Code != 200 {
		t.Fatal(deleted.Code, deleted.Body)
	}
	json.Unmarshal(deleted.Body.Bytes(), &item)
	if item.State != "Deleted" {
		t.Fatal(item)
	}
	if call(h, "POST", path+"/approve", "", "").Code != 409 {
		t.Fatal("deleted request approved")
	}
	config := call(h, "GET", "/api/v1/config", "", "")
	if config.Code != 200 || !strings.Contains(config.Body.String(), `"mode":"simulation"`) {
		t.Fatal(config.Body)
	}
}
func TestCrossOriginDeleteRejected(t *testing.T) {
	req := httptest.NewRequest("DELETE", "http://localhost/api/v1/requests/any", nil)
	req.Header.Set("Origin", "https://untrusted.example")
	w := httptest.NewRecorder()
	handler().ServeHTTP(w, req)
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
}

func TestTelemetryUsesMeasuredCountersAndBoundedRoutes(t *testing.T) {
	h := handler()
	call(h, "GET", "/api/v1/requests/private-id-one", "", "")
	call(h, "GET", "/api/v1/requests/private-id-two", "", "")
	metrics := call(h, "GET", "/metrics", "", "").Body.String()
	if strings.Contains(metrics, "private-id-") || !strings.Contains(metrics, `forge_http_duration_seconds_count{route="GET /api/v1/requests/{id}"} 2`) {
		t.Fatal("unbounded or incorrect metric labels", metrics)
	}
	w := call(h, "GET", "/api/v1/telemetry", "", "")
	var snapshot metricSnapshot
	if json.Unmarshal(w.Body.Bytes(), &snapshot) != nil || snapshot.Traffic.Errors != 2 || snapshot.Environments.TimeToReady.Count != 0 {
		t.Fatal(w.Body)
	}
}
