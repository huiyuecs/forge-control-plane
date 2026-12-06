package cluster

import (
	"context"
	"testing"
	"time"
)

func TestWriterLeaseGatesAPIAndControllers(t *testing.T) {
	r, _, _ := setup()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	first := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = r.Lead(ctx, "forge-test", func(lead context.Context) { close(first); <-lead.Done() }, func() {})
	}()
	select {
	case <-first:
	case <-time.After(2 * time.Second):
		t.Fatal("first writer did not acquire lease")
	}
	secondCtx, stop := context.WithCancel(context.Background())
	defer stop()
	second := make(chan struct{})
	secondDone := make(chan struct{})
	go func() {
		defer close(secondDone)
		_ = r.Lead(secondCtx, "forge-test", func(context.Context) { close(second) }, func() {})
	}()
	select {
	case <-second:
		t.Fatal("second API writer started while lease held")
	case <-time.After(100 * time.Millisecond):
	}
	stop()
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("first elector did not stop")
	}
	select {
	case <-secondDone:
	case <-time.After(time.Second):
		t.Fatal("standby elector did not stop")
	}
}
