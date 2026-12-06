package cluster

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/huiyuecs/forge-control-plane/internal/domain"
	"github.com/huiyuecs/forge-control-plane/internal/store"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/util/retry"
	"k8s.io/client-go/util/workqueue"
)

type ControllerStatus struct {
	Running         bool      `json:"running"`
	LastScan        time.Time `json:"lastScan"`
	ScanError       bool      `json:"scanError"`
	QueueDepth      int       `json:"queueDepth"`
	Attempts        uint64    `json:"attempts"`
	Errors          uint64    `json:"errors"`
	DurationSeconds float64   `json:"durationSeconds"`
}
type controllerMetrics struct {
	sync.Mutex
	status ControllerStatus
}

func (r *Repository) ControllerStatus() ControllerStatus {
	r.control.Lock()
	defer r.control.Unlock()
	return r.control.status
}

// RunController is a single-worker level-triggered controller. Durable intent is
// rescanned on startup; transient errors use capped exponential backoff.
func (r *Repository) RunController(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = 5 * time.Second
	}
	queue := workqueue.NewTypedRateLimitingQueue(workqueue.NewTypedItemExponentialFailureRateLimiter[string](time.Second, time.Minute))
	defer queue.ShutDown()
	r.control.Lock()
	r.control.status.Running = true
	r.control.Unlock()
	defer func() { r.control.Lock(); r.control.status.Running = false; r.control.Unlock() }()
	known := map[string]bool{}
	scan := func() {
		items, err := r.dynamic.Resource(Requests).Namespace(r.options.Namespace).List(ctx, metav1.ListOptions{LabelSelector: "app.kubernetes.io/managed-by=" + manager})
		r.control.Lock()
		r.control.status.ScanError = err != nil
		if err == nil {
			r.control.status.LastScan = r.now().UTC()
		}
		r.control.Unlock()
		if err != nil {
			return
		}
		for _, obj := range items.Items {
			if !known[obj.GetName()] {
				known[obj.GetName()] = true
				queue.Add(obj.GetName())
			}
		}
	}
	scan()
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				queue.ShutDown()
				return
			case <-ticker.C:
				scan()
			}
		}
	}()
	for {
		id, shutdown := queue.Get()
		if shutdown {
			break
		}
		start := time.Now()
		opCtx, cancel := context.WithTimeout(store.WithActor(ctx, "controller"), 20*time.Second)
		item, err := r.Reconcile(opCtx, id)
		cancel()
		r.control.Lock()
		r.control.status.Attempts++
		r.control.status.DurationSeconds += time.Since(start).Seconds()
		if err != nil {
			r.control.status.Errors++
		}
		r.control.status.QueueDepth = queue.Len()
		r.control.Unlock()
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			queue.AddRateLimited(id)
		} else {
			queue.Forget(id)
			if err == nil && item.State != "Deleted" {
				queue.AddAfter(id, interval)
			}
		}
		queue.Done(id)
	}
	<-done
}

func (r *Repository) Reconcile(ctx context.Context, id string) (item domain.Request, err error) {
	defer r.lock(id)()
	obj, err := r.load(ctx, id)
	if err != nil {
		return item, err
	}
	item = record(obj)
	defer func() {
		if err != nil {
			r.recordFailure(ctx, id, err)
		}
	}()
	if item.State == "Deleted" {
		return item, nil
	}
	if !r.now().Before(item.ExpiresAt) && item.State != "Deleting" {
		if _, err = r.saveStatus(ctx, id, "Deleting", "Lease expired; reclaiming owned resources.", item.Resources); err != nil {
			return item, err
		}
		obj, err = r.load(ctx, id)
		if err != nil {
			return item, err
		}
		item = record(obj)
	}
	switch item.State {
	case "Deleting":
		return r.deleteResources(ctx, obj)
	case "Provisioning", "Ready":
		return r.observe(ctx, obj, true)
	default:
		return item, nil
	}
}
func (r *Repository) recordFailure(ctx context.Context, id string, cause error) {
	_ = retry.RetryOnConflict(retry.DefaultBackoff, func() error {
		obj, err := r.load(ctx, id)
		if err != nil {
			return err
		}
		count, _, _ := unstructured.NestedInt64(obj.Object, "status", "retryCount")
		message := "Provider operation failed; retry scheduled."
		if errors.Is(cause, store.ErrConflict) {
			message = "Ownership or immutable specification conflict; operator intervention required."
		}
		_ = unstructured.SetNestedField(obj.Object, count+1, "status", "retryCount")
		_ = unstructured.SetNestedField(obj.Object, message, "status", "lastError")
		_, err = r.dynamic.Resource(Requests).Namespace(r.options.Namespace).UpdateStatus(ctx, obj, metav1.UpdateOptions{})
		return err
	})
}
