# Cloud deployment lifecycle

One AWS project hosts the three applications, with a gross USD 100 spending envelope and a maximum 48-hour lifetime. Infrastructure templates are rendered locally by `python3 scripts/cloud/render.py`. Rendered account state and deadlines stay in ignored `.local/cloud/`.

A separate CloudFormation guard stack installs a Lambda watchdog and an EventBridge rule that runs every five minutes. Before its absolute UTC deadline, it reports `armed` and performs no AWS deletion calls. At hour 44 it deletes only the exact registered stacks with the matching DeploymentScope tag, in dependency order: edge access, image build resources, cluster/node/network stack, then itself. The watchdog retries on subsequent invocations when a stack is still deleting or deletion has failed. It does not rely on the Mac or local temporary credentials.

The safety tests reject unowned stacks, do not treat permission errors as absent resources, avoid repeated delete requests while deletion is in progress, and perform no deletion before the deadline. A live invocation must report armed before infrastructure provisioning.

The schedule is a best-effort cleanup mechanism, not a guaranteed instantaneous billing cap. If deletion fails, inspect Lambda errors and CloudFormation events and complete cleanup manually. Verify absence of owned stacks and leftover billable resources after deletion. Export interview evidence before cleanup starts. Do not delete the AWS Project/account or pre-existing resources.

The first cloud target is one EKS 1.35 standard-support cluster with two Free Plan eligible m7i-flex.large On-Demand nodes (4 vCPU / 16 GiB in total), fixed maximum two nodes, no NAT Gateway and no separate app load balancers. This is a temporary demonstration architecture, not a production HA design. Recompute regional prices before creation. No external model invocation or 665-task benchmark is included.

The initial t3.xlarge node could not launch under the Free Plan instance restrictions. No instance or application data existed. The infrastructure was recreated with two eligible nodes; the original absolute cleanup deadline was retained.

Public access uses three CloudFront viewer HTTPS endpoints with a temporary password-to-HttpOnly-cookie gate. Cross-origin mutations are rejected before proxying. Origin traffic uses HTTP on a single NodePort, restricted to the AWS CloudFront origin-facing managed prefix list and a random origin header. This is not end-to-end TLS and is a short-lived lab limitation; production needs encrypted origin transport and managed identity. The gateway keeps databases and Kafka private. Access credentials remain in `.local/cloud/` and must never be committed.

The Agent web server retains its loopback listener, per-session cookie and CSRF checks behind a same-Pod proxy. The public edge validates browser Origin before that proxy normalizes local Host/Origin. No external model key is configured by the deployment, so cloud UI availability is distinct from a successful model invocation.

The edge also validates HTTPS browser mutations before the origin gateway removes Origin for the existing HTTP-only Go handler. Bearer authentication and tenant authorization remain enabled. The random origin header and CloudFront-only security group are required parts of this trust boundary.

The application-level Forge region remains the supported logical `us-east` value; the physical AWS region is `us-east-2`. They are separate configuration concepts. Image references are pinned to the digests of successful cloud builds. Local-path volumes are node-local, disposable lab storage and do not demonstrate EBS CSI or multi-node storage failover.
