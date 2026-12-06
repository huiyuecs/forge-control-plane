package cluster

import (
	"context"
	"errors"
	"fmt"
	"github.com/huiyuecs/forge-control-plane/internal/store"
	"sync"
	"testing"
)

func TestQuotaConcurrentReservationsReplayAndRelease(t *testing.T) {
	r, client, dyn := setup()
	r.options.Quota = &store.Quota{CPU: 1, MemoryGiB: 1, Environments: 1}
	ctx := context.Background()
	var wg sync.WaitGroup
	winners := make(chan string, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			item, created, err := r.CreateRequest(ctx, fmt.Sprint(i), spec("container"))
			if err == nil && created {
				winners <- item.ID
			} else if !errors.Is(err, store.ErrQuota) {
				t.Errorf("unexpected reservation result %v", err)
			}
		}(i)
	}
	wg.Wait()
	close(winners)
	winner := ""
	for id := range winners {
		if winner != "" {
			t.Fatal("overcommitted quota")
		}
		winner = id
	}
	if winner == "" {
		t.Fatal("no reservation")
	}
	restarted := New(client, dyn, r.options)
	if _, _, err := restarted.CreateRequest(ctx, "blocked-after-restart", spec("container")); !errors.Is(err, store.ErrQuota) {
		t.Fatal("lost reservation on restart", err)
	}
	if _, err := restarted.DeleteRequest(ctx, winner); err != nil {
		t.Fatal(err)
	}
	if _, created, err := restarted.CreateRequest(ctx, "released", spec("container")); err != nil || !created {
		t.Fatal("quota not released", err)
	}
	if _, created, err := restarted.CreateRequest(ctx, "released", spec("container")); err != nil || created {
		t.Fatal("replay failed at quota limit", err)
	}
}
