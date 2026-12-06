# Five-minute interview walkthrough

Use the local live service, not the public static simulation. No model or GPU API is required. Keep each environment at 1 CPU and 1 GiB on a memory-constrained laptop.

1. Open `http://127.0.0.1:8088/?backend=1` on the Mac, or the configured private gateway on Windows. Connect as `alpha-user` using the local credential file described in [tenant setup](tenancy.md). Show the tenant scope and quota.
2. Submit a five-minute `container` environment. PendingApproval already reserves its requested capacity. The tenant cannot approve itself or switch to beta. The API rejects those operations even if someone constructs a request outside the UI.
3. Connect as `operator`, select alpha, inspect the request and approve it. No advance button is needed: the controller creates Deployment/Service resources and the screen updates to actual Ready status.
4. Show Observability: actual HTTP throughput, histogram bounds for p95 latency, controller attempts and reserved tenant capacity. Explain that reservation is not utilization, and that a single local run is not a fleet-scale benchmark.
5. Inspect the durable audit and expiry timestamp. The lease starts when the request is created, so approval wait counts toward the five minutes. Leave the environment until automatic deletion, or cancel it explicitly. The request becomes Deleted only after provider resources disappear; quota is released while replay history remains.

For a restart demonstration, stop the server gracefully and run the same command again. The writer Lease may take up to 45 seconds to expire. Reconnect and show the same CRD records and reservations. Never restart the Kubernetes node or Windows VM just to demonstrate API process recovery.

Credentials remain in page memory, are cleared from the password field after Connect, and are not saved across reloads. Only share screenshots with the field empty. The public demo link continues to show synthetic data and cannot provision resources.
