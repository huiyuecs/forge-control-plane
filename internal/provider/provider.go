// Package provider defines the simulator seam; live adapters reside in internal/cluster.
package provider

import (
	"context"
	"github.com/huiyuecs/forge-control-plane/internal/domain"
)

type Provider interface {
	Plan(domain.Spec) []domain.Step
	Advance(context.Context, domain.Request) (domain.Request, error)
}
type Simulator struct{}

func (Simulator) Plan(domain.Spec) []domain.Step {
	return []domain.Step{{Name: "Validate request", State: "Pending"}, {Name: "Reserve demo capacity", State: "Pending"}, {Name: "Simulate provider creation", State: "Pending"}, {Name: "Simulate readiness observation", State: "Pending"}}
}
func (Simulator) Advance(ctx context.Context, r domain.Request) (domain.Request, error) {
	if err := ctx.Err(); err != nil {
		return r, err
	}
	for i := range r.Steps {
		if r.Steps[i].State != "Completed" {
			r.Steps[i].State = "Completed"
			break
		}
	}
	if r.Steps[len(r.Steps)-1].State == "Completed" {
		r.State = "Ready"
	}
	return r, nil
}
