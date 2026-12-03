package cluster

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/huiyuecs/forge-control-plane/internal/api"
	"github.com/huiyuecs/forge-control-plane/internal/domain"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// Opt-in: this test creates and removes its own unique namespace on the selected cluster.
func TestLiveKubernetesLifecycle(t *testing.T) { runLiveLifecycle(t, "container") }
func TestLiveKubeVirtLifecycle(t *testing.T) {
	if os.Getenv("FORGE_TEST_KUBEVIRT") != "1" {
		t.Skip("set FORGE_TEST_KUBEVIRT=1 only on a compatible KubeVirt cluster")
	}
	runLiveLifecycle(t, "vm")
}
func runLiveLifecycle(t *testing.T, kind string) {
	kubeconfig := os.Getenv("FORGE_TEST_KUBECONFIG")
	if kubeconfig == "" {
		t.Skip("set FORGE_TEST_KUBECONFIG to explicitly allow real-cluster integration")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	namespace := fmt.Sprintf("forge-e2e-%d", time.Now().UnixNano())
	image := os.Getenv("FORGE_TEST_CONTAINER_IMAGE")
	if image == "" {
		image = "nginx:1.27-alpine"
	}
	r, err := Connect(kubeconfig, "", Options{Namespace: namespace, Region: "us-west", ContainerImage: image, VMImage: "quay.io/kubevirt/cirros-container-disk-demo:v1.6.0"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = r.client.CoreV1().Namespaces().Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: namespace, Labels: map[string]string{"app.kubernetes.io/managed-by": manager}}}, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 30*time.Second)
		defer stop()
		if err := r.client.CoreV1().Namespaces().Delete(cleanup, namespace, metav1.DeleteOptions{}); err != nil {
			t.Errorf("namespace cleanup: %v", err)
		}
	}()
	call := func(h http.Handler, method, path, body string) (int, domain.Request) {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "live-e2e")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		var item domain.Request
		json.Unmarshal(w.Body.Bytes(), &item)
		if w.Code >= 400 {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
		return w.Code, item
	}
	handler := api.New(r, "../../web")
	body := fmt.Sprintf(`{"name":"live-e2e","kind":%q,"region":"us-west","cpu":1,"memoryGiB":1,"ttlMinutes":5}`, kind)
	status, item := call(handler, "POST", "/api/v1/requests", body)
	if status != 202 || item.Simulated {
		t.Fatal(status, item)
	}
	path := "/api/v1/requests/" + item.ID
	// Recreate the repository to prove the request and idempotency key are cluster-backed.
	restarted := New(r.client, r.dynamic, r.options)
	handler = api.New(restarted, "../../web")
	status, replayed := call(handler, "POST", "/api/v1/requests", body)
	if status != 200 || replayed.ID != item.ID {
		t.Fatal("restart replay", status, replayed)
	}
	call(handler, "POST", path+"/approve", "")
	call(handler, "POST", path+"/advance", "")
	wait := func(goal string) {
		t.Helper()
		for {
			_, item = call(handler, "GET", path, "")
			if item.State == goal {
				return
			}
			select {
			case <-ctx.Done():
				t.Fatalf("waiting for %s: last state %s: %s", goal, item.State, item.Message)
			case <-time.After(time.Second):
			}
		}
	}
	wait("Ready")
	t.Logf("LIVE READY: %s namespace=%s resources=%v", item.ID, namespace, item.Resources)
	name := "forge-" + item.ID
	if kind == "container" {
		dep, err := r.client.AppsV1().Deployments(namespace).Get(ctx, name, metav1.GetOptions{})
		if err != nil || dep.Status.ReadyReplicas != 1 {
			t.Fatal("actual Deployment readiness", err)
		}
		service, err := r.client.CoreV1().Services(namespace).Get(ctx, name, metav1.GetOptions{})
		if err != nil || service.Spec.ClusterIP == "" {
			t.Fatal("actual cluster Service", err)
		}
	} else {
		if _, err := r.dynamic.Resource(VMs).Namespace(namespace).Get(ctx, name, metav1.GetOptions{}); err != nil {
			t.Fatal("actual VirtualMachine", err)
		}
	}
	call(handler, "DELETE", path, "")
	wait("Deleted")
	if kind == "container" {
		if _, err = r.client.AppsV1().Deployments(namespace).Get(ctx, name, metav1.GetOptions{}); !apierrors.IsNotFound(err) {
			t.Fatal("Deployment still exists", err)
		}
		if _, err = r.client.CoreV1().Services(namespace).Get(ctx, name, metav1.GetOptions{}); !apierrors.IsNotFound(err) {
			t.Fatal("Service still exists", err)
		}
	} else {
		if _, err = r.dynamic.Resource(VMs).Namespace(namespace).Get(ctx, name, metav1.GetOptions{}); !apierrors.IsNotFound(err) {
			t.Fatal("VM still exists", err)
		}
		if _, err = r.dynamic.Resource(VMIs).Namespace(namespace).Get(ctx, name, metav1.GetOptions{}); !apierrors.IsNotFound(err) {
			t.Fatal("VMI still exists", err)
		}
	}
	status, item = call(handler, "POST", "/api/v1/requests", body)
	if status != 200 || item.State != "Deleted" {
		t.Fatal("deleted replay must not recreate resources", item)
	}
	t.Logf("LIVE DELETED: %s resources absent; durable tombstone retained until namespace cleanup", kind)
}
