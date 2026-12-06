# Tenant self-service environments

## Local setup

Install the updated CRD and runtime RBAC, then prepare the two interview tenants:

```bash
kubectl --kubeconfig .local/kubeconfig apply -f deploy/crds/workloadrequests.yaml
kubectl --kubeconfig .local/kubeconfig apply -f deploy/live-rbac.yaml
python3 scripts/setup-tenants.py
go run ./cmd/forge-control-plane -addr 127.0.0.1:8088 -mode kubernetes \
  -kubeconfig .local/kubeconfig -tenants .local/tenants.json
```

The setup script creates `forge-alpha` and `forge-beta`, Kubernetes ResourceQuotas, namespace-scoped runtime Roles/RoleBindings, a `forge-tenants` configuration Secret containing credential digests, and ignored local credentials. It is idempotent and preserves existing credentials. Read `.local/demo-credentials.json` locally to sign in; never paste it into an issue or commit it. `operator` is the approver, while `alpha-user` and `beta-user` are tenant members. The server configuration stores SHA-256 digests of randomly generated 256-bit bearer credentials. Keep HTTP limited to the private demonstration network; an Internet deployment needs TLS and managed identity. Static bearer authentication is intentionally a local-lab identity implementation, not an OIDC integration.

Use the dashboard's API connection form, or send `Authorization: Bearer <credential>`. Administrators select a tenant with `X-Forge-Tenant`; tenant members cannot select another tenant. Credentials are never accepted in query strings or request specifications. The same tenant repository serves all users in that tenant. `GET /api/v1/session` returns the authenticated identity, role, selected tenant, and authorized tenant choices. Only administrators can approve or manually advance. Members can request, list, inspect and cancel their tenant's environments. Metrics and snapshots require authentication as well. Unauthenticated health checks disclose no tenant resources.

## Durable reservations and isolation

Each tenant has its own operator-configured namespace and WorkloadRequest records. Namespaces cannot be supplied by API callers. Admission sums CPU, memory and environment counts across all non-Deleted records, including PendingApproval and Deleting. Quota check and request creation are serialized within the active writer. CRDs are the reservation ledger, so restart does not reset accounting. Replays are resolved before quota checking; deleted records remain replay tombstones. Kubernetes ResourceQuota additionally limits admitted workload resources. Reservation totals are not actual utilization, nor a guarantee of physical capacity. Decreasing quotas below current reservations blocks new requests and does not evict existing environments.

One Kubernetes Lease gates the HTTP writer and all tenant controllers. Standby instances do not serve the API; deploy one replica with Recreate strategy for this lab. The writer exits on leadership loss. Graceful shutdown does not immediately release the lease, so a restart may wait up to 45 seconds. This coordinates cooperating Forge processes, not arbitrary direct Kubernetes writers or storage-level fencing. Operator access to CRDs must remain restricted. Each namespace retains at most 1,000 records including tombstones; an operator retention/archive strategy is needed beyond this lab bound.

Namespace separation and API authorization do not prove network isolation. The default kind CNI does not provide the NetworkPolicy enforcement required for hostile multi-tenancy. No network-isolation claim is made here. Production also needs hardened workload policies, identity rotation, audit retention, enforced networking, and capacity planning. The bootstrap uses admin kubeconfig only for setup; in-cluster runtime RBAC is limited to the configured namespaces plus the writer Lease in `forge-workloads`.
