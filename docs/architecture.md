# Architecture and boundaries

## Purpose

Provide a consistent interface for humans, agents, and partners to request infrastructure and inspect asynchronous outcomes. Preserve the conceptual layers of a unified platform rather than exposing provider-specific commands directly.

## Layers

1. **Clients:** dashboard, future typed agent tools, and partner API clients.
2. **Unified API:** HTTP JSON validation, idempotency, consistent error responses, and asynchronous request status.
3. **Control plane:** resource management; workflow orchestration; desired/observed state reconciliation; policy and reliability; service integration; extensibility.
4. **Adapters:** Kubernetes, KubeVirt, networking, storage, bare metal, GPU compute.
5. **Infrastructure:** test clusters initially. Datacenter-scale operation is a target problem domain, not a validated project capability.

## Implemented scaffold

The default Go mode implements a bounded in-memory simulator. A separate Kubernetes mode uses durable WorkloadRequest CRDs and real provider APIs; see [live cluster details](live-cluster.md). All adapter results are labeled simulation. Request creation validates CPU, memory, TTL, resource name, region, and provider type. Idempotency is scoped to a single demo workspace: equal keys and equal canonical requests return the same operation; conflicting payloads return 409. Validation, idempotency lookup, and insertion are serialized under a mutex.

A new request starts in `PendingApproval`. Approval advances it to `Provisioning`. Explicit simulation steps move it through validation, capacity reservation, provider provisioning, and readiness checking, then to `Ready`. Only the pending operation can be approved. Each step is idempotent after completion. No background activity or real resource creation is implied.

`/metrics` reports actual HTTP request and simulation-advance counters for this Go process. Synthetic historical dashboard charts are separate fixture data and are never exposed as measured API performance.

The static public dashboard has no privileged API access. It can run browser-only simulations, which are ephemeral. Local `?backend=1` mode calls the Go simulator instead. A visible mode label distinguishes these sources. Live mode displays an explicit namespace/mode warning and keeps synthetic charts separate from actual requests. Authentication is not implemented; the API listens on loopback by default. Do not expose the simulator API as a production provisioning service.

## Production evolution

Use `WorkloadRequest` custom resources as desired-state records and Kubernetes status/conditions as observed-state records. Approval must reference an immutable spec hash, authenticated identity, and expiry; changing the spec invalidates approval. The current demo approval is only a workflow transition, not authorization.

A controller should reconcile repeatedly using deterministic child names, ownership references, generation checks, bounded exponential backoff, and finalizers for external cleanup. Reconciliation must tolerate duplicate delivery and process restarts. Do not promise exactly-once side effects across a database and provider API.

Deployment/Service and VirtualMachine adapters are now implemented; real container readiness/deletion is integration-tested. PVC support and real VM runtime verification remain future work. Preserve differences in readiness and lifecycle behind a capability-aware interface. Use PostgreSQL later for durable audit/query history, without making it a competing source of desired resource state.

Add tenant-scoped identity, RBAC, quotas, network policy, secret management, durable approvals, audit retention, and controller leader election before any shared infrastructure deployment. Fake-client tests do not replace integration tests against a real cluster and KubeVirt runtime.

## Failure cases to verify in the next implementation phase

- Duplicate request after a lost HTTP response.
- Conflicting idempotency key and payload.
- Controller crash after provider creation but before status persistence.
- Provider timeout with an unknown outcome.
- Pending VM due to insufficient capacity or network/storage failure.
- Delete/reconcile races and retryable finalizer cleanup.

References: [Kubernetes controllers](https://kubernetes.io/docs/concepts/architecture/controller/), [KubeVirt run strategies](https://kubevirt.io/user-guide/compute/run_strategies/).

## Delivered live adapter boundaries

The current live path is request-driven, not an autonomous controller. Approve persists intent; advance ensures child resources; individual GET refreshes actual state; DELETE persists deletion intent and removes only resources with matching ownership/UID. Use one API writer until distributed create/delete coordination is added. Requests and idempotency tombstones survive process restarts. See `docs/live-cluster.md` for verified behavior and remaining limits.
