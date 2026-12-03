package cluster

import (
	"context"
	"errors"
	"fmt"
	"github.com/huiyuecs/forge-control-plane/internal/domain"
	"github.com/huiyuecs/forge-control-plane/internal/store"
	appsv1 "k8s.io/api/apps/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	kubefake "k8s.io/client-go/kubernetes/fake"
	kt "k8s.io/client-go/testing"
	"sync/atomic"
	"testing"
)

func setup() (*Repository, *kubefake.Clientset, *dynamicfake.FakeDynamicClient) {
	dyn := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{Requests: "WorkloadRequestList", VMs: "VirtualMachineList", VMIs: "VirtualMachineInstanceList"})
	client := kubefake.NewSimpleClientset()
	var ids atomic.Int64
	assign := func(action kt.Action) (bool, runtime.Object, error) {
		if create, ok := action.(kt.CreateAction); ok {
			obj, _ := meta.Accessor(create.GetObject())
			obj.SetUID(types.UID(fmt.Sprintf("uid-%d", ids.Add(1))))
		}
		return false, nil, nil
	}
	dyn.PrependReactor("create", "*", assign)
	client.PrependReactor("create", "*", assign)
	repo := New(client, dyn, Options{Namespace: "forge-test", Region: "us-west", ContainerImage: "nginx:test", VMImage: "disk:test"})
	return repo, client, dyn
}
func spec(kind string) domain.Spec {
	return domain.Spec{Name: "test-env", Kind: kind, Region: "us-west", CPU: 1, MemoryGiB: 1, TTLMinutes: 5}
}
func createApprove(t *testing.T, r *Repository, kind string) domain.Request {
	t.Helper()
	ctx := context.Background()
	item, _, err := r.CreateRequest(ctx, "key", spec(kind))
	if err != nil {
		t.Fatal(err)
	}
	item, err = r.Transition(ctx, item.ID, "approve")
	if err != nil {
		t.Fatal(err)
	}
	return item
}
func TestKubernetesLifecycleAndRestart(t *testing.T) {
	r, client, dyn := setup()
	ctx := context.Background()
	item, created, err := r.CreateRequest(ctx, "key", spec("container"))
	if err != nil || !created {
		t.Fatal(err)
	}
	restarted := New(client, dyn, r.options)
	replayed, created, err := restarted.CreateRequest(ctx, "key", spec("container"))
	if err != nil || created || replayed.ID != item.ID {
		t.Fatal("durable idempotency", err)
	}
	if _, err = r.Transition(ctx, item.ID, "advance"); !errors.Is(err, store.ErrConflict) {
		t.Fatal("approval boundary", err)
	}
	_, err = r.Transition(ctx, item.ID, "approve")
	if err != nil {
		t.Fatal(err)
	}
	item, err = r.Transition(ctx, item.ID, "advance")
	if err != nil || item.State != "Provisioning" || len(item.Resources) != 2 {
		t.Fatal(item, err)
	}
	name := "forge-" + item.ID
	dep, _ := client.AppsV1().Deployments(r.options.Namespace).Get(ctx, name, metav1.GetOptions{})
	if dep.Spec.Template.Spec.Containers[0].Image != "nginx:test" {
		t.Fatal(dep)
	}
	dep.Status = appsv1.DeploymentStatus{ReadyReplicas: 1, AvailableReplicas: 1, ObservedGeneration: dep.Generation}
	client.AppsV1().Deployments(r.options.Namespace).UpdateStatus(ctx, dep, metav1.UpdateOptions{})
	svc, _ := client.CoreV1().Services(r.options.Namespace).Get(ctx, name, metav1.GetOptions{})
	svc.Spec.ClusterIP = "10.96.0.10"
	client.CoreV1().Services(r.options.Namespace).Update(ctx, svc, metav1.UpdateOptions{})
	item, err = restarted.GetRequest(ctx, item.ID)
	if err != nil || item.State != "Ready" || item.Simulated {
		t.Fatal(item, err)
	}
	item, err = r.DeleteRequest(ctx, item.ID)
	if err != nil || item.State != "Deleting" {
		t.Fatal(item, err)
	}
	item, err = restarted.GetRequest(ctx, item.ID)
	if err != nil || item.State != "Deleted" {
		t.Fatal(item, err)
	}
	if _, err = client.AppsV1().Deployments(r.options.Namespace).Get(ctx, name, metav1.GetOptions{}); !apierrors.IsNotFound(err) {
		t.Fatal(err)
	}
	replayed, created, err = r.CreateRequest(ctx, "key", spec("container"))
	if err != nil || created || replayed.State != "Deleted" {
		t.Fatal("tombstone replay", err)
	}
}
func TestForeignResourceCannotBeAdoptedOrDeleted(t *testing.T) {
	r, client, _ := setup()
	ctx := context.Background()
	item := createApprove(t, r, "container")
	name := "forge-" + item.ID
	_, err := client.AppsV1().Deployments(r.options.Namespace).Create(ctx, &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: name}}, metav1.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = r.Transition(ctx, item.ID, "advance"); !errors.Is(err, store.ErrConflict) {
		t.Fatal(err)
	}
	if _, err = r.DeleteRequest(ctx, item.ID); !errors.Is(err, store.ErrConflict) {
		t.Fatal(err)
	}
	if _, err = client.AppsV1().Deployments(r.options.Namespace).Get(ctx, name, metav1.GetOptions{}); err != nil {
		t.Fatal("foreign resource deleted", err)
	}
}
func TestChangedSpecInvalidatesApprovalAndRegionIsBounded(t *testing.T) {
	r, _, dyn := setup()
	ctx := context.Background()
	invalid := spec("container")
	invalid.Region = "us-east"
	if _, _, err := r.CreateRequest(ctx, "other", invalid); !errors.Is(err, store.ErrInvalid) {
		t.Fatal(err)
	}
	item, _, _ := r.CreateRequest(ctx, "key", spec("container"))
	obj, _ := dyn.Resource(Requests).Namespace(r.options.Namespace).Get(ctx, item.ID, metav1.GetOptions{})
	unstructured.SetNestedField(obj.Object, int64(2), "spec", "cpu")
	dyn.Resource(Requests).Namespace(r.options.Namespace).Update(ctx, obj, metav1.UpdateOptions{})
	if _, err := r.Transition(ctx, item.ID, "approve"); !errors.Is(err, store.ErrConflict) {
		t.Fatal(err)
	}
}
func TestKubeVirtManifestReadinessAndDelete(t *testing.T) {
	r, _, dyn := setup()
	ctx := context.Background()
	item := createApprove(t, r, "vm")
	item, err := r.Transition(ctx, item.ID, "advance")
	if err != nil || item.State != "Provisioning" {
		t.Fatal(item, err)
	}
	name := "forge-" + item.ID
	vm, err := dyn.Resource(VMs).Namespace(r.options.Namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	strategy, _, _ := unstructured.NestedString(vm.Object, "spec", "runStrategy")
	if strategy != "Always" {
		t.Fatal(strategy)
	}
	vm.Object["status"] = map[string]any{"ready": true}
	dyn.Resource(VMs).Namespace(r.options.Namespace).UpdateStatus(ctx, vm, metav1.UpdateOptions{})
	vmi := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "kubevirt.io/v1", "kind": "VirtualMachineInstance", "metadata": map[string]any{"name": name, "namespace": r.options.Namespace}, "status": map[string]any{"phase": "Running", "conditions": []any{map[string]any{"type": "Ready", "status": "True"}}}}}
	vmi.SetOwnerReferences([]metav1.OwnerReference{{UID: vm.GetUID(), Name: name, Kind: "VirtualMachine", APIVersion: "kubevirt.io/v1"}})
	dyn.Resource(VMIs).Namespace(r.options.Namespace).Create(ctx, vmi, metav1.CreateOptions{})
	item, err = r.GetRequest(ctx, item.ID)
	if err != nil || item.State != "Ready" {
		t.Fatal(item, err)
	}
	item, err = r.DeleteRequest(ctx, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	item, err = r.GetRequest(ctx, item.ID)
	if err != nil || item.State != "Deleted" {
		t.Fatal(item, err)
	}
}
func TestPartialCreateRetryDoesNotDuplicateDeployment(t *testing.T) {
	r, client, _ := setup()
	ctx := context.Background()
	item := createApprove(t, r, "container")
	fail := true
	client.PrependReactor("create", "services", func(kt.Action) (bool, runtime.Object, error) {
		if fail {
			fail = false
			return true, nil, fmt.Errorf("temporary provider outage")
		}
		return false, nil, nil
	})
	if _, err := r.Transition(ctx, item.ID, "advance"); !errors.Is(err, store.ErrUnavailable) {
		t.Fatal(err)
	}
	if _, err := r.Transition(ctx, item.ID, "advance"); err != nil {
		t.Fatal(err)
	}
	deps, _ := client.AppsV1().Deployments(r.options.Namespace).List(ctx, metav1.ListOptions{})
	if len(deps.Items) != 1 {
		t.Fatal("duplicate child", len(deps.Items))
	}
}
func TestStatusConflictIsRetried(t *testing.T) {
	r, _, dyn := setup()
	ctx := context.Background()
	item, _, _ := r.CreateRequest(ctx, "key", spec("container"))
	count := 0
	dyn.PrependReactor("update", "workloadrequests", func(a kt.Action) (bool, runtime.Object, error) {
		if a.GetSubresource() == "status" && count == 0 {
			count++
			return true, nil, apierrors.NewConflict(Requests.GroupResource(), item.ID, fmt.Errorf("concurrent update"))
		}
		return false, nil, nil
	})
	if _, err := r.Transition(ctx, item.ID, "approve"); err != nil || count != 1 {
		t.Fatal(err, count)
	}
}

func TestCancelPendingDoesNotInventApproval(t *testing.T) {
	r, client, _ := setup()
	ctx := context.Background()
	item, _, err := r.CreateRequest(ctx, "cancel", spec("container"))
	if err != nil {
		t.Fatal(err)
	}
	item, err = r.DeleteRequest(ctx, item.ID)
	if err != nil || item.State != "Deleted" || item.Steps[0].State != "Pending" {
		t.Fatal(item, err)
	}
	deps, _ := client.AppsV1().Deployments(r.options.Namespace).List(ctx, metav1.ListOptions{})
	if len(deps.Items) != 0 {
		t.Fatal("cancel created a Deployment")
	}
}
