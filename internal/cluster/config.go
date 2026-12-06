// Package cluster implements a namespace-scoped, durable Kubernetes request repository.
package cluster

import (
	"context"
	"fmt"
	"github.com/huiyuecs/forge-control-plane/internal/store"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"strings"
	"sync"
	"time"
)

var Requests = schema.GroupVersionResource{Group: "forge.huiyuecs.dev", Version: "v1alpha1", Resource: "workloadrequests"}
var VMs = schema.GroupVersionResource{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachines"}
var VMIs = schema.GroupVersionResource{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachineinstances"}

const manager = "forge-control-plane"
const hashAnnotation = "forge.huiyuecs.dev/spec-sha256"

type Options struct {
	Namespace, Region, ContainerImage, VMImage, TenantID string
	Quota                                                *store.Quota
}
type Repository struct {
	client   kubernetes.Interface
	dynamic  dynamic.Interface
	options  Options
	createMu sync.Mutex
	locks    [64]sync.Mutex
	now      func() time.Time
	control  controllerMetrics
}

func New(client kubernetes.Interface, dyn dynamic.Interface, o Options) *Repository {
	return &Repository{client: client, dynamic: dyn, options: o, now: time.Now}
}
func Connect(kubeconfig, contextName string, o Options) (*Repository, error) {
	if o.Namespace == "" || o.Namespace == "default" || strings.HasPrefix(o.Namespace, "kube-") {
		return nil, fmt.Errorf("choose a dedicated non-system namespace")
	}
	var config *rest.Config
	var err error
	if kubeconfig == "" {
		config, err = rest.InClusterConfig()
	} else {
		rules := &clientcmd.ClientConfigLoadingRules{ExplicitPath: kubeconfig}
		config, err = clientcmd.NewNonInteractiveDeferredLoadingClientConfig(rules, &clientcmd.ConfigOverrides{CurrentContext: contextName}).ClientConfig()
	}
	if err != nil {
		return nil, fmt.Errorf("load cluster credentials: %w", err)
	}
	config.Timeout = 20 * time.Second
	config.UserAgent = "forge-control-plane"
	client, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, err
	}
	dyn, err := dynamic.NewForConfig(config)
	if err != nil {
		return nil, err
	}
	return New(client, dyn, o), nil
}
func (r *Repository) Config() store.Config {
	return store.Config{Mode: "kubernetes", Namespace: r.options.Namespace, Region: r.options.Region, TenantID: r.options.TenantID, Quota: r.options.Quota, Automatic: true}
}
func (r *Repository) Check(ctx context.Context) error {
	_, err := r.dynamic.Resource(Requests).Namespace(r.options.Namespace).List(ctx, metav1.ListOptions{Limit: 1})
	if err != nil {
		return fmt.Errorf("WorkloadRequest API/namespace access unavailable: %w", store.ErrUnavailable)
	}
	return nil
}
func (r *Repository) Capabilities(ctx context.Context) []store.Capability {
	status := "Available"
	if _, err := r.dynamic.Resource(VMs).Namespace(r.options.Namespace).List(ctx, metav1.ListOptions{Limit: 1}); err != nil {
		status = "Unavailable (CRD, API, or RBAC)"
	}
	return []store.Capability{{Name: "Kubernetes", Status: "Live adapter"}, {Name: "KubeVirt", Status: status}}
}
