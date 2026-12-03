# Forge Control Plane

An independent infrastructure control-plane project for humans, AI agents, and partner services. A Go service provides a typed resource workflow; an English dashboard makes resource capacity, workflow state, and operational metrics visible.

[Open the public dashboard](https://forge-control-plane-huiyuecs.goforreal-1179.chatgpt.site) · [Architecture](docs/architecture.md) · [API contract](docs/api.md)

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

The dashboard contains five views: infrastructure overview, workload inventory, workflow orchestration, operational signals, and layered architecture. Region filters affect the resource inventory and summaries; time filters select the synthetic metric history. Inspect workloads, nodes, and workflow steps, or use **New environment** to simulate a container or VM request through approval and readiness. Historical metrics remain a fixed snapshot and are not changed by simulated provisioning.

The overview includes node readiness, modeled GPU utilization/capacity, workload counts, active workflows, CPU/memory allocation, API throughput, p95 latency, and events. Observability adds reconciliation latency and sample error counts. All charts label units, time scope, and synthetic provenance. Actual Go process counters are available separately at `/metrics`.

Export a browser-only deployment using `python3 scripts/export_demo.py --output dist`. The exporter copies only five static files and disables the Go API mode for the public site. No runtime or model credentials are needed.

Validation includes the Go race detector, concurrent duplicate-request tests, conflicting payloads, approval boundaries, bounded request bodies/store capacity, defensive copies, cross-origin mutation rejection, frontend state transitions, scope aggregation, and fixture consistency. The public browser simulation and the local Go-backed flow were also checked interactively. Docker and Kubernetes manifests are starter configurations; real cluster deployment has not been verified.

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
