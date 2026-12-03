# Implementation roadmap

## Delivered foundation

- English infrastructure dashboard with synthetic metrics, topology, workload filters, workflow inspection, events, and architecture.
- Go HTTP API with typed validation, serialized idempotency, an approval transition, simulated provider steps, and health/process metrics.
- Deterministic fixture snapshot, static export, and boundary tests.

## Delivered: real container lifecycle

- Official client-go typed/dynamic clients and structural CRD validation.
- Durable WorkloadRequest records and on-demand Deployment/Service lifecycle.
- Observed generation, resource UID ownership, safe deletion, status conflicts, and idempotency tombstones.
- Real kind integration covering request replay after repository restart, readiness, deletion, and isolated cleanup.
- Next: autonomous reconciliation, PVCs, TTL cleanup, and multi-writer leases.

## Then: virtual machines and typed agent tools

- KubeVirt VirtualMachine lifecycle adapter is implemented and fake-client tested. Real boot/deletion validation remains pending on compatible infrastructure.
- Check virtualization support in the integration environment before claiming VM execution.
- Forge agent tools consume the same API; the model never receives unrestricted cluster credentials.

## Later: operational hardening

- Authentication, tenant-scoped authorization and quotas, durable spec-bound approvals.
- Durable audit events, leader election, work queues, and retry budgets.
- Prometheus/OpenTelemetry integrations and measured scale/failure reports.
- Bare-metal, GPU, and partner adapters only after the core lifecycle is verified.
