# Measured operational dashboard

Connect to `/?backend=1` with a local tenant credential. In Kubernetes mode, Overview, Infrastructure, Workflows, Observability and Tenant access use API data. They do not render the synthetic fleet or GPU charts. The public static export remains an explicitly labeled simulation without any live credentials or backend connectivity.

The browser polls `/api/v1/requests` and `/api/v1/telemetry` every five seconds. Throughput is the difference between observed handler counters divided by actual elapsed time, including dashboard polling. The chart starts after sufficient samples arrive; it does not generate missing history. It retains up to 180 browser samples and resets when changing tenants or detecting a process restart. Disconnections show a refresh error and leave the last observed timestamp visible. Data is not a historical monitoring database.

## Sources and semantics

- HTTP requests, errors (status >= 400), and duration histograms measure traffic that reaches the selected tenant's HTTP handler, since its start. Authentication/scope denials in the outer access layer are not included. A completed telemetry response appears in the next sample. Request paths are normalized to a bounded route set; IDs, credentials and tenant names never become Prometheus label values.
- Controller attempts, failures, total execution time, last discovery timestamp, and immediate queue depth come from the actual worker in this process. Delayed items are excluded from immediate queue depth. Restart resets these counters; the persisted per-request retry count survives restart.
- Lifecycle state counts, first Ready timestamps, and expired requests awaiting cleanup come from retained WorkloadRequest CRDs. Creation-to-first-Ready includes approval wait. Only requests that actually reached Ready contribute to its histogram. Deleting and PendingApproval requests continue to reserve quota.
- Reserved CPU and GiB are requested capacity, not usage. Ready capacity is also a reservation. No metrics-server, cAdvisor, GPU utilization, hardware temperature, CUDA performance or token throughput is inferred.
- p95 displays the upper bound of the first histogram bucket containing the 95th percentile, not an exact latency. Empty distributions show no completed samples. The lifecycle histogram covers retained records, not a sliding time window; archiving records changes its population.

`GET /metrics` exposes Prometheus text; `GET /api/v1/telemetry` exposes the same measured sources as JSON. Both require authentication in tenant mode. Supply one tenant-scoped bearer credential per scrape target (or an administrator credential and an explicit `X-Forge-Tenant` header through an appropriate scraper/proxy). Do not put credentials in scrape URLs. Configure external Prometheus/Grafana for durable historical analysis; the built-in dashboard intentionally provides a lightweight local operational view.

Important series: `forge_http_requests_total`, `forge_http_duration_seconds`, `forge_environments`, `forge_environment_reserved_cpu`, `forge_environment_reserved_memory_gib`, `forge_environment_quota_cpu`, `forge_environment_time_to_ready_seconds`, `forge_environment_overdue_cleanup`, `forge_reconcile_attempts_total`, `forge_reconcile_errors_total`, and `forge_controller_last_scan_timestamp_seconds`.
