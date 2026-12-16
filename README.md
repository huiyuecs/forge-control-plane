# Forge Control Plane

**A Go control plane for tenant self-service environments: request, approve, automatically provision, observe, and reclaim Kubernetes resources through one API.**

Go · client-go controller · Tenant authorization · Durable quota reservations · Kubernetes Lease · TTL cleanup · Prometheus histograms · Live dashboard

**[Open the public dashboard](https://forge-control-plane-huiyuecs.goforreal-1179.chatgpt.site)** · [Architecture and tradeoffs](docs/architecture.md) · [API contract](docs/api.md) · [Live cluster setup](docs/live-cluster.md) · [Public implementation evidence](https://forge-control-plane-huiyuecs.goforreal-1179.chatgpt.site/#implementation) · [All interface views](#interface-gallery)

**Temporary real AWS EKS workspace:** [Open the live control plane](https://d3sih33dk1fgmf.cloudfront.net/?backend=1). Verified December 16, 2026; viewer credentials and an application bearer token are required. Automatic cleanup starts December 18 at 04:55 UTC (December 17 at 10:55 PM America/Chicago). The original public simulation stays available after cloud cleanup. [Cloud acceptance evidence](docs/cloud-verification.json) · [Infrastructure and cleanup verification](docs/cloud-infrastructure-verification.json) · [Cloud operations](docs/cloud-lifecycle.md).

![Measured live dashboard with actual traffic, controller health, and tenant quota](docs/screenshots/live-metrics.png)

**[Tenant setup and sign-in](docs/tenancy.md)** · [Controller behavior](docs/controller.md) · [Metric sources and semantics](docs/metrics.md)

The screenshot above is a local real-cluster capture, not the hosted static demo. It shows an interview test environment; that environment was reclaimed by its five-minute lease.

## Hardware lifecycle lab

[Open the interactive simulation](https://forge-control-plane-huiyuecs.goforreal-1179.chatgpt.site/#hardware) · [EKS-hosted simulation](https://d3sih33dk1fgmf.cloudfront.net/#hardware) · [Walkthrough and metric sources](docs/hardware-lab.md)

Discover and validate a modeled server, reserve it exclusively for a tenant, inject a fault, approve remediation, quarantine, drain, repair, revalidate, restore and reclaim it. The dashboard derives capacity, incidents, recoveries, elapsed workflow time and audit from your actions. All physical hosts and GPUs are explicitly simulated. Nothing in this lab calls Redfish, changes an EKS node or invokes a model. Original container provisioning and API metrics remain separately verified on EKS.

## What to look for

- **A real resource lifecycle:** create a request, approve it, provision a Deployment and Service, observe actual readiness, and delete only owned resources.
- **Durable, retryable intent:** requests and idempotency tombstones live in Kubernetes CRDs and survive API restarts. Conflicting payloads and foreign resource ownership are rejected.
- **Tenant self-service:** per-tenant namespaces and credentials, administrator-only approval, durable CPU/memory/environment reservations, and quota release after verified deletion.
- **Automatic coordination:** background workers recover CRD intent after restart, repair missing owned children, retry provider errors, and reclaim expired requests. One writer Lease gates the API and workers.
- **Human and agent interfaces:** an English dashboard and typed REST API share the same workflow; dedicated agent tools and partner integrations remain extension points.
- **Measured operations:** live views show actual handler throughput, latency histograms, controller attempts/failures, persisted lifecycle events, and tenant quota reservations. The static demo has separate synthetic fleet and GPU charts.

## Implementation status

**Verified on a real cluster:** Kubernetes request persistence, idempotency after repository reconstruction, approval, Deployment/ClusterIP Service creation, readiness observation, and resource deletion on a one-node kind v1.34.0 Linux/arm64 cluster. See [verification evidence](docs/verification.json).

**Implemented, runtime verification pending:** the KubeVirt VirtualMachine adapter and VM/VMI readiness/deletion logic have fake-client tests. A real VM boot has not yet been verified on compatible infrastructure.

**Public presentation:** the hosted website is a browser-only simulation. Its metrics and historical inventory are synthetic; it has no cluster credentials or remote provisioning access. The original gallery below shows that public presentation; the live screenshots are explicitly labeled.

**Delivered extension:** autonomous coordination, full lease expiry, authenticated tenant scope, namespace separation, durable quota admission, writer Lease coordination, and measured live metrics. See the [verification report](docs/tenant-verification.json).

**Paused work:** complete the unified Compute / Storage / Network request, observation and reclamation flow. Storage retention and purge code is an uncommitted work in progress, not a verified release.

**Next work:** real KubeVirt runtime validation, OIDC, enforced tenant networking, durable external metrics retention, PVCs, and typed agent tools. The lab coordinates one active writer and does not claim production hostile-tenant isolation or datacenter-scale performance. This is an independent project, not NVIDIA software or an internal NVIDIA architecture.

## Architecture

```mermaid
flowchart TB
    subgraph Clients[Human and integration clients]
      H[Human dashboard / REST client]
      A[AI agent tools: planned]
      P[Partner integrations: planned]
    end
    H --> API
    A -.-> API
    P -.-> API
    subgraph Management[Management Kubernetes cluster]
      subgraph Forge[Forge platform services]
        API[Unified Go REST API]
        Policy[Tenant authorization / quota / approval]
        Controller[Background reconciliation / retries / TTL]
        Telemetry[Measured metrics / lifecycle audit]
        API --> Policy --> Controller
        API -.-> Telemetry
        Controller -.-> Telemetry
      end
      Foundation[Kubernetes API / etcd-backed CRDs / writer Lease / scoped RBAC]
      Controller --> Foundation
    end
    Foundation --> Compute[Compute resource domain]
    Foundation -.-> Storage[Storage resource domain: in progress]
    Foundation --> Network[Network resource domain]
    Compute --> Pods[Deployment lifecycle: verified]
    Compute -.-> BareMetal[Bare-metal allocation / reclamation: simulated]
    Controller -.-> Health[Health / remediation workflow: simulated]
    BareMetal -.-> NICo[NICo / Redfish: planned]
    Health -.-> Sentinel[NVSentinel: planned]
    Telemetry -.-> DCGM[DCGM Exporter: planned]
    Compute -.-> VM[KubeVirt: real runtime pending]
    Storage -.-> PVC[PVC / StorageClass / provisioner / retention]
    Network --> Service[ClusterIP Service: verified]
    Network -.-> Fabric[Enforced tenant networking / external SDN or DPU: planned]
    Pods --> Capacity[Managed workloads and infrastructure capacity]
    VM -.-> Capacity
    PVC -.-> Capacity
    Service --> Capacity
    Fabric -.-> Capacity
```

**Kubernetes is the management foundation, not a peer resource adapter beside storage and networking.** Forge's application control plane owns tenant policy and resource workflows; Kubernetes supplies cluster orchestration and declarative state. Compute, Storage and Network are the resource domains controlled below that foundation. The lab shares one kind cluster between management and tenant namespaces; it does not claim separate production tenant clusters.

**Current status:** the committed Go API/controller release is deployed inside AWS EKS and has passed an authenticated HTTPS request/approval/creation/readiness/deletion test. The two-node cloud cluster also hosts the Agent and trading applications in separate namespaces. Local cluster execution remains stopped. The unified compute/storage/network integration remains unfinished and is not a released capability. The original public Site stays a separate static showcase.

Public-source context: [NICo runs its site control plane on Kubernetes](https://docs.nvidia.com/infra-controller/documentation/getting-started/prerequisites/hardware), [NVKE management cluster and infrastructure providers](https://docs.nvidia.com/nvke/documentation/install-nvke/infrastructure-providers), and [CAPLL calls the LaunchLayer API](https://docs.nvidia.com/nvke/documentation/install-nvke/configure-an-infrastructure-provider-launch-layer). These establish specific public component relationships; this project does not reproduce NVIDIA's internal architecture.


An idempotent request enters `PendingApproval`, then `Provisioning` after approval. A background worker automatically creates missing owned resources and observes readiness; no advance call is required. TTL begins at creation, including approval wait. Tenant members request environments; administrators approve the immutable specification. Readiness comes from provider status, never merely from a successful create call. DELETE persists `Deleting` intent and reports `Deleted` only after resources disappear. UID ownership checks, deletion preconditions, and status-conflict retries protect the boundaries.

[Detailed design](docs/architecture.md) · [Roadmap](docs/roadmap.md) · [Repository implementation](internal/cluster/)

## Live interface evidence

![Authenticated tenant environment reaching Ready automatically](docs/screenshots/tenant-workflow.png)

This capture shows actual Deployment/Service references, distinct requester/approver identities, lease expiry, and controller transitions. The captured environment was cancelled after verification. No model API is needed. [Five-minute interview walkthrough](docs/interview-demo.md).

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
<summary><strong>Architecture — Kubernetes-hosted management plane and compute, storage, network resource domains</strong></summary>

![Interactive card-based Kubernetes management architecture](docs/screenshots/architecture-cards.png)

[Explore the interactive architecture](https://forge-control-plane-huiyuecs.goforreal-1179.chatgpt.site/#architecture) · [Open the engineering diagram](web/assets/architecture.svg)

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
python3 scripts/setup-tenants.py
go run ./cmd/forge-control-plane -mode kubernetes \
  -kubeconfig .local/kubeconfig -tenants .local/tenants.json
```

Open `http://127.0.0.1:8080/?backend=1`, then use the **Connect** form. Credentials are generated in ignored `.local/demo-credentials.json`; `operator` can approve, and tenant members can request/cancel within their scope. No credentials are embedded in screenshots, exported assets, or Git history.

The bootstrap script installs the CRD and namespace-scoped permissions in the dedicated `forge-dev` cluster. Credentials remain under ignored `.local/`. See [the complete guide](docs/live-cluster.md), including kind installation and real-cluster test instructions. [Windows VM presentation](docs/windows-demo.md) uses a private, exact-peer gateway while the cluster remains on the Mac.

## Validate

```bash
go test -race ./...
go vet ./...
node --test web/*.test.mjs
```

Real-cluster integration is explicitly opt-in and creates/cleans its own test namespace. Default test runs do not claim a real cluster or VM boot. No Docker services need to run for ordinary unit tests. CI also creates a disposable kind cluster for the real lifecycle and tenant/TTL tests.

```bash
FORGE_TEST_KUBECONFIG="$PWD/.local/kubeconfig" \
  FORGE_TEST_TTL=1 go test -race -v ./internal/cluster \
  -run '^TestLive(TenantController|KubernetesLifecycle)$' -count=1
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
