# Forge Control Plane

**A Go infrastructure control plane that lets humans and API clients request, observe, and delete compute environments through a shared workflow.**

Go · Kubernetes client-go · WorkloadRequest CRDs · KubeVirt adapter · REST · Prometheus-format process metrics · JavaScript dashboard

**[Open the public dashboard](https://forge-control-plane-huiyuecs.goforreal-1179.chatgpt.site)** · [Architecture and tradeoffs](docs/architecture.md) · [API contract](docs/api.md) · [Live cluster setup](docs/live-cluster.md) · [All interface views](#interface-gallery)

![Forge infrastructure overview — public simulation](docs/screenshots/overview.jpg)

## What to look for

- **A real resource lifecycle:** create a request, approve it, provision a Deployment and Service, observe actual readiness, and delete only owned resources.
- **Durable, retryable intent:** requests and idempotency tombstones live in Kubernetes CRDs and survive API restarts. Conflicting payloads and foreign resource ownership are rejected.
- **Human and agent interfaces:** an English dashboard and typed REST API share the same workflow; dedicated agent tools and partner integrations remain extension points.
- **Operational visibility:** GPU/CPU/memory capacity, node health, throughput, latency, workflow history, and events are explorable in the synthetic dashboard. Actual Go process counters are separate at `/metrics`.

## Implementation status

**Verified on a real cluster:** Kubernetes request persistence, idempotency after repository reconstruction, approval, Deployment/ClusterIP Service creation, readiness observation, and resource deletion on a one-node kind v1.34.0 Linux/arm64 cluster. See [verification evidence](docs/verification.json).

**Implemented, runtime verification pending:** the KubeVirt VirtualMachine adapter and VM/VMI readiness/deletion logic have fake-client tests. A real VM boot has not yet been verified on compatible infrastructure.

**Public presentation:** the hosted website is a browser-only simulation. Its metrics and historical inventory are synthetic; it has no cluster credentials or remote provisioning access. The screenshots below show that public presentation, except the explicitly labeled live Kubernetes capture.

**Next work:** autonomous reconciliation, TTL cleanup, authenticated tenant authorization, multi-writer coordination, and real KubeVirt runtime validation. Current live mode uses on-demand operations and a single API writer. This is an independent project, not NVIDIA software or an internal NVIDIA architecture.

## Architecture

```mermaid
flowchart TB
    subgraph Clients
      H[Human / dashboard]
      A[AI agent / future typed tools]
      P[Partner / future integration]
    end
    H --> API[Unified Go REST API]
    A -.-> API
    P -.-> API
    subgraph CP[Forge Control Plane]
      API --> R[Resource management]
      API --> W[Workflow orchestration]
      API --> S[On-demand state observation]
      API --> Q[Validation and idempotency]
      API --> I[Provider integration]
      API --> E[Extensibility]
    end
    R --> CRD[(Durable WorkloadRequest CRDs)]
    W --> CRD
    S --> CRD
    Q --> CRD
    I --> K[Kubernetes adapter: verified]
    I --> V[KubeVirt adapter: runtime pending]
    E -.-> F[Bare metal / GPU / storage extensions]
    K --> D[Deployment + Service]
    V --> VM[VirtualMachine + VMI observation]
    D --> Cluster[Configured test cluster]
    VM --> Cluster
```

An idempotent request enters `PendingApproval`, then `Provisioning` after approval. Explicit advancement creates missing owned resources; individual GET refreshes provider state. Readiness comes from provider status, never merely from a successful create call. DELETE persists `Deleting` intent and reports `Deleted` only after resources disappear. UID ownership checks, deletion preconditions, and status-conflict retries protect the boundaries.

[Detailed design](docs/architecture.md) · [Roadmap](docs/roadmap.md) · [Repository implementation](internal/cluster/)

## Interface gallery

Screenshots are captured from the running public site and retain its simulation labels. Open each image for the full view.

<details>
<summary><strong>Infrastructure — workload inventory, resource filters, and provider capability roadmap</strong></summary>

![Infrastructure inventory — synthetic data](docs/screenshots/infrastructure.jpg)

</details>

<details>
<summary><strong>Workflows — request history and lifecycle inspection</strong></summary>

![Workflow orchestration — synthetic history](docs/screenshots/workflows.jpg)

</details>

<details>
<summary><strong>Observability — request throughput, API p95, GPU utilization, and reconciliation latency</strong></summary>

![Operational signals — synthetic historical metrics](docs/screenshots/observability.jpg)

</details>

<details>
<summary><strong>Architecture — clients, unified API, six platform responsibilities, and infrastructure adapters</strong></summary>

![Layered architecture — public presentation](docs/screenshots/architecture.jpg)

</details>

<details>
<summary><strong>Live Kubernetes evidence — an actual Deployment and Service reached Ready</strong></summary>

This local capture is from the real-cluster browser check. The test resource was subsequently deleted and its absence verified. It is not the state of the public website.

![Actual Kubernetes request at Ready before verified deletion](docs/screenshots/live-kubernetes-ready.jpg)

</details>

## Run locally

**Browser/Go simulation:** Go 1.24+.

```bash
go run ./cmd/forge-control-plane
```

Open `http://127.0.0.1:8080/?backend=1` for the Go-backed simulator. Without `?backend=1`, the dashboard uses browser fixtures. Browser simulation resets on reload; Go simulation resets on process restart.

**Real Kubernetes:** Docker, kind, and kubectl.

```bash
scripts/dev-cluster.sh
go run ./cmd/forge-control-plane -mode kubernetes \
  -kubeconfig .local/kubeconfig -namespace forge-workloads
```

The bootstrap script installs the CRD and namespace-scoped permissions in the dedicated `forge-dev` cluster. Credentials remain under ignored `.local/`. See [the complete guide](docs/live-cluster.md), including kind installation and real-cluster test instructions. [Windows VM presentation](docs/windows-demo.md) uses a private, exact-peer gateway while the cluster remains on the Mac.

## Validate

```bash
go test -race ./...
go vet ./...
node --test web/*.test.mjs
```

Real-cluster integration is explicitly opt-in and creates/cleans its own test namespace. Default test runs do not claim a real cluster or VM boot. No Docker services need to run for ordinary unit tests.

```bash
FORGE_TEST_KUBECONFIG="$PWD/.local/kubeconfig" \
  go test -race -v ./internal/cluster -run '^TestLiveKubernetesLifecycle$' -count=1
```

Export the public browser-only version with `python3 scripts/export_demo.py --output dist` using a new empty output directory. It copies only static assets and disables backend connectivity.

## Project map

- `cmd/`: API server and private VM presentation gateway.
- `internal/cluster/`: real provider adapters and persistent request repository.
- `internal/api/`, `internal/domain/`, `internal/store/`: API, types, and simulation repository.
- `web/`: dashboard, client-side simulation, and synthetic snapshot.
- `deploy/`: CRD, scoped RBAC, kind configuration, and deployment examples.
- `docs/`: design, verification evidence, API/setup guides, and screenshots.

Source code, manifests, synthetic fixtures, tests, and documentation are versioned. Kubeconfigs, secrets, local cluster state, and build outputs are intentionally excluded. Images and container volumes are not GitHub backups.

Related projects: [Forge Agent Runtime](https://github.com/huiyuecs/Forge-Self-Evolving-Agent-Runtime) · [CloudScaleTrade](https://github.com/huiyuecs/cloudscaletrade-java)
