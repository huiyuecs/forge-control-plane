# Present a real cluster from a Windows VM

Run Docker, kind, and the live control plane on the Mac host. Use the Windows VM only as a browser client. This avoids relying on nested virtualization inside the Windows ARM guest.

## Start the backend on the Mac

```bash
go run ./cmd/forge-control-plane -addr 127.0.0.1:8088 \
  -mode kubernetes -kubeconfig .local/kubeconfig -namespace forge-workloads
```

## Allow one trusted guest over the private VM network

Find the Mac's VMware private/NAT interface IP and the Windows guest IP in your own network configuration. Substitute those addresses below; these are illustrative examples, not automatic defaults:

```bash
go run ./cmd/forge-vm-gateway \
  -addr 192.168.200.1:8089 \
  -allow-guest 192.168.200.130 \
  -upstream http://127.0.0.1:8088
```

The gateway rejects wildcard/public listeners, requires exact private peer IPs, and forwards only to a numeric loopback origin. It derives peer identity from the socket, not forwarding headers. It preserves Host/Origin so the backend's same-origin mutation checks continue to work. Cluster credentials remain on the Mac.

Open `http://<Mac-private-interface-IP>:8089/?backend=1` **inside Windows**. The page should show **Live Kubernetes**. Other computers, other guests, and even the Mac browser may receive 403 because the gateway accepts only the configured guest.

The guest and host must stay on the same private network. DHCP address changes require restarting the gateway with the guest's new address. The Mac, Docker, cluster, API process, and gateway must remain running. Stopping either Go process stops that part of the demo; it is not installed as a background system service.

This is a trusted local-demo bridge, not authenticated Internet hosting. Do not port-forward it from a router or use it for public/shared infrastructure. The gateway permits only the configured guest IP. Tenant mode additionally requires an authorized API credential. No model API is involved. In authenticated tenant mode, use the Connect form with a credential from the Mac-local `.local/demo-credentials.json`. Live pages show measured metrics and actual request records. The separate public static site remains synthetic.

## Demonstration checklist

1. Open the private address in the Windows browser.
2. Verify the Live Kubernetes/namespace banner.
3. Create a small container request, approve it, and select Create / reconcile resources.
4. Refresh actual status until Ready; inspect the Deployment/Service references.
5. Delete owned resources and refresh until Deleted.

The UI generates idempotency keys with `crypto.getRandomValues`, which supports the private HTTP demo context. It does not require the HTTPS-only `crypto.randomUUID` method.
