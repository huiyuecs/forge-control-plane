package store

import (
	"context"
	"errors"
	"fmt"
	"github.com/huiyuecs/forge-control-plane/internal/domain"
	"github.com/huiyuecs/forge-control-plane/internal/provider"
	"sync"
)

var ErrNotFound = errors.New("request not found")
var ErrConflict = errors.New("idempotency conflict or invalid workflow transition")
var ErrCapacity = errors.New("demo store capacity reached")

type Store struct {
	mu       sync.Mutex
	items    map[string]domain.Request
	keys     map[string]string
	order    []string
	provider provider.Provider
}

func New(p provider.Provider) *Store {
	return &Store{items: map[string]domain.Request{}, keys: map[string]string{}, provider: p}
}
func clone(r domain.Request) domain.Request {
	r.Steps = append([]domain.Step(nil), r.Steps...)
	return r
}
func (s *Store) Create(key string, spec domain.Spec) (domain.Request, bool, error) {
	if err := spec.Validate(); err != nil {
		return domain.Request{}, false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if id, ok := s.keys[key]; ok {
		r := s.items[id]
		if r.Spec != spec {
			return domain.Request{}, false, ErrConflict
		}
		return clone(r), false, nil
	}
	if len(s.items) >= 1000 {
		return domain.Request{}, false, ErrCapacity
	}
	id := fmt.Sprintf("sim-%04d", len(s.items)+1)
	r := domain.Request{ID: id, Spec: spec, State: "PendingApproval", Steps: s.provider.Plan(spec), Simulated: true}
	s.items[id] = r
	s.keys[key] = id
	s.order = append(s.order, id)
	return clone(r), true, nil
}
func (s *Store) Get(id string) (domain.Request, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.items[id]
	if !ok {
		return r, ErrNotFound
	}
	return clone(r), nil
}
func (s *Store) List() []domain.Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]domain.Request, 0, len(s.order))
	for i := len(s.order) - 1; i >= 0; i-- {
		out = append(out, clone(s.items[s.order[i]]))
	}
	return out
}
func (s *Store) Transition(ctx context.Context, id, action string) (domain.Request, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.items[id]
	if !ok {
		return r, ErrNotFound
	}
	switch action {
	case "approve":
		if r.State == "PendingApproval" {
			r.State = "Provisioning"
		} else if r.State != "Provisioning" && r.State != "Ready" {
			return r, ErrConflict
		}
	case "advance":
		if r.State == "Ready" {
			return clone(r), nil
		}
		if r.State != "Provisioning" {
			return r, ErrConflict
		}
		var err error
		r, err = s.provider.Advance(ctx, clone(r))
		if err != nil {
			return domain.Request{}, err
		}
	default:
		return r, ErrConflict
	}
	s.items[id] = r
	return clone(r), nil
}
