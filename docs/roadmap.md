# Implementation roadmap

## Delivered foundation

- English infrastructure dashboard with synthetic metrics, topology, workload filters, workflow inspection, events, and architecture.
- Go HTTP API with typed validation, serialized idempotency, an approval transition, simulated provider steps, and health/process metrics.
- Deterministic fixture snapshot, static export, and boundary tests.

## Next: real container lifecycle

- Generated Kubernetes client and structural CRD validation.
- A durable WorkloadRequest controller creating Deployment, Service, and optional PVC resources.
- Status conditions, observedGeneration, ownership and garbage collection.
- Real-cluster integration tests for retries, restart recovery, readiness, and cleanup.

## Then: virtual machines and typed agent tools

- KubeVirt VirtualMachine lifecycle and provider-specific diagnostics.
- Check virtualization support in the integration environment before claiming VM execution.
- Forge agent tools consume the same API; the model never receives unrestricted cluster credentials.

## Later: operational hardening

- Authentication, tenant-scoped authorization and quotas, durable spec-bound approvals.
- Durable audit events, leader election, work queues, and retry budgets.
- Prometheus/OpenTelemetry integrations and measured scale/failure reports.
- Bare-metal, GPU, and partner adapters only after the core lifecycle is verified.
