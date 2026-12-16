# Shared AWS project: two-day demonstration preparation

Status: **provisioning** after the user confirmed the budget. Public application readiness is not yet verified. The total gross budget is USD 100 across all three applications, for at most 48 hours. Credits do not increase that cap. The existing AWS Settings project is in US East (Ohio), `us-east-2`.

## Prepared scope

`deploy/cloud/preparation.json` records the resource envelope, application inventory, remaining gates and cleanup sequence. `deploy/cloud/namespaces.json` is an unapplied namespace manifest. These files are preparation artifacts, not a tested cluster provisioner or complete three-application installation.

Use one EKS cluster and two Free Plan eligible m7i-flex.large managed On-Demand workers: 4 vCPU / 16 GiB total, 20 GiB gp3 root disk each, fixed maximum two nodes. Recheck Ohio pricing and instance availability before creation. Select a Kubernetes version still in standard support; do not reuse the local cluster version without checking its EKS support status. Avoid Spot interruption during the interview. Do not provision a NAT Gateway or a separate load balancer per application. If a public ingress becomes necessary, price and protect it before creating it.

Namespace allocation:

- `forge-workloads`: Forge Go API and controller, one active writer.
- `forge-alpha`, `forge-beta`: tenant-owned demonstration environments.
- `forge-agent`: Python agent runtime.
- `cloudscaletrade`: Java application, PostgreSQL, Kafka and Redis.

Namespaces are organizational boundaries, not proof of network isolation. Configure scoped RBAC, application-specific secrets and resource limits before rollout. Schedule tenant demos sequentially if their resource requests would exceed node allocatable capacity. Do not claim a multi-node fleet or high availability from this small demonstration cluster.

## Source and application work remaining

Forge Control Plane has uncommitted Compute/Storage/Network changes predating this preparation. Preserve them. Build a reviewed committed revision or finish and test them before choosing a release; do not silently deploy the dirty working directory. The verified container lifecycle is the first cloud acceptance target. KubeVirt VM boot and bare-metal/GPU provisioning are outside this initial deployment.

Forge Agent Runtime currently has no root Dockerfile and its Web server binds to loopback with explicit local Host/Origin checks. It needs containerization and an authenticated access design that preserves those protections. Do not merely bind the local developer server to the public Internet. Do not execute the 665-question benchmark or make model calls during preparation. AWS credits may not cover external model providers.

CloudScaleTrade already has a Dockerfile and a verified consumer drill. Cloud deployment still needs Kubernetes manifests, generated database/JWT credentials, persistent-storage ownership, database migration ordering and bounded Kafka/JVM resources. Single-broker Kafka is a demo reliability limitation, not a durable production design. Preserve the normal ADMIN/CSRF controls and use an isolated paper account for drills.

Existing static public Sites stay independent and available while real backend deployment is pending. Use a private authenticated connection for real API testing until TLS and access control are validated for the selected public access method. No Kubernetes API, database, Kafka broker or raw metrics endpoint should be opened publicly as a shortcut.

## Cost and budget gate

Allow roughly USD 20–40 gross for a small shared 48-hour stack as a planning envelope, then replace that allowance with a live regional estimate. Include EKS control-plane support tier, worker runtime/CPU credits, EBS, public IPv4, ingress if any, image storage, logs, transfer and applicable taxes. Keep replica/node counts fixed and metrics/log retention short. AWS Budgets notifications are delayed, not an instantaneous hard cap.

The currently observed AWS account is on a Free Plan with USD 100 credit. Confirm EKS/API availability and credit eligibility before deployment. Do not activate advanced features, accept a paid-plan upgrade, or change billing settings on the user's behalf without authorization. The user will set the budget.

## Lifetime and cleanup

Measure lifetime from the first billable resource creation, not from the time the website becomes ready. Before application rollout, install a cloud-resident one-shot cleanup workflow with an absolute UTC timestamp, beginning no later than hour 44 to allow deletion before hour 48. A local timer, local AWS login session or stopped Mac must not be required. Verify its role, target, schedule, retry/failure notification and exact owned resource identifiers. This workflow is **not yet installed**.

Export evidence first. Delete only resources recorded as belonging to this deployment: app workloads and owned storage/ingress, managed nodes, cluster, and owned networking/registry resources in dependency order. Check for leftover disks, snapshots, public addresses, load balancers and retained stacks; verify actual deletion. A cleanup failure can keep incurring charges and must be surfaced. Do not delete pre-existing user resources or the AWS Project/account.

## Acceptance after budget confirmation

1. Verify AWS CLI identity, intended project/region and permitted account capabilities.
2. Calculate the final estimate; create bounded infrastructure and verify the cleanup workflow.
3. Deploy and verify Forge container request, approval, creation, readiness query, explicit deletion and TTL reclaim against actual EKS resources.
4. Deploy the agent with protected access; verify its configured behavior without fabricated benchmark results.
5. Deploy CloudScaleTrade and verify authenticated HTTP trading, consumer pause/backlog/resume and financial invariants.
6. Save actual run evidence and clearly distinguish simulation, local historical verification and cloud verification.

Official references: [EKS pricing](https://aws.amazon.com/eks/pricing/), [EC2 T3](https://aws.amazon.com/ec2/instance-types/t3/), [EKS version lifecycle](https://docs.aws.amazon.com/eks/latest/userguide/kubernetes-versions.html), [AWS Budgets](https://docs.aws.amazon.com/cost-management/latest/userguide/budgets-managing-costs.html).
