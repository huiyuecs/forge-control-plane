package cluster

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/huiyuecs/forge-control-plane/internal/domain"
	"github.com/huiyuecs/forge-control-plane/internal/store"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/util/retry"
	"reflect"
	"sort"
	"strings"
	"time"
)

func digest(v any) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func requestID(key string) string { return "req-" + digest(key)[:24] }
func (r *Repository) lock(id string) func() {
	h := sha256.Sum256([]byte(id))
	m := &r.locks[int(h[0])%len(r.locks)]
	m.Lock()
	return m.Unlock
}
func asMap(v any) map[string]any {
	b, _ := json.Marshal(v)
	var out map[string]any
	json.Unmarshal(b, &out)
	return out
}
func (r *Repository) load(ctx context.Context, id string) (*unstructured.Unstructured, error) {
	if !strings.HasPrefix(id, "req-") || len(id) != 28 {
		return nil, store.ErrNotFound
	}
	obj, err := r.dynamic.Resource(Requests).Namespace(r.options.Namespace).Get(ctx, id, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, store.ErrUnavailable
	}
	if obj.GetLabels()["app.kubernetes.io/managed-by"] != manager {
		return nil, store.ErrConflict
	}
	var spec domain.Spec
	b, _ := json.Marshal(obj.Object["spec"])
	if json.Unmarshal(b, &spec) != nil || spec.Validate() != nil || obj.GetAnnotations()[hashAnnotation] != digest(spec) {
		return nil, store.ErrConflict
	}
	approvedHash, _, _ := unstructured.NestedString(obj.Object, "status", "approvedSpecHash")
	if approvedHash != "" && approvedHash != digest(spec) {
		return nil, store.ErrConflict
	}
	return obj, nil
}
func record(obj *unstructured.Unstructured) domain.Request {
	var spec domain.Spec
	b, _ := json.Marshal(obj.Object["spec"])
	json.Unmarshal(b, &spec)
	created := obj.GetCreationTimestamp().Time
	if created.IsZero() {
		created, _ = time.Parse(time.RFC3339Nano, obj.GetAnnotations()["forge.huiyuecs.dev/requested-at"])
	}
	r := domain.Request{CreatedAt: created, ExpiresAt: created.Add(time.Duration(spec.TTLMinutes) * time.Minute), RequestedBy: obj.GetAnnotations()["forge.huiyuecs.dev/requested-by"], ID: obj.GetName(), Spec: spec, State: "PendingApproval", Simulated: false, Steps: []domain.Step{{Name: "Approved request", State: "Pending"}, {Name: "Create provider resources", State: "Pending"}, {Name: "Observe actual readiness", State: "Pending"}}}
	if status, ok := obj.Object["status"].(map[string]any); ok {
		if phase, ok := status["phase"].(string); ok && phase != "" {
			r.State = phase
		}
		r.Message, _ = status["message"].(string)
		r.ApprovedBy, _ = status["approvedBy"].(string)
		r.LastError, _ = status["lastError"].(string)
		if count, ok, _ := unstructured.NestedInt64(obj.Object, "status", "retryCount"); ok {
			r.RetryCount = int(count)
		}
		for field, target := range map[string]**time.Time{"approvedAt": &r.ApprovedAt, "readyAt": &r.ReadyAt, "deletedAt": &r.DeletedAt} {
			if value, ok := status[field].(string); ok {
				if parsed, err := time.Parse(time.RFC3339Nano, value); err == nil {
					*target = &parsed
				}
			}
		}
		events, _ := json.Marshal(status["events"])
		json.Unmarshal(events, &r.Events)
		b, _ := json.Marshal(status["resources"])
		json.Unmarshal(b, &r.Resources)
	}
	approved, _, _ := unstructured.NestedBool(obj.Object, "status", "approved")
	if approved || r.State == "Provisioning" || r.State == "Ready" {
		r.Steps[0].State = "Completed"
	}
	if len(r.Resources) > 0 || r.ReadyAt != nil {
		r.Steps[1].State = "Completed"
	}
	if r.ReadyAt != nil || r.State == "Ready" {
		r.Steps[2].State = "Completed"
	}
	return r
}
func (r *Repository) saveStatus(ctx context.Context, id, phase, message string, refs []domain.ResourceRef) (domain.Request, error) {
	var result domain.Request
	err := retry.RetryOnConflict(retry.DefaultBackoff, func() error {
		obj, err := r.load(ctx, id)
		if err != nil {
			return err
		}
		current := record(obj).State
		if (current == "Deleting" || current == "Deleted") && phase != "Deleting" && phase != "Deleted" {
			return store.ErrConflict
		}
		approved, _, _ := unstructured.NestedBool(obj.Object, "status", "approved")
		approved = approved || phase == "Provisioning" || phase == "Ready" || current == "Provisioning" || current == "Ready"
		status, _, _ := unstructured.NestedMap(obj.Object, "status")
		if status == nil {
			status = map[string]any{}
		}
		previous := record(obj)
		now := r.now().UTC().Format(time.RFC3339Nano)
		status["approved"] = approved
		if approved && status["approvedAt"] == nil {
			status["approvedAt"], status["approvedBy"], status["approvedSpecHash"] = now, store.Actor(ctx), digest(previous.Spec)
		}
		if phase == "Ready" && status["readyAt"] == nil {
			status["readyAt"] = now
		}
		if phase == "Deleted" && status["deletedAt"] == nil {
			status["deletedAt"] = now
		}
		status["phase"], status["message"], status["resources"], status["observedGeneration"] = phase, message, toSlice(refs), obj.GetGeneration()
		status["lastError"] = ""
		if previous.State != phase {
			events, _, _ := unstructured.NestedSlice(obj.Object, "status", "events")
			events = append(events, map[string]any{"time": now, "state": phase, "message": message, "actor": store.Actor(ctx)})
			if len(events) > 50 {
				events = events[len(events)-50:]
			}
			status["events"] = events
		}
		if reflect.DeepEqual(obj.Object["status"], status) {
			result = previous
			return nil
		}
		obj.Object["status"] = status
		saved, err := r.dynamic.Resource(Requests).Namespace(r.options.Namespace).UpdateStatus(ctx, obj, metav1.UpdateOptions{})
		if err == nil {
			result = record(saved)
		}
		return err
	})
	if err != nil {
		return result, err
	}
	return result, nil
}
func toSlice(refs []domain.ResourceRef) []any {
	out := make([]any, 0, len(refs))
	for _, ref := range refs {
		out = append(out, asMap(ref))
	}
	return out
}
func (r *Repository) CreateRequest(ctx context.Context, key string, spec domain.Spec) (domain.Request, bool, error) {
	if err := spec.Validate(); err != nil {
		return domain.Request{}, false, fmt.Errorf("%w: %v", store.ErrInvalid, err)
	}
	if spec.Region != r.options.Region {
		return domain.Request{}, false, fmt.Errorf("%w: this cluster serves only %s", store.ErrInvalid, r.options.Region)
	}
	id := requestID(key)
	r.createMu.Lock()
	defer r.createMu.Unlock()
	defer r.lock(id)()
	existing, lookupErr := r.load(ctx, id)
	if lookupErr == nil {
		item := record(existing)
		if item.Spec != spec {
			return item, false, store.ErrConflict
		}
		return item, false, nil
	}
	if lookupErr != store.ErrNotFound {
		return domain.Request{}, false, lookupErr
	}
	items, err := r.ListRequests(ctx)
	if err != nil {
		return domain.Request{}, false, err
	}
	if len(items) >= 1000 {
		return domain.Request{}, false, store.ErrCapacity
	}
	if q := r.options.Quota; q != nil {
		cpu, memory, count := spec.CPU, spec.MemoryGiB, 1
		for _, item := range items {
			if item.State != "Deleted" {
				cpu += item.Spec.CPU
				memory += item.Spec.MemoryGiB
				count++
			}
		}
		if cpu > q.CPU || memory > q.MemoryGiB || count > q.Environments {
			return domain.Request{}, false, store.ErrQuota
		}
	}
	if spec.Kind == "vm" {
		if _, err := r.dynamic.Resource(VMs).Namespace(r.options.Namespace).List(ctx, metav1.ListOptions{Limit: 1}); err != nil {
			return domain.Request{}, false, store.ErrUnavailable
		}
	}
	obj := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "forge.huiyuecs.dev/v1alpha1", "kind": "WorkloadRequest", "metadata": map[string]any{"name": id, "namespace": r.options.Namespace, "labels": map[string]any{"app.kubernetes.io/managed-by": manager}, "annotations": map[string]any{hashAnnotation: digest(spec), "forge.huiyuecs.dev/requested-at": r.now().UTC().Format(time.RFC3339Nano), "forge.huiyuecs.dev/requested-by": store.Actor(ctx)}}, "spec": asMap(spec)}}
	created, err := r.dynamic.Resource(Requests).Namespace(r.options.Namespace).Create(ctx, obj, metav1.CreateOptions{})
	if apierrors.IsAlreadyExists(err) {
		existing, err := r.load(ctx, id)
		if err != nil {
			return domain.Request{}, false, err
		}
		item := record(existing)
		if item.Spec != spec {
			return item, false, store.ErrConflict
		}
		return item, false, nil
	}
	if err != nil {
		return domain.Request{}, false, store.ErrUnavailable
	}
	return record(created), true, nil
}
func (r *Repository) ListRequests(ctx context.Context) ([]domain.Request, error) {
	objects, err := r.dynamic.Resource(Requests).Namespace(r.options.Namespace).List(ctx, metav1.ListOptions{LabelSelector: "app.kubernetes.io/managed-by=" + manager})
	if err != nil {
		return nil, store.ErrUnavailable
	}
	sort.Slice(objects.Items, func(i, j int) bool {
		return objects.Items[i].GetCreationTimestamp().Time.After(objects.Items[j].GetCreationTimestamp().Time)
	})
	items := make([]domain.Request, 0, len(objects.Items))
	for i := range objects.Items {
		obj, err := r.load(ctx, objects.Items[i].GetName())
		if err != nil {
			return nil, err
		}
		items = append(items, record(obj))
	}
	return items, nil
}
func (r *Repository) GetRequest(ctx context.Context, id string) (domain.Request, error) {
	defer r.lock(id)()
	obj, err := r.load(ctx, id)
	if err != nil {
		return domain.Request{}, err
	}
	item := record(obj)
	if item.State == "Deleting" {
		return r.deleteResources(ctx, obj)
	}
	if item.State == "Provisioning" || item.State == "Ready" {
		return r.observe(ctx, obj, false)
	}
	return item, nil
}
func (r *Repository) Transition(ctx context.Context, id, action string) (domain.Request, error) {
	defer r.lock(id)()
	obj, err := r.load(ctx, id)
	if err != nil {
		return domain.Request{}, err
	}
	item := record(obj)
	if !r.now().Before(item.ExpiresAt) {
		return item, store.ErrConflict
	}
	switch action {
	case "approve":
		if item.State == "PendingApproval" {
			return r.saveStatus(ctx, id, "Provisioning", "Approved; the background controller will provision resources.", nil)
		}
		if item.State == "Provisioning" || item.State == "Ready" {
			return item, nil
		}
	case "advance":
		if item.State == "Provisioning" || item.State == "Ready" {
			return r.observe(ctx, obj, true)
		}
	}
	return item, store.ErrConflict
}
func (r *Repository) DeleteRequest(ctx context.Context, id string) (domain.Request, error) {
	defer r.lock(id)()
	obj, err := r.load(ctx, id)
	if err != nil {
		return domain.Request{}, err
	}
	if record(obj).State == "Deleted" {
		return record(obj), nil
	}
	if _, err = r.saveStatus(ctx, id, "Deleting", "Deleting owned resources; waiting for disappearance.", record(obj).Resources); err != nil {
		return domain.Request{}, err
	}
	obj, err = r.load(ctx, id)
	if err != nil {
		return domain.Request{}, err
	}
	return r.deleteResources(ctx, obj)
}
