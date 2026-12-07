#!/usr/bin/env bash
set -euo pipefail
repo_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$repo_dir"
kind_bin="${KIND_BIN:-kind}"
kubeconfig="$repo_dir/.local/kubeconfig"
context_dir="$repo_dir/.local/image-context"
mkdir -p "$context_dir"
case "$(docker info --format '{{.Architecture}}')" in
  aarch64|arm64) target_arch=arm64 ;;
  x86_64|amd64) target_arch=amd64 ;;
  *) printf 'Unsupported Docker architecture\n' >&2; exit 1 ;;
esac
image="forge-control-plane:$(git rev-parse --short HEAD)-$(date +%s)"
CGO_ENABLED=0 GOOS=linux GOARCH="$target_arch" go build -trimpath -o "$context_dir/forge" ./cmd/forge-control-plane
cp -R web "$context_dir/"
docker build --network=none -f deploy/Dockerfile.local -t "$image" "$context_dir"
"$kind_bin" load docker-image "$image" --name forge-dev
kubectl --kubeconfig "$kubeconfig" apply -f deploy/crds/workloadrequests.yaml
kubectl --kubeconfig "$kubeconfig" apply -f deploy/live-rbac.yaml
python3 scripts/setup-tenants.py
sed "s|image: forge-control-plane:dev|image: $image|" deploy/live-deployment.yaml | kubectl --kubeconfig "$kubeconfig" apply -f -
kubectl --kubeconfig "$kubeconfig" -n forge-workloads rollout status deployment/forge-control-plane --timeout=240s
printf '%s\n' "$image" > .local/deployed-image
printf '\nOpen a separate terminal for the private browser connection:\n'
printf 'kubectl --kubeconfig .local/kubeconfig -n forge-workloads port-forward service/forge-live-control-plane 8088:8080 --address 127.0.0.1\n'
