package cluster

import (
	"context"
	"fmt"
	"github.com/huiyuecs/forge-control-plane/internal/domain"
	"github.com/huiyuecs/forge-control-plane/internal/store"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/intstr"
)

func childName(obj *unstructured.Unstructured) string { return "forge-" + obj.GetName() }
func owned(meta metav1.Object, owner *unstructured.Unstructured) bool {
	for _, ref := range meta.GetOwnerReferences() {
		if ref.UID == owner.GetUID() && ref.UID != "" && ref.Kind == "WorkloadRequest" {
			return true
		}
	}
	return false
}
func ownership(obj *unstructured.Unstructured) []metav1.OwnerReference {
	controller := true
	return []metav1.OwnerReference{{APIVersion: obj.GetAPIVersion(), Kind: "WorkloadRequest", Name: obj.GetName(), UID: obj.GetUID(), Controller: &controller}}
}
func (r *Repository) observe(ctx context.Context, obj *unstructured.Unstructured, ensure bool) (domain.Request, error) {
	if obj.GetUID() == "" {
		return domain.Request{}, store.ErrConflict
	}
	item := record(obj)
	var ready bool
	var refs []domain.ResourceRef
	var message string
	var err error
	if item.Spec.Kind == "container" {
		ready, refs, message, err = r.container(ctx, obj, ensure)
	} else {
		ready, refs, message, err = r.vm(ctx, obj, ensure)
	}
	if err != nil {
		return item, err
	}
	phase := "Provisioning"
	if ready {
		phase = "Ready"
	}
	return r.saveStatus(ctx, item.ID, phase, message, refs)
}
func (r *Repository) container(ctx context.Context, obj *unstructured.Unstructured, ensure bool) (bool, []domain.ResourceRef, string, error) {
	spec := record(obj).Spec
	name := childName(obj)
	namespace := r.options.Namespace
	labels := map[string]string{"app.kubernetes.io/managed-by": manager, "forge.huiyuecs.dev/request": obj.GetName()}
	dep, err := r.client.AppsV1().Deployments(namespace).Get(ctx, name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) && ensure {
		replicas := int32(1)
		port := int32(80)
		dep = &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace, Labels: labels, OwnerReferences: ownership(obj)}, Spec: appsv1.DeploymentSpec{Replicas: &replicas, Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"forge.huiyuecs.dev/request": obj.GetName()}}, Template: corev1.PodTemplateSpec{ObjectMeta: metav1.ObjectMeta{Labels: labels}, Spec: corev1.PodSpec{AutomountServiceAccountToken: boolPointer(false), Containers: []corev1.Container{{Name: "workload", Image: r.options.ContainerImage, Ports: []corev1.ContainerPort{{ContainerPort: port}}, Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse(fmt.Sprint(spec.CPU)), corev1.ResourceMemory: resource.MustParse(fmt.Sprintf("%dGi", spec.MemoryGiB))}, Limits: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse(fmt.Sprint(spec.CPU)), corev1.ResourceMemory: resource.MustParse(fmt.Sprintf("%dGi", spec.MemoryGiB))}}, ReadinessProbe: &corev1.Probe{ProbeHandler: corev1.ProbeHandler{HTTPGet: &corev1.HTTPGetAction{Path: "/", Port: intstr.FromInt32(port)}}, InitialDelaySeconds: 2, PeriodSeconds: 2}}}}}}}
		dep, err = r.client.AppsV1().Deployments(namespace).Create(ctx, dep, metav1.CreateOptions{})
		if apierrors.IsAlreadyExists(err) {
			dep, err = r.client.AppsV1().Deployments(namespace).Get(ctx, name, metav1.GetOptions{})
		}
	}
	if apierrors.IsNotFound(err) {
		return false, nil, "Deployment does not exist; advance the approved request to create it.", nil
	}
	if err != nil {
		return false, nil, "", store.ErrUnavailable
	}
	if !owned(dep, obj) {
		return false, nil, "", store.ErrConflict
	}
	refs := []domain.ResourceRef{{Kind: "Deployment", Name: name, Namespace: namespace}}
	service, err := r.client.CoreV1().Services(namespace).Get(ctx, name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) && ensure {
		service, err = r.client.CoreV1().Services(namespace).Create(ctx, &corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace, Labels: labels, OwnerReferences: ownership(obj)}, Spec: corev1.ServiceSpec{Type: corev1.ServiceTypeClusterIP, Selector: map[string]string{"forge.huiyuecs.dev/request": obj.GetName()}, Ports: []corev1.ServicePort{{Name: "http", Port: 80, TargetPort: intstr.FromInt(80)}}}}, metav1.CreateOptions{})
		if apierrors.IsAlreadyExists(err) {
			service, err = r.client.CoreV1().Services(namespace).Get(ctx, name, metav1.GetOptions{})
		}
	}
	if apierrors.IsNotFound(err) {
		return false, refs, "Service is absent; advance to repair owned resources.", nil
	}
	if err != nil {
		return false, refs, "", store.ErrUnavailable
	}
	if !owned(service, obj) {
		return false, refs, "", store.ErrConflict
	}
	refs = append(refs, domain.ResourceRef{Kind: "Service", Name: name, Namespace: namespace})
	ready := dep.Status.ObservedGeneration >= dep.Generation && dep.Status.ReadyReplicas >= 1 && dep.Status.AvailableReplicas >= 1 && service.Spec.ClusterIP != ""
	message := fmt.Sprintf("Deployment readiness: %d/1 replicas; cluster Service %s.", dep.Status.ReadyReplicas, service.Spec.ClusterIP)
	for _, condition := range dep.Status.Conditions {
		if condition.Type == appsv1.DeploymentProgressing && condition.Status == corev1.ConditionFalse {
			message = condition.Reason + ": " + condition.Message
		}
	}
	return ready, refs, message, nil
}
func boolPointer(v bool) *bool { return &v }
func (r *Repository) vm(ctx context.Context, obj *unstructured.Unstructured, ensure bool) (bool, []domain.ResourceRef, string, error) {
	name := childName(obj)
	namespace := r.options.Namespace
	client := r.dynamic.Resource(VMs).Namespace(namespace)
	vm, err := client.Get(ctx, name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) && ensure {
		spec := record(obj).Spec
		vm = &unstructured.Unstructured{Object: map[string]any{"apiVersion": "kubevirt.io/v1", "kind": "VirtualMachine", "metadata": map[string]any{"name": name, "namespace": namespace, "labels": map[string]any{"app.kubernetes.io/managed-by": manager}}, "spec": map[string]any{"runStrategy": "Always", "template": map[string]any{"metadata": map[string]any{"labels": map[string]any{"forge.huiyuecs.dev/request": obj.GetName()}}, "spec": map[string]any{"domain": map[string]any{"cpu": map[string]any{"cores": int64(spec.CPU)}, "resources": map[string]any{"requests": map[string]any{"memory": fmt.Sprintf("%dGi", spec.MemoryGiB)}}, "devices": map[string]any{"disks": []any{map[string]any{"name": "rootdisk", "disk": map[string]any{"bus": "virtio"}}}, "interfaces": []any{map[string]any{"name": "default", "masquerade": map[string]any{}}}}}, "networks": []any{map[string]any{"name": "default", "pod": map[string]any{}}}, "volumes": []any{map[string]any{"name": "rootdisk", "containerDisk": map[string]any{"image": r.options.VMImage}}}}}}}}
		vm.SetOwnerReferences(ownership(obj))
		vm, err = client.Create(ctx, vm, metav1.CreateOptions{})
		if apierrors.IsAlreadyExists(err) {
			vm, err = client.Get(ctx, name, metav1.GetOptions{})
		}
	}
	if apierrors.IsNotFound(err) && !ensure {
		return false, nil, "VirtualMachine does not exist; advance after approval. KubeVirt must be installed.", nil
	}
	if err != nil {
		return false, nil, "", store.ErrUnavailable
	}
	if !owned(vm, obj) {
		return false, nil, "", store.ErrConflict
	}
	refs := []domain.ResourceRef{{Kind: "VirtualMachine", Name: name, Namespace: namespace}}
	ready, _, _ := unstructured.NestedBool(vm.Object, "status", "ready")
	vmi, err := r.dynamic.Resource(VMIs).Namespace(namespace).Get(ctx, name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return false, refs, "VM created; waiting for its VirtualMachineInstance.", nil
	}
	if err != nil {
		return false, refs, "", store.ErrUnavailable
	}
	validOwner := false
	for _, ref := range vmi.GetOwnerReferences() {
		if ref.UID == vm.GetUID() && ref.UID != "" {
			validOwner = true
		}
	}
	if !validOwner {
		return false, refs, "", store.ErrConflict
	}
	phase, _, _ := unstructured.NestedString(vmi.Object, "status", "phase")
	vmiReady := false
	conditions, _, _ := unstructured.NestedSlice(vmi.Object, "status", "conditions")
	for _, raw := range conditions {
		if c, ok := raw.(map[string]any); ok && c["type"] == "Ready" && c["status"] == "True" {
			vmiReady = true
		}
	}
	return ready && vmiReady && phase == "Running", refs, "VirtualMachineInstance phase: " + phase, nil
}
func (r *Repository) deleteResources(ctx context.Context, obj *unstructured.Unstructured) (domain.Request, error) {
	name := childName(obj)
	ns := r.options.Namespace
	remaining := false
	// Never delete an object based on its name alone. Owner UID and deletion preconditions protect foreign resources.
	remove := func(meta metav1.Object, del func(metav1.DeleteOptions) error) error {
		if !owned(meta, obj) {
			return store.ErrConflict
		}
		remaining = true
		uid := meta.GetUID()
		policy := metav1.DeletePropagationForeground
		err := del(metav1.DeleteOptions{Preconditions: &metav1.Preconditions{UID: &uid}, PropagationPolicy: &policy})
		if apierrors.IsNotFound(err) {
			return nil
		}
		return err
	}
	if record(obj).Spec.Kind == "container" {
		dep, err := r.client.AppsV1().Deployments(ns).Get(ctx, name, metav1.GetOptions{})
		if err == nil {
			err = remove(dep, func(o metav1.DeleteOptions) error { return r.client.AppsV1().Deployments(ns).Delete(ctx, name, o) })
		}
		if err != nil && !apierrors.IsNotFound(err) {
			return domain.Request{}, err
		}
		svc, err := r.client.CoreV1().Services(ns).Get(ctx, name, metav1.GetOptions{})
		if err == nil {
			err = remove(svc, func(o metav1.DeleteOptions) error { return r.client.CoreV1().Services(ns).Delete(ctx, name, o) })
		}
		if err != nil && !apierrors.IsNotFound(err) {
			return domain.Request{}, err
		}
	} else {
		vm, err := r.dynamic.Resource(VMs).Namespace(ns).Get(ctx, name, metav1.GetOptions{})
		if err == nil {
			err = remove(vm, func(o metav1.DeleteOptions) error { return r.dynamic.Resource(VMs).Namespace(ns).Delete(ctx, name, o) })
		}
		if err != nil && !apierrors.IsNotFound(err) {
			return domain.Request{}, err
		}
	}
	if remaining {
		return r.saveStatus(ctx, obj.GetName(), "Deleting", "Deletion requested; poll until owned resources disappear.", record(obj).Resources)
	}
	return r.saveStatus(ctx, obj.GetName(), "Deleted", "Owned resources are absent. Request retained as an idempotency tombstone.", nil)
}
