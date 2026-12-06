# API contract

The API defaults to a single-workspace simulator. With `-mode kubernetes`, request records are durable namespace-scoped CRDs and resource operations use the configured cluster. Add `-tenants .local/tenants.json` for authenticated, namespace-scoped tenant repositories. Keep the lab private. See [live-cluster setup](live-cluster.md).

- `GET /healthz`: process liveness.
- `GET /readyz`: simulator readiness, or WorkloadRequest API access in Kubernetes mode.
- `GET /api/v1/snapshot`: synthetic infrastructure/metric snapshot.
- `GET /api/v1/session`: authenticated identity, role, selected tenant and authorized choices (tenant mode).
- `GET /api/v1/telemetry`: measured traffic, controller status and persisted lifecycle metrics.
- `GET /api/v1/config`: execution mode, live namespace, and cluster region.
- `GET /api/v1/providers`: runtime adapter capabilities (including KubeVirt API availability).
- `GET /api/v1/requests`: newest simulated requests first.
- `POST /api/v1/requests`: validate a request and create a pending operation; requires `Idempotency-Key` and tenant quota capacity.
- `GET /api/v1/requests/{id}`: inspect state; live mode refreshes readiness/deletion status.
- `DELETE /api/v1/requests/{id}`: cancel/delete a request; live mode deletes owned provider resources and waits for absence.
- `POST /api/v1/requests/{id}/approve`: approve an immutable request; administrator role required in tenant mode.
- `POST /api/v1/requests/{id}/advance`: execute the next simulated step, or ensure/observe live resources after approval.
- `GET /metrics`: Prometheus text format for actual process HTTP/simulation counters.

Creation body:

```json
{"name":"research-sandbox","kind":"container","region":"us-west","cpu":4,"memoryGiB":16,"ttlMinutes":60}
```

`kind` is `container` or `vm`; region is `us-west` or `us-east`. CPU must be 1–64, memory 1–512 GiB, TTL 5–1440 minutes. Names use lowercase letters, digits, and internal hyphens, up to 63 characters. Fields are required; unknown fields and trailing JSON are rejected. Bodies are limited to 16 KiB. Idempotency keys contain 1–128 printable ASCII characters.

First creation returns 202. Equal replay returns 200 with the same ID. Conflicting replay returns 409. Invalid input returns 400 (oversized body: 413), missing resource returns 404, invalid state transition returns 409. Errors use `{"error":"message"}`. The simulator caps stored requests at 1,000 to bound memory; a new request after the limit returns 503.

Live mode serves one configured region. Provider/API unavailability returns 503. Deletion returns 202 while pending and 200 after resources disappear; Deleted records remain idempotency tombstones. The public dashboard remains browser-only. Live TTL is enforced by the background controller from creation time, including approval wait. Simulation TTL remains descriptive. In tenant mode send a bearer credential; only administrators may select another tenant or approve/advance. Over-quota admission returns 409, absent/invalid credentials return 401, and unauthorized tenant selection/approval returns 403. Namespace and tenant fields in creation bodies are rejected. Request responses also include creation/expiry times, first approval/readiness/deletion times, requester/approver identities, retries, and transition events. See [tenancy](tenancy.md), [controller](controller.md), and [metric semantics](metrics.md).
