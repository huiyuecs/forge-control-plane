package cluster

import (
	"context"
	"errors"
	"fmt"
	"github.com/huiyuecs/forge-control-plane/internal/store"
	"k8s.io/apimachinery/pkg/runtime"
	kt "k8s.io/client-go/testing"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestControllerProvisionsWithoutReadOrAdvanceAndExpires(t *testing.T) {
	r, client, dyn := setup()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	item := createApprove(t, r, "container")
	// A new process must recover approved intent from CRDs.
	restarted := New(client, dyn, r.options)
	done := make(chan struct{})
	go func() { defer close(done); restarted.RunController(ctx, 10*time.Millisecond) }()
	waitFor := func(test func() bool) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for !test() {
			if time.Now().After(deadline) {
				t.Fatal("controller failed to converge")
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	name := "forge-" + item.ID
	waitFor(func() bool {
		_, err := client.AppsV1().Deployments(r.options.Namespace).Get(ctx, name, metav1.GetOptions{})
		return err == nil
	})
	dep, _ := client.AppsV1().Deployments(r.options.Namespace).Get(ctx, name, metav1.GetOptions{})
	dep.Status = appsv1.DeploymentStatus{ReadyReplicas: 1, AvailableReplicas: 1, ObservedGeneration: dep.Generation}
	client.AppsV1().Deployments(r.options.Namespace).UpdateStatus(ctx, dep, metav1.UpdateOptions{})
	svc, _ := client.CoreV1().Services(r.options.Namespace).Get(ctx, name, metav1.GetOptions{})
	if svc == nil {
		t.Fatal("missing Service")
	}
	svc.Spec.ClusterIP = "10.96.0.10"
	client.CoreV1().Services(r.options.Namespace).Update(ctx, svc, metav1.UpdateOptions{})
	waitFor(func() bool { obj, _ := r.load(ctx, item.ID); return record(obj).ReadyAt != nil })
	// Move the lease's creation time into the past instead of sleeping five minutes.
	obj, _ := r.load(ctx, item.ID)
	obj.SetCreationTimestamp(metav1.NewTime(time.Now().Add(-10 * time.Minute)))
	dyn.Resource(Requests).Namespace(r.options.Namespace).Update(ctx, obj, metav1.UpdateOptions{})
	waitFor(func() bool { obj, _ := r.load(ctx, item.ID); return record(obj).State == "Deleted" })
	obj, _ = r.load(ctx, item.ID)
	saved := record(obj)
	if saved.DeletedAt == nil || saved.ApprovedAt == nil || len(saved.Events) < 3 || saved.Steps[2].State != "Completed" {
		t.Fatal(saved)
	}
	deps, _ := client.AppsV1().Deployments(r.options.Namespace).List(ctx, metav1.ListOptions{})
	if len(deps.Items) != 0 {
		t.Fatal("TTL left a Deployment")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("controller did not stop")
	}
}
func TestControllerRetriesPartialCreation(t *testing.T) {
	r, client, dyn := setup()
	ctx := context.Background()
	item := createApprove(t, r, "container")
	fail := true
	client.PrependReactor("create", "services", func(kt.Action) (bool, runtime.Object, error) {
		if fail {
			fail = false
			return true, nil, fmt.Errorf("injected timeout after Deployment creation")
		}
		return false, nil, nil
	})
	if _, err := r.Reconcile(ctx, item.ID); !errors.Is(err, store.ErrUnavailable) {
		t.Fatal(err)
	}
	obj, _ := r.load(ctx, item.ID)
	if record(obj).RetryCount != 1 || record(obj).LastError == "" {
		t.Fatal("failure evidence was not persisted")
	}
	restarted := New(client, dyn, r.options)
	if _, err := restarted.Reconcile(ctx, item.ID); err != nil {
		t.Fatal(err)
	}
	obj, _ = r.load(ctx, item.ID)
	if record(obj).RetryCount != 1 || record(obj).LastError != "" {
		t.Fatal("retry history or recovery status lost")
	}
	deps, _ := client.AppsV1().Deployments(r.options.Namespace).List(ctx, metav1.ListOptions{})
	if len(deps.Items) != 1 {
		t.Fatal("duplicate provider creation")
	}
}

func TestExpiredIntentCannotBeApprovedOrAdvanced(t *testing.T) {
	r, client, _ := setup()
	ctx := context.Background()
	item, _, err := r.CreateRequest(ctx, "expired", spec("container"))
	if err != nil {
		t.Fatal(err)
	}
	r.now = func() time.Time { return time.Now().Add(10 * time.Minute) }
	if _, err := r.Transition(ctx, item.ID, "approve"); !errors.Is(err, store.ErrConflict) {
		t.Fatal("expired request approved", err)
	}
	deps, _ := client.AppsV1().Deployments(r.options.Namespace).List(ctx, metav1.ListOptions{})
	if len(deps.Items) != 0 {
		t.Fatal("expired intent created resources")
	}
}
