# Hardware lifecycle lab

This browser-only simulator is available in the public static Demo and the EKS-hosted web UI under **Hardware lab**. It is independent of the Go API and tenant credentials. Its demo approval step does not implement server-side authorization. NVIDIA components are integration roadmap entries, not installed providers.

## Interview walkthrough

1. Select `metal-01` and validate its discovered inventory.
2. Choose demo tenant alpha or beta, then allocate the host. Allocation is exclusive.
3. Inject a thermal, NIC or GPU health fault. The reservation remains held; allocation and reclamation are blocked.
4. Approve remediation, quarantine the host, simulate workload drain, repair hardware, validate health and restore the host. Each action adds an audit event.
5. Verify the incident count returns to zero and the original tenant reservation remains.
6. Reclaim the host and check that modeled GPU reservations and reserved host count return to zero.
7. Export JSON evidence or reset the local lab.

## Metrics and evidence

Available/reserved hosts, active incidents, quarantine count and modeled GPU reservations are derived from simulator state. Allocation, recovery and reclamation counters count successful user actions. Mean recovery time uses browser elapsed time from fault injection through restoration; it is not a hardware benchmark or production MTTR. The chart records action-driven samples only. No timer generates data.

Local storage is per browser/origin, so the public and AWS copies do not share state or users. Audit is capped at 200 events, history at 120 samples, and recovery duration history at 100 values. Exports identify their source as simulated. No real equipment credentials are required or stored.

**Verified on EKS:** original Go request/approval/container readiness/reclamation and API/controller metrics.

**Simulated workflow:** physical inventory, GPU capacity, fault injection, approval, quarantine, drain, repair, health validation and sanitization.

**Planned integration:** NICo / Redfish, GPU Operator / DCGM Exporter, NVSentinel, CSI and external network fabric. The temporary CPU-only EKS cluster does not supply GPU telemetry or physical-server provisioning.

## Validation

`node --test web/*.test.mjs` checks reservation integrity through recovery, rejection of invalid operations/tenants, capacity release and bounded evidence. Browser acceptance follows the walkthrough above. Live container request acceptance is tested separately with the existing cloud verifier.

The AWS USD 100 budget, fixed two workers and original cleanup deadline remain unchanged. Updating this UI does not extend infrastructure lifetime.
