package cluster

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/huiyuecs/forge-control-plane/internal/access"
	"github.com/huiyuecs/forge-control-plane/internal/api"
	"github.com/huiyuecs/forge-control-plane/internal/store"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// Opt-in real Kubernetes proof: no advance call and no GET-driven readiness.
func TestLiveTenantController(t *testing.T) {
	config := os.Getenv("FORGE_TEST_KUBECONFIG")
	if config == "" {
		t.Skip("explicit kubeconfig required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 7*time.Minute)
	defer cancel()
	prefix := fmt.Sprintf("forge-tenants-%d", time.Now().UnixNano())
	repos := map[string]*Repository{}
	tenants := []access.Tenant{}
	handlers := map[string]http.Handler{}
	workerCtx, stop := context.WithCancel(ctx)
	defer stop()
	for _, id := range []string{"alpha", "beta"} {
		ns := prefix + "-" + id
		q := store.Quota{CPU: 2, MemoryGiB: 2, Environments: 1}
		r, err := Connect(config, "", Options{Namespace: ns, TenantID: id, Quota: &q, Region: "us-west", ContainerImage: "nginx:1.27-alpine"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := r.client.CoreV1().Namespaces().Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}}, metav1.CreateOptions{}); err != nil {
			t.Fatal(err)
		}
		defer func() {
			cleanup, c := context.WithTimeout(context.Background(), 30*time.Second)
			defer c()
			if err := r.client.CoreV1().Namespaces().Delete(cleanup, ns, metav1.DeleteOptions{}); err != nil {
				t.Error(err)
			}
		}()
		repos[id] = r
		tenants = append(tenants, access.Tenant{ID: id, Namespace: ns, Quota: q})
		handlers[id] = api.New(r, "../../web")
		go r.RunController(workerCtx, time.Second)
	}
	cfg := access.Config{Tenants: tenants, Principals: []access.Principal{
		{Name: "operator", Role: "admin", TokenSHA256: fmt.Sprintf("%x", sha256.Sum256([]byte("integration-admin")))},
		{Name: "alice", Role: "tenant", TenantID: "alpha", TokenSHA256: fmt.Sprintf("%x", sha256.Sum256([]byte("integration-alpha")))},
		{Name: "bob", Role: "tenant", TenantID: "beta", TokenSHA256: fmt.Sprintf("%x", sha256.Sum256([]byte("integration-beta")))},
	}}
	h, err := access.New(cfg, handlers, http.NotFoundHandler())
	if err != nil {
		t.Fatal(err)
	}
	call := func(token, tenant, method, path, key, body string, code int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("X-Forge-Tenant", tenant)
		req.Header.Set("Idempotency-Key", key)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != code {
			t.Fatalf("%s %s: want %d got %d %s", method, path, code, w.Code, w.Body)
		}
		return w
	}
	body := `{"name":"tenant-live-test","kind":"container","region":"us-west","cpu":1,"memoryGiB":1,"ttlMinutes":5}`
	id := requestID("live-tenant")
	path := "/api/v1/requests/" + id
	call("integration-alpha", "", "POST", "/api/v1/requests", "live-tenant", body, 202)
	call("integration-alpha", "", "POST", "/api/v1/requests", "overflow", body, 409)
	call("integration-beta", "", "GET", path, "", "", 404)
	call("integration-alpha", "beta", "GET", "/api/v1/requests", "", "", 403)
	call("integration-alpha", "", "POST", path+"/approve", "", "", 403)
	call("integration-admin", "alpha", "POST", path+"/approve", "", "", 200)
	call("integration-alpha", "", "POST", "/api/v1/requests", "live-tenant", body, 200)
	// Pending approvals expire too; this request never creates provider resources.
	call("integration-beta", "", "POST", "/api/v1/requests", "live-tenant", body, 202)
	wait := func(r *Repository, phase string) {
		t.Helper()
		for {
			obj, err := r.load(ctx, id)
			if err == nil && record(obj).State == phase {
				return
			}
			select {
			case <-ctx.Done():
				t.Fatalf("wait %s: %v", phase, err)
			case <-time.After(time.Second):
			}
		}
	}
	wait(repos["alpha"], "Ready")
	w := call("integration-alpha", "", "GET", "/metrics", "", "", 200)
	if !strings.Contains(w.Body.String(), `forge_environments{state="Ready"} 1`) || !strings.Contains(w.Body.String(), "forge_environment_time_to_ready_seconds_count 1") {
		t.Fatal("missing measured lifecycle metrics", w.Body)
	}
	t.Log("Real tenant environment reached Ready without advance or GET-triggered observation")
	if os.Getenv("FORGE_TEST_TTL") == "1" {
		wait(repos["alpha"], "Deleted")
		wait(repos["beta"], "Deleted")
		t.Log("Actual five-minute TTL reclaimed approved and pending requests")
	} else {
		call("integration-alpha", "", "DELETE", path, "", "", 202)
		wait(repos["alpha"], "Deleted")
	}
	deps, _ := repos["alpha"].client.AppsV1().Deployments(tenants[0].Namespace).List(ctx, metav1.ListOptions{})
	svcs, _ := repos["alpha"].client.CoreV1().Services(tenants[0].Namespace).List(ctx, metav1.ListOptions{})
	if len(deps.Items) != 0 || len(svcs.Items) != 0 {
		t.Fatal("resources remained after cleanup")
	}
	// Reconstruct the repository; both accounting and idempotency must survive.
	restarted := New(repos["alpha"].client, repos["alpha"].dynamic, repos["alpha"].options)
	replay, created, err := restarted.CreateRequest(ctx, "live-tenant", spec("container"))
	if !errors.Is(err, store.ErrConflict) || created || replay.ID != id {
		t.Fatal("conflicting replay accepted")
	}
	if _, created, err := restarted.CreateRequest(ctx, "after-cleanup", spec("container")); err != nil || !created {
		t.Fatal("quota was not released after cleanup", err)
	}
}
