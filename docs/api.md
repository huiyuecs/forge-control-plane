# API contract

All endpoints below run locally in simulation mode. There is one demo workspace and no tenant authentication. State is process-local and ephemeral.

- `GET /healthz`: process liveness.
- `GET /readyz`: simulator readiness, not cluster readiness.
- `GET /api/v1/snapshot`: synthetic infrastructure/metric snapshot.
- `GET /api/v1/providers`: adapter capability and implementation status.
- `GET /api/v1/requests`: newest simulated requests first.
- `POST /api/v1/requests`: validate a request and create a pending operation; requires `Idempotency-Key`.
- `GET /api/v1/requests/{id}`: inspect operation state and steps.
- `POST /api/v1/requests/{id}/approve`: approve the demo operation.
- `POST /api/v1/requests/{id}/advance`: execute the next simulated step.
- `GET /metrics`: Prometheus text format for actual process HTTP/simulation counters.

Creation body:

```json
{"name":"research-sandbox","kind":"container","region":"us-west","cpu":4,"memoryGiB":16,"ttlMinutes":60}
```

`kind` is `container` or `vm`; region is `us-west` or `us-east`. CPU must be 1–64, memory 1–512 GiB, TTL 5–1440 minutes. Names use lowercase letters, digits, and internal hyphens, up to 63 characters. Fields are required; unknown fields and trailing JSON are rejected. Bodies are limited to 16 KiB. Idempotency keys contain 1–128 printable ASCII characters.

First creation returns 202. Equal replay returns 200 with the same ID. Conflicting replay returns 409. Invalid input returns 400 (oversized body: 413), missing resource returns 404, invalid state transition returns 409. Errors use `{"error":"message"}`. The simulator caps stored requests at 1,000 to bound memory; a new request after the limit returns 503.
