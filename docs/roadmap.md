# Implementation roadmap

## Delivered

- English static simulation and separate live Kubernetes dashboard.
- Real Deployment/Service lifecycle with observed readiness and UID-checked deletion.
- Durable immutable WorkloadRequest CRDs, idempotency and retained deletion tombstones.
- Autonomous background coordination, restart recovery, capped retry backoff, lease expiry and durable transition evidence.
- Authenticated tenant namespace routing, administrator approval, quota reservations reconstructed from CRDs, and Kubernetes ResourceQuota installation.
- Shared Kubernetes writer Lease coordinating API admission and workers.
- Actual handler latency histograms, throughput sampling, worker health, tenant quota and lifecycle metrics via JSON, Prometheus text and the dashboard.
- Unit/race tests and opt-in real kind integration, including full five-minute TTL cleanup.

## Next: operational extensions

- Real KubeVirt boot/readiness/deletion validation on compatible infrastructure; current VM adapter has fake-client tests.
- Typed Forge agent tools using the same authenticated API and approval policy.
- Cluster readiness probes, bounded fault injection, network diagnosis and optional Mokka/NVSentinel adapters.
- PVC lifecycle and provider capability-specific cleanup.

## Beyond the interview lab

OIDC and credential rotation; enforced tenant networking; workload admission hardening; external metrics/audit retention; record archival; informer caches and measured fleet-scale tests. These remain explicit boundaries, not implemented production claims.
