package store

import (
	"context"
	"errors"
	"github.com/huiyuecs/forge-control-plane/internal/domain"
	"time"
)

var ErrQuota = errors.New("tenant resource quota exceeded")

var ErrInvalid = errors.New("request is invalid for this cluster")
var ErrUnavailable = errors.New("cluster provider is unavailable")

type Quota struct {
	CPU          int `json:"cpu"`
	MemoryGiB    int `json:"memoryGiB"`
	Environments int `json:"environments"`
}
type Config struct {
	TenantID  string `json:"tenantId,omitempty"`
	Quota     *Quota `json:"quota,omitempty"`
	Automatic bool   `json:"automatic"`
	Mode      string `json:"mode"`
	Namespace string `json:"namespace,omitempty"`
	Region    string `json:"region,omitempty"`
}
type Capability struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}
type Repository interface {
	CreateRequest(context.Context, string, domain.Spec) (domain.Request, bool, error)
	GetRequest(context.Context, string) (domain.Request, error)
	ListRequests(context.Context) ([]domain.Request, error)
	Transition(context.Context, string, string) (domain.Request, error)
	DeleteRequest(context.Context, string) (domain.Request, error)
	Config() Config
	Check(context.Context) error
	Capabilities(context.Context) []Capability
}

func (s *Store) CreateRequest(_ context.Context, key string, spec domain.Spec) (domain.Request, bool, error) {
	return s.Create(key, spec)
}
func (s *Store) GetRequest(_ context.Context, id string) (domain.Request, error) { return s.Get(id) }
func (s *Store) ListRequests(context.Context) ([]domain.Request, error)          { return s.List(), nil }
func (s *Store) DeleteRequest(_ context.Context, id string) (domain.Request, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.items[id]
	if !ok {
		return r, ErrNotFound
	}
	r.State = "Deleted"
	r.Message = "Simulation deleted; no real resources existed."
	s.items[id] = r
	return clone(r), nil
}
func (s *Store) Config() Config              { return Config{Mode: "simulation"} }
func (s *Store) Check(context.Context) error { return nil }
func (s *Store) Capabilities(context.Context) []Capability {
	return []Capability{{"Kubernetes", "Simulated"}, {"KubeVirt", "Simulated"}}
}

// WithActor carries an authenticated audit identity, never a credential.
type actorKey struct{}

func WithActor(ctx context.Context, name string) context.Context {
	return context.WithValue(ctx, actorKey{}, name)
}
func Actor(ctx context.Context) string {
	if v, ok := ctx.Value(actorKey{}).(string); ok {
		return v
	}
	return "local-operator"
}

type ControllerStatus struct {
	Running         bool      `json:"running"`
	LastScan        time.Time `json:"lastScan"`
	ScanError       bool      `json:"scanError"`
	QueueDepth      int       `json:"queueDepth"`
	Attempts        uint64    `json:"attempts"`
	Errors          uint64    `json:"errors"`
	DurationSeconds float64   `json:"durationSeconds"`
}
