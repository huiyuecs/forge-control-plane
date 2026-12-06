// Package access authenticates API callers and selects an operator-configured
// tenant repository. Caller-supplied bodies can never select a namespace.
package access

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"

	"github.com/huiyuecs/forge-control-plane/internal/store"
)

type Tenant struct {
	ID        string      `json:"id"`
	Namespace string      `json:"namespace"`
	Quota     store.Quota `json:"quota"`
}
type Principal struct {
	Name        string `json:"name"`
	TokenSHA256 string `json:"tokenSHA256"`
	Role        string `json:"role"`
	TenantID    string `json:"tenantId,omitempty"`
}
type Config struct {
	Tenants    []Tenant    `json:"tenants"`
	Principals []Principal `json:"principals"`
}

var slug = regexp.MustCompile(`^[a-z][a-z0-9-]{0,50}$`)

func Read(path string) (Config, error) {
	var c Config
	f, err := os.Open(path)
	if err != nil {
		return c, err
	}
	defer f.Close()
	dec := json.NewDecoder(io.LimitReader(f, 65537))
	dec.DisallowUnknownFields()
	if err = dec.Decode(&c); err != nil {
		return c, errors.New("invalid tenant configuration")
	}
	var extra any
	if dec.Decode(&extra) != io.EOF {
		return c, errors.New("unexpected trailing tenant configuration")
	}
	return c, c.Validate()
}
func (c Config) Validate() error {
	if len(c.Tenants) == 0 || len(c.Tenants) > 20 || len(c.Principals) == 0 || len(c.Principals) > 100 {
		return errors.New("configure 1–20 tenants and 1–100 principals")
	}
	tenants, namespaces, names, tokens := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, t := range c.Tenants {
		if !slug.MatchString(t.ID) || !slug.MatchString(t.Namespace) || t.Namespace == "default" || strings.HasPrefix(t.Namespace, "kube-") || tenants[t.ID] || namespaces[t.Namespace] || t.Quota.CPU < 1 || t.Quota.MemoryGiB < 1 || t.Quota.Environments < 1 {
			return errors.New("invalid or duplicated tenant namespace/quota")
		}
		tenants[t.ID], namespaces[t.Namespace] = true, true
	}
	admin := false
	for _, p := range c.Principals {
		hash, err := hex.DecodeString(p.TokenSHA256)
		if !slug.MatchString(p.Name) || err != nil || len(hash) != 32 || strings.ToLower(p.TokenSHA256) != p.TokenSHA256 || names[p.Name] || tokens[p.TokenSHA256] {
			return errors.New("invalid or duplicated principal/credential digest")
		}
		if p.Role == "admin" && p.TenantID == "" {
			admin = true
		} else if p.Role != "tenant" || !tenants[p.TenantID] {
			return errors.New("principal must be an admin or a configured tenant member")
		}
		names[p.Name], tokens[p.TokenSHA256] = true, true
	}
	if !admin {
		return errors.New("an administrator is required for approvals")
	}
	return nil
}
func deny(w http.ResponseWriter, code int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": message})
}
func New(c Config, handlers map[string]http.Handler, static http.Handler) (http.Handler, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	credentials := map[[32]byte]Principal{}
	for _, p := range c.Principals {
		var digest [32]byte
		b, _ := hex.DecodeString(p.TokenSHA256)
		copy(digest[:], b)
		credentials[digest] = p
	}
	for _, t := range c.Tenants {
		if handlers[t.ID] == nil {
			return nil, fmt.Errorf("missing handler for tenant %s", t.ID)
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		protected := strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/metrics"
		if !protected {
			static.ServeHTTP(w, r)
			return
		}
		auth := r.Header.Get("Authorization")
		if !strings.HasPrefix(auth, "Bearer ") || len(auth) > 1024 {
			w.Header().Set("WWW-Authenticate", "Bearer")
			deny(w, 401, "a bearer credential is required")
			return
		}
		principal, ok := credentials[sha256.Sum256([]byte(strings.TrimPrefix(auth, "Bearer ")))]
		if !ok {
			deny(w, 401, "invalid credential")
			return
		}
		tenant := principal.TenantID
		selected := r.Header.Get("X-Forge-Tenant")
		visible := []Tenant{}
		for _, t := range c.Tenants {
			if principal.Role == "admin" || t.ID == tenant {
				visible = append(visible, t)
			}
		}
		if principal.Role == "admin" {
			tenant = selected
			if tenant == "" {
				tenant = c.Tenants[0].ID
			}
		} else if selected != "" && selected != tenant {
			deny(w, 403, "tenant scope is not authorized")
			return
		}
		target, ok := handlers[tenant]
		if !ok {
			deny(w, 403, "tenant scope is not authorized")
			return
		}
		if r.URL.Path == "/api/v1/session" && r.Method == "GET" {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]any{"name": principal.Name, "role": principal.Role, "tenantId": tenant, "tenants": visible})
			return
		}
		if principal.Role != "admin" && (strings.HasSuffix(r.URL.Path, "/approve") || strings.HasSuffix(r.URL.Path, "/advance")) {
			deny(w, 403, "administrator approval is required")
			return
		}
		target.ServeHTTP(w, r.WithContext(store.WithActor(r.Context(), principal.Name)))
	}), nil
}
