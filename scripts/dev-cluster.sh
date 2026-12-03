#!/usr/bin/env bash
set -euo pipefail
repo_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
kind_bin="${KIND_BIN:-kind}"
kubeconfig="$repo_dir/.local/kubeconfig"
mkdir -p "$repo_dir/.local"
if "$kind_bin" get clusters | grep -Fxq 'forge-dev'; then
  "$kind_bin" export kubeconfig --name forge-dev --kubeconfig "$kubeconfig"
else
  "$kind_bin" create cluster --config "$repo_dir/deploy/local/kind.yaml" --image kindest/node:v1.34.0 --kubeconfig "$kubeconfig" --wait 120s
fi
chmod 600 "$kubeconfig"
kubectl --kubeconfig "$kubeconfig" apply -f "$repo_dir/deploy/crds/workloadrequests.yaml"
kubectl --kubeconfig "$kubeconfig" create namespace forge-workloads --dry-run=client -o yaml | kubectl --kubeconfig "$kubeconfig" apply -f -
kubectl --kubeconfig "$kubeconfig" apply -f "$repo_dir/deploy/live-rbac.yaml"
kubectl --kubeconfig "$kubeconfig" get nodes
printf '\nRun from the repository root:\n  go run ./cmd/forge-control-plane -mode kubernetes -kubeconfig .local/kubeconfig -namespace forge-workloads\n'
