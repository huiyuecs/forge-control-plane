# Real Kubernetes and KubeVirt lifecycle

## Verified environment

The container lifecycle was run against a real local kind cluster (`kindest/node:v1.34.0`) on Docker Desktop Linux/arm64. The test created a dedicated namespace, persisted a WorkloadRequest, approved it, created a Deployment and ClusterIP Service, observed one ready replica, deleted the resources, and verified their absence. Reconstructing the repository preserved idempotency. Test resources were cleaned up afterward.

KubeVirt manifest/readiness/deletion tests currently use fake API clients. No real virtual-machine boot has been validated. The local kind cluster does not include KubeVirt. A missing VM API must surface as unavailable, never as a successful simulated VM.

## Create or reuse a dedicated local cluster

Prerequisites: Docker running, `kubectl`, Go 1.24+, and kind. The verified tool version was kind v0.33.0. Install it from the official release or with:

```bash
go install sigs.k8s.io/kind@v0.33.0
scripts/dev-cluster.sh
```

If kind is in a custom location, set `KIND_BIN=/absolute/path/to/kind`. The script creates/reuses only `forge-dev`, writes credentials to ignored `.local/kubeconfig`, installs the CRD, and creates `forge-workloads` with scoped RBAC. It never overwrites the default kubeconfig. Existing clusters under other names are not changed.

## Start the live API

```bash
go run ./cmd/forge-control-plane \
  -mode kubernetes \
  -kubeconfig .local/kubeconfig \
  -namespace forge-workloads \
  -region us-west
```

Open `http://127.0.0.1:8080/?backend=1`. The mode indicator says **Live Kubernetes**. The request form defaults to 1 CPU and 1 GiB for the small cluster. Approve a container request, select **Create / reconcile resources**, then **Refresh actual status**. Delete it using **Delete owned resources**, and refresh until `Deleted`.

Live pages use actual request records and measured telemetry. The separate browser simulation retains synthetic charts and inventory. The public static site never connects to a cluster. For tenant authentication and per-namespace quotas, follow [tenant setup](tenancy.md). Legacy single-namespace mode remains a trusted local operator interface. In-cluster deployment can use `deploy/live-rbac.yaml` and `deploy/live-deployment.yaml` after building/loading its image; the image deployment itself is not yet part of the verified smoke run.

## API sequence

```bash
curl -sS -X POST http://127.0.0.1:8080/api/v1/requests \
  -H 'Content-Type: application/json' -H 'Idempotency-Key: my-first-live-env' \
  -d '{"name":"research-env","kind":"container","region":"us-west","cpu":1,"memoryGiB":1,"ttlMinutes":60}'
```

Use the returned `id` in these endpoints:

- `POST /api/v1/requests/{id}/approve`: persist approval.
- `POST /api/v1/requests/{id}/advance`: create missing owned resources and observe actual readiness.
- `GET /api/v1/requests/{id}`: inspect current provider state; reconcile pending deletion.
- `DELETE /api/v1/requests/{id}`: request deletion; returns 202 while cleanup is pending and 200 when absent.
- `GET /api/v1/config`: mode, namespace, and the one region served by this cluster.
- `GET /api/v1/providers`: runtime adapter capabilities, including KubeVirt API/RBAC availability.

Creation returns 202; replay of the same key/spec returns the existing request, including a Deleted tombstone. A key/spec mismatch or ownership conflict returns 409. Invalid values or a different configured region return 400. Provider unavailability returns 503. Live `List` returns persisted status; use individual `GET` to refresh observed state.

## Persistence and concurrency

Requests live in namespace-scoped WorkloadRequest CRDs. A deterministic ID hashes the idempotency key; a spec hash detects changes before approval or execution. Child resource names are deterministic and carry an owner reference to the request UID. Existing foreign objects are never adopted or deleted. Deletion uses resource-UID preconditions and foreground propagation, and waits for resource absence before reporting Deleted.

A partial create can be retried without duplicating the Deployment. Kubernetes status conflicts are retried with optimistic concurrency. The in-process lock is striped by request ID so unrelated requests are not blocked by a single global lock.

One active API writer and its background controllers are coordinated by a Kubernetes Lease. Standbys do not serve traffic; this lab uses one replica with Recreate strategy. Background reconciliation observes readiness, retries failures and enforces TTL. In tenant mode, approval is administrator-only and bound to the immutable specification. See [controller behavior](controller.md). A user with direct permission to delete a request CRD can also remove its idempotency tombstone.

## Reproducible real-cluster test

```bash
FORGE_TEST_KUBECONFIG="$PWD/.local/kubeconfig" \
  go test -race -v ./internal/cluster -run '^TestLiveKubernetesLifecycle$' -count=1
```

This is opt-in. It creates a uniquely named `forge-e2e-*` namespace, runs the HTTP lifecycle against real Kubernetes APIs, and deletes that namespace afterward. It never deletes the cluster or unrelated resources. Override `FORGE_TEST_CONTAINER_IMAGE` if your environment needs a mirrored image compatible with the same port-80 HTTP probe.

## KubeVirt-compatible environment

Install KubeVirt on a supported cluster after verifying node virtualization/architecture requirements. The adapter creates `kubevirt.io/v1 VirtualMachine` objects with `runStrategy: Always`, a pod network, and an operator-selected container disk. VM readiness requires both VM readiness and a Running/Ready VMI owned by that VM. Deletion targets the owned VM and waits for foreground deletion.

Configure `-vm-image` for your guest architecture and accessible registry. The default CirrOS disk is an example for a compatible environment, not proof that ARM Docker Desktop can boot it. The adapter reports capability/API failures; it does not install KubeVirt, enable emulation, or silently fall back to simulation.

References: [kind quick start](https://kind.sigs.k8s.io/docs/user/quick-start/), [Kubernetes controller concepts](https://kubernetes.io/docs/concepts/architecture/controller/), [KubeVirt installation](https://kubevirt.io/user-guide/cluster_admin/installation/), [KubeVirt run strategies](https://kubevirt.io/user-guide/compute/run_strategies/).

A compatible KubeVirt environment can explicitly enable the VM integration test:

```bash
FORGE_TEST_KUBECONFIG="$PWD/.local/kubeconfig" FORGE_TEST_KUBEVIRT=1 \
  go test -race -v ./internal/cluster -run '^TestLiveKubeVirtLifecycle$' -count=1
```

It uses the same isolated-namespace HTTP lifecycle and checks VM/VMI disappearance. This test was **not run against a real KubeVirt runtime** in the current environment.
