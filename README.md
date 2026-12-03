# Forge Control Plane

An independent infrastructure control-plane project for humans, AI agents, and partner services. A Go service provides a typed resource workflow; an English dashboard makes resource capacity, workflow state, and operational metrics visible.

**Current implementation: simulation.** The dashboard uses deterministic synthetic data. The Go API implements validation, idempotency, approval, and stepwise simulated provisioning. Kubernetes, KubeVirt, networking, storage, bare-metal, and GPU integrations are architectural extension points, not live connections. No model credentials, cloud account, or GPU are required.

## Run

```bash
go run ./cmd/forge-control-plane
```

Open `http://127.0.0.1:8080/?backend=1` for the dashboard backed by the local Go simulator. Without `?backend=1`, the dashboard uses browser-only fixtures and in-memory interactions. Browser-only changes reset on reload; Go simulator state resets on process restart.

```bash
go test -race ./...
node --test web/*.test.mjs
```

## Architecture

Human / AI agent / partner → unified REST API → resource management, workflow orchestration, state reconciliation, policy, integration, and extensibility → provider adapters → infrastructure.

See [the design](docs/architecture.md), [API contract](docs/api.md), and [the implementation roadmap](docs/roadmap.md). The dashboard includes the same architecture with implementation status.

## Repository layout

- `cmd/forge-control-plane`: Go HTTP service entry point.
- `internal/domain`: typed requests, states, and workflow steps.
- `internal/provider`: provider interface and explicit simulation adapter.
- `internal/store`: concurrency-safe in-memory workflow store.
- `internal/api`: REST handlers, health checks, and process metrics.
- `internal/demo`: canonical synthetic infrastructure snapshot.
- `web`: dependency-free dashboard and static export assets.
- `deploy`: container/Kubernetes starter configuration and CRD design.

This is an independent project, not an NVIDIA product or a representation of NVIDIA's internal architecture. Performance numbers in the dashboard are illustrative rather than benchmark results.
