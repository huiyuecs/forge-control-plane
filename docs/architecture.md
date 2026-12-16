# Architecture and boundaries

Forge provides one infrastructure API for a human dashboard and future typed agent clients. The live path uses Kubernetes as its desired-state store and provider; the default simulator and public static website remain separate, explicitly synthetic modes.

## Deployment topology

![Kubernetes-hosted Forge architecture](../web/assets/architecture.svg)

Human clients, future agent tools and partners use the Forge API. The Go API, tenant policy and background controllers are management services deployed on Kubernetes, with the Kubernetes API, etcd-backed CRDs, writer Lease and scoped RBAC as their foundation. Compute, storage and networking are resource domains reached through Kubernetes extensions and provider interfaces, not peers of the management runtime itself.

The committed Go API/controller is verified in a two-worker EKS cluster for a bounded interview deployment. Local cluster execution remains stopped; the public Site is static. Management and tenant namespaces share one EKS cluster in the cloud. Independent workload clusters and external infrastructure are future deployment topologies. Storage integration in the working tree is unfinished and is not part of the verified request lifecycle described below.

NVIDIA public documentation shows a [Kubernetes-hosted NICo site controller](https://docs.nvidia.com/infra-controller/documentation/getting-started/prerequisites/hardware) and [NVKE management services plus CAPLL/CAPNICo on a management cluster](https://docs.nvidia.com/nvke/documentation/install-nvke/infrastructure-providers). [CAPLL invokes the LaunchLayer API](https://docs.nvidia.com/nvke/documentation/install-nvke/configure-an-infrastructure-provider-launch-layer); this does not establish that all LaunchLayer services have the same deployment topology.

## Request and control paths

1. The access layer verifies a high-entropy bearer credential against an operator-configured digest and binds it to a tenant or administrator identity. Only administrators can select another configured tenant or approve provisioning.
2. Each tenant routes to a distinct namespace-scoped repository. Request creation validates the specification and idempotency key, then serializes admission against all non-Deleted reservations. Requests and tombstones are durable CRDs, not process-memory accounting.
3. Approval records authenticated identity, time and specification hash. CRD transition validation forbids specification changes. A background worker discovers intent, ensures deterministic owned resources and observes provider readiness.
4. The controller retries transient errors with exponential backoff capped at one minute. A restart reconstructs work from CRDs and existing children. It never adopts foreign resources by name.
5. TTL starts at creation. Expiry/cancellation persists Deleting intent before UID-preconditioned foreground deletion. Quota is released only after confirmed absence. The Deleted CRD remains a replay tombstone; the application does not physically delete these records.
6. Measured HTTP/controller counters and durable lifecycle timestamps feed JSON telemetry, Prometheus text and live dashboard views. Synthetic inventory and GPU charts are confined to the separate simulation presentation.

One writer Lease gates both API serving and all namespace workers. This prevents cooperating Forge replicas from concurrently admitting requests against process-local critical sections. It does not fence arbitrary Kubernetes writers or provide a distributed database transaction. The lab deployment uses one replica and Recreate strategy, and may wait up to 45 seconds for an old lease to expire after restart. No exactly-once provider side-effect claim is made.

## Provider contracts

Kubernetes uses Deployment and ClusterIP Service resources with HTTP readiness probes and explicit CPU/memory requests and limits. Readiness requires observed Deployment generation, available/ready replicas and allocated Service IP. KubeVirt uses VirtualMachine/VMI readiness and ownership checks. Its real runtime remains unverified on compatible hardware. Provider capability availability does not prove VM boot.

API users cannot choose arbitrary images, namespaces, shell commands or kubeconfigs. Runtime RBAC is namespace-scoped; installing CRDs, namespaces, quotas and Roles is an operator setup action. The local example uses the explicitly supplied kubeconfig, while in-cluster deployment uses the dedicated ServiceAccount.

## Boundaries and tradeoffs

- Tenant identities use local static bearer credentials, not OIDC. TLS and managed identity are required before Internet hosting.
- Namespace separation and application authorization are verified; enforced network isolation and hostile multi-tenancy are not. Default kind networking is not a NetworkPolicy enforcement layer.
- CPU/memory dashboard values are reservations, not actual consumption. GPU utilization, tokens per watt and hardware performance are not measured.
- Transition audit is bounded to 50 state changes per request. Records, including tombstones, are bounded to 1,000 per namespace. Long-term retention and archival are future work.
- The built-in metrics dashboard samples the live process. External Prometheus/Grafana retention is optional future integration, not a bundled service.
- Controllers perform periodic discovery, not an informer-based large-fleet cache. Scale claims require workload-specific benchmarks.

References: [Kubernetes controllers](https://kubernetes.io/docs/concepts/architecture/controller/), [ResourceQuota](https://kubernetes.io/docs/concepts/policy/resource-quotas/), [local tenant setup](tenancy.md), [controller](controller.md), [metrics](metrics.md).

## Hardware demo extension

The Hardware lab is a browser simulator alongside the verified API path. Compute includes modeled bare-metal inventory and GPU capacity. Health/remediation and observability span resource domains, with explicit approval and audit stages in the simulator. NICo / Redfish, DCGM Exporter and NVSentinel are planned integration boundaries. The diagram labels verified, simulated and planned components separately. See [the workflow and metric contract](hardware-lab.md).
