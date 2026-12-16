# Cloud deployment lifecycle

One AWS project hosts the three applications, with a gross USD 100 spending envelope and a maximum 48-hour lifetime. Infrastructure templates are rendered locally by `python3 scripts/cloud/render.py`. Rendered account state and deadlines stay in ignored `.local/cloud/`.

A separate CloudFormation guard stack installs a Lambda watchdog and an EventBridge rule that runs every five minutes. Before its absolute UTC deadline, it reports `armed` and performs no AWS deletion calls. At hour 44 it deletes only the exact registered stacks with the matching DeploymentScope tag, in dependency order: edge access, image build resources, cluster/node/network stack, then itself. The watchdog retries on subsequent invocations when a stack is still deleting or deletion has failed. It does not rely on the Mac or local temporary credentials.

The safety tests reject unowned stacks, do not treat permission errors as absent resources, avoid repeated delete requests while deletion is in progress, and perform no deletion before the deadline. A live invocation must report armed before infrastructure provisioning.

The schedule is a best-effort cleanup mechanism, not a guaranteed instantaneous billing cap. If deletion fails, inspect Lambda errors and CloudFormation events and complete cleanup manually. Verify absence of owned stacks and leftover billable resources after deletion. Export interview evidence before cleanup starts. Do not delete the AWS Project/account or pre-existing resources.

The first cloud target is one EKS 1.35 standard-support cluster with one 4-vCPU/16-GiB On-Demand node, fixed maximum one node, no NAT Gateway and no separate app load balancers. This is a temporary demonstration architecture, not a production HA design. Recompute regional prices before creation. No external model invocation or 665-task benchmark is included.
