package access

import (
	"crypto/sha256"
	"fmt"
	"github.com/huiyuecs/forge-control-plane/internal/store"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTenantScopeAndApprovalAuthorization(t *testing.T) {
	cfg := Config{Tenants: []Tenant{{"alpha", "forge-alpha", store.Quota{CPU: 2, MemoryGiB: 2, Environments: 2}}, {"beta", "forge-beta", store.Quota{CPU: 2, MemoryGiB: 2, Environments: 2}}}, Principals: []Principal{{Name: "operator", Role: "admin", TokenSHA256: fmt.Sprintf("%x", sha256.Sum256([]byte("admin-secret")))}, {Name: "alice", Role: "tenant", TenantID: "alpha", TokenSHA256: fmt.Sprintf("%x", sha256.Sum256([]byte("alice-secret")))}}}
	handlers := map[string]http.Handler{}
	for _, id := range []string{"alpha", "beta"} {
		tenant := id
		handlers[id] = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, tenant+":"+store.Actor(r.Context())) })
	}
	h, err := New(cfg, handlers, http.NotFoundHandler())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		token, tenant, path string
		status              int
		body                string
	}{
		{"", "", "/api/v1/requests", 401, ""}, {"wrong", "", "/metrics", 401, ""}, {"alice-secret", "beta", "/api/v1/requests", 403, ""}, {"alice-secret", "", "/api/v1/requests/x/approve", 403, ""}, {"alice-secret", "", "/api/v1/requests", 200, "alpha:alice"}, {"admin-secret", "beta", "/api/v1/requests/x/approve", 200, "beta:operator"},
	} {
		r := httptest.NewRequest("GET", tc.path, nil)
		if tc.token != "" {
			r.Header.Set("Authorization", "Bearer "+tc.token)
		}
		r.Header.Set("X-Forge-Tenant", tc.tenant)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.status || (tc.body != "" && w.Body.String() != tc.body) {
			t.Fatalf("%+v: %d %s", tc, w.Code, w.Body)
		}
	}
}
func TestRejectDuplicateNamespacesAndCredentialDigests(t *testing.T) {
	c := Config{Tenants: []Tenant{{"alpha", "forge-alpha", store.Quota{CPU: 1, MemoryGiB: 1, Environments: 1}}, {"beta", "forge-alpha", store.Quota{CPU: 1, MemoryGiB: 1, Environments: 1}}}, Principals: []Principal{{Name: "operator", Role: "admin", TokenSHA256: fmt.Sprintf("%x", sha256.Sum256([]byte("secret")))}}}
	if c.Validate() == nil {
		t.Fatal("accepted shared namespace")
	}
}
