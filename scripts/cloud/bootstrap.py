"""Install the pinned Go runtime RBAC/CRD and namespaces into the explicit cloud kubeconfig."""
import json
import os
from pathlib import Path
import subprocess
import sys

ROOT=Path(__file__).resolve().parents[2]
LOCAL=ROOT/'.local/cloud'
AWS=os.environ.get('FORGE_AWS_CLI','aws')

def aws(*args):
 r=subprocess.run([AWS,*args,'--profile','forge-demo','--region','us-east-2','--output','json','--no-cli-pager'],check=True,capture_output=True,text=True)
 return json.loads(r.stdout) if r.stdout.strip() else None

def kube(*args,data=None,capture=False):
 return subprocess.run(['kubectl','--kubeconfig',str(LOCAL/'kubeconfig'),*args],input=data,text=True,check=True,capture_output=capture)

def apply(value):kube('apply','-f','-',data=json.dumps(value))

def main():
 cluster=aws('eks','describe-cluster','--name','forge-interview-demo')['cluster']
 if cluster['status']!='ACTIVE':raise SystemExit('Cluster is not ACTIVE yet')
 subprocess.run([AWS,'eks','update-kubeconfig','--name','forge-interview-demo','--kubeconfig',str(LOCAL/'kubeconfig'),'--profile','forge-demo','--region','us-east-2'],check=True)
 # YAML package is used only to modify the kubeconfig emitted by the official CLI.
 import yaml
 path=LOCAL/'kubeconfig';cfg=yaml.safe_load(path.read_text())
 for user in cfg['users']:user['user']['exec']['command']=str(Path(AWS).resolve())
 path.write_text(yaml.safe_dump(cfg));os.chmod(path,0o600)
 kube('get','nodes')
 kube('apply','-f',str(ROOT/'deploy/cloud/namespaces.json'))
 kube('apply','-f',str(LOCAL/'local-path-storage.yaml'))
 for filename in ('deploy/crds/workloadrequests.yaml','deploy/live-rbac.yaml'):
  content=subprocess.check_output(['git','-C',str(ROOT),'show','c2bf02c:'+filename],text=True)
  kube('apply','-f','-',data=content)
 for tenant in ('alpha','beta'):
  content=subprocess.check_output(['git','-C',str(ROOT),'show','c2bf02c:deploy/live-rbac.yaml'],text=True)
  docs=list(yaml.safe_load_all(content));role=next(d for d in docs if d['kind']=='Role');role['metadata']['namespace']='forge-'+tenant
  # Tenant roles need workload records and resources; the writer Lease stays in its own namespace.
  role['rules']=[r for r in role['rules'] if r['apiGroups']!=['coordination.k8s.io']]
  apply(role)
  apply({'apiVersion':'rbac.authorization.k8s.io/v1','kind':'RoleBinding','metadata':{'name':'forge-control-plane','namespace':'forge-'+tenant},'subjects':[{'kind':'ServiceAccount','name':'forge-control-plane','namespace':'forge-workloads'}],'roleRef':{'apiGroup':'rbac.authorization.k8s.io','kind':'Role','name':'forge-control-plane'}})
 subprocess.run([sys.executable,str(ROOT/'scripts/cloud/render_apps.py')],check=True)
 kube('apply','-f',str(LOCAL/'apps.json'))
 dns=json.loads(kube('get','service','kube-dns','-n','kube-system','-o','json',capture=True).stdout)['spec']['clusterIP']
 nodes=aws('ec2','describe-instances','--filters','Name=tag:eks:cluster-name,Values=forge-interview-demo','Name=instance-state-name,Values=running')
 instances=[i for r in nodes['Reservations'] for i in r['Instances']]
 instances=sorted(instances,key=lambda i:i['InstanceId'])
 if len(instances)!=2 or not instances[0].get('PublicDnsName'):raise SystemExit('Expected two running Free Plan eligible nodes with public DNS')
 prefix=aws('ec2','describe-managed-prefix-lists','--filters','Name=prefix-list-name,Values=com.amazonaws.global.cloudfront.origin-facing')['PrefixLists'][0]['PrefixListId']
 (LOCAL/'network.json').write_text(json.dumps({'nodeDNS':instances[0]['PublicDnsName'],'nodeId':instances[0]['InstanceId'],'clusterSecurityGroup':cluster['resourcesVpcConfig']['clusterSecurityGroupId'],'cloudFrontPrefixList':prefix,'dns':dns},indent=2)+'\n')
 print('Cloud bootstrap applied; inspect workload readiness before publishing endpoints.')

if __name__=='__main__':main()
