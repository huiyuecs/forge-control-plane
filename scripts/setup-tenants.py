#!/usr/bin/env python3
"""Prepare two local interview tenants without printing credentials."""
import hashlib
import json
import os
from pathlib import Path
import secrets
import subprocess

ROOT = Path(__file__).resolve().parents[1]
LOCAL = ROOT / '.local'
LOCAL.mkdir(exist_ok=True)
os.chmod(LOCAL, 0o700)
credentials = LOCAL / 'demo-credentials.json'
if credentials.exists():
    tokens = json.loads(credentials.read_text())
else:
    tokens = {name: secrets.token_urlsafe(32) for name in ('operator', 'alpha-user', 'beta-user')}
    fd = os.open(credentials, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    with os.fdopen(fd, 'w') as stream:
        json.dump(tokens, stream, indent=2)
os.chmod(credentials, 0o600)
tenants = [{'id': name, 'namespace': 'forge-' + name, 'quota': {'cpu': 4, 'memoryGiB': 4, 'environments': 2}} for name in ('alpha', 'beta')]
config = {'tenants': tenants, 'principals': [
    {'name': name, 'role': 'admin' if name == 'operator' else 'tenant',
     'tokenSHA256': hashlib.sha256(tokens[name].encode()).hexdigest(),
     **({} if name == 'operator' else {'tenantId': name.split('-')[0]})}
    for name in ('operator', 'alpha-user', 'beta-user')]}
config_path = LOCAL / 'tenants.json'
config_path.write_text(json.dumps(config, indent=2) + '\n')
os.chmod(config_path, 0o600)

def apply(obj):
    subprocess.run(['kubectl', '--kubeconfig', str(LOCAL / 'kubeconfig'), 'apply', '-f', '-'], input=json.dumps(obj), text=True, check=True)

# Runtime permissions remain namespace-scoped. Cluster administrator privileges
# are needed only for this explicit installation step, not the running service.
role_rules = [
    {'apiGroups': ['forge.huiyuecs.dev'], 'resources': ['workloadrequests'], 'verbs': ['get', 'list', 'create']},
    {'apiGroups': ['forge.huiyuecs.dev'], 'resources': ['workloadrequests/status'], 'verbs': ['get', 'update']},
    {'apiGroups': ['apps'], 'resources': ['deployments'], 'verbs': ['get', 'list', 'create', 'delete']},
    {'apiGroups': [''], 'resources': ['services'], 'verbs': ['get', 'list', 'create', 'delete']},
    {'apiGroups': ['kubevirt.io'], 'resources': ['virtualmachines'], 'verbs': ['get', 'list', 'create', 'delete']},
    {'apiGroups': ['kubevirt.io'], 'resources': ['virtualmachineinstances'], 'verbs': ['get', 'list']},
]
for tenant in tenants:
    ns = tenant['namespace']
    apply({'apiVersion': 'v1', 'kind': 'Namespace', 'metadata': {'name': ns, 'labels': {'app.kubernetes.io/managed-by': 'forge-control-plane', 'pod-security.kubernetes.io/enforce': 'baseline'}}})
    apply({'apiVersion': 'v1', 'kind': 'ResourceQuota', 'metadata': {'name': 'tenant-workloads', 'namespace': ns}, 'spec': {'hard': {'requests.cpu': '4', 'requests.memory': '4Gi', 'limits.cpu': '4', 'limits.memory': '4Gi', 'pods': '8', 'services': '4', 'count/deployments.apps': '4'}}})
    apply({'apiVersion': 'rbac.authorization.k8s.io/v1', 'kind': 'Role', 'metadata': {'name': 'forge-control-plane', 'namespace': ns}, 'rules': role_rules})
    apply({'apiVersion': 'rbac.authorization.k8s.io/v1', 'kind': 'RoleBinding', 'metadata': {'name': 'forge-control-plane', 'namespace': ns}, 'subjects': [{'kind': 'ServiceAccount', 'name': 'forge-control-plane', 'namespace': 'forge-workloads'}], 'roleRef': {'apiGroup': 'rbac.authorization.k8s.io', 'kind': 'Role', 'name': 'forge-control-plane'}})
apply({'apiVersion': 'v1', 'kind': 'Secret', 'metadata': {'name': 'forge-tenants', 'namespace': 'forge-workloads'}, 'type': 'Opaque', 'stringData': {'tenants.json': json.dumps(config)}})
print('Tenant namespaces and scoped RBAC are ready.')
print('Private credentials: .local/demo-credentials.json (not printed, not versioned).')
print('Run: go run ./cmd/forge-control-plane -addr 127.0.0.1:8088 -mode kubernetes -kubeconfig .local/kubeconfig -tenants .local/tenants.json')
