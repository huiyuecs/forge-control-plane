"""Rebuild only the committed Control Plane release; retain the original absolute TTL."""
import datetime,json,os,pathlib,subprocess,time
L=pathlib.Path(__file__).resolve().parents[2]/'.local/cloud';AWS=os.environ.get('FORGE_AWS_CLI','aws')
def call(*args):
 r=subprocess.run([AWS,*args,'--profile','forge-demo','--region','us-east-2','--output','json','--no-cli-pager'],capture_output=True,text=True,check=True,timeout=60)
 return json.loads(r.stdout) if r.stdout.strip() else None
os.chdir(L.parent.parent)
life=json.load(open(L/'lifecycle.json'))
def check_deadline():
 if datetime.datetime.now(datetime.timezone.utc)>=datetime.datetime.fromisoformat(life['deleteAfter']):raise RuntimeError('Original cleanup deadline reached; refusing to rebuild or redeploy')
check_deadline();call('lambda','invoke','--function-name','forge-demo-cleanup',str(L/'guard-hardware.json'));assert json.load(open(L/'guard-hardware.json'))['status']=='armed'
sha=subprocess.check_output(['git','rev-parse','HEAD'],text=True).strip();tag='hardware-'+sha[:7]
spec={'version':0.2,'phases':{'pre_build':{'commands':['aws ecr get-login-password --region "$AWS_DEFAULT_REGION" | docker login --username AWS --password-stdin "$REGISTRY"']},'build':{'commands':['git init control','git -C control remote add origin https://github.com/huiyuecs/forge-control-plane.git','git -C control fetch --depth 1 origin '+sha,'git -C control checkout FETCH_HEAD','docker build -t "$REGISTRY/forge-demo/control:'+tag+'" control','docker push "$REGISTRY/forge-demo/control:'+tag+'"']}}}
(L/'hardware-buildspec.json').write_text(json.dumps(spec,indent=2))
build=call('codebuild','start-build','--project-name','forge-demo-images','--buildspec-override',json.dumps(spec))['build'];(L/'hardware-build.json').write_text(json.dumps({'id':build['id'],'sourceCommit':sha,'tag':tag}));print('Remote control-only build started',flush=True)
end=time.monotonic()+1500;last=None
while True:
 b=call('codebuild','batch-get-builds','--ids',build['id'])['builds'][0]
 status=b['buildStatus']
 if b['currentPhase']!=last:print('Build phase:',b['currentPhase'],flush=True);last=b['currentPhase']
 if status=='SUCCEEDED':break
 if status not in ('IN_PROGRESS',):raise RuntimeError('Image build '+status)
 if time.monotonic()>end:raise RuntimeError('Build exceeded bounded timeout')
 time.sleep(20)
check_deadline();digest=call('ecr','describe-images','--repository-name','forge-demo/control','--image-ids','imageTag='+tag)['imageDetails'][0]['imageDigest'];pins=json.load(open(L/'image-digests.json'));pins['control']=digest;(L/'image-digests.json').write_text(json.dumps(pins,indent=2))
subprocess.run(['python3','scripts/cloud/render_apps.py'],check=True)
items=json.load(open(L/'apps.json'))['items'];deployment=next(x for x in items if x['kind']=='Deployment' and x['metadata']['name']=='forge-control-plane');target=L/'hardware-deployment.json';target.write_text(json.dumps(deployment));target.chmod(0o600)
subprocess.run(['kubectl','--kubeconfig',str(L/'kubeconfig'),'apply','-f',str(target)],check=True)
subprocess.run(['kubectl','--kubeconfig',str(L/'kubeconfig'),'-n','forge-workloads','rollout','status','deployment/forge-control-plane','--timeout=180s'],check=True)
assert call('lambda','get-function-configuration','--function-name','forge-demo-cleanup')['Environment']['Variables']['DELETE_AFTER']==life['deleteAfter']
(L/'hardware-rollout.json').write_text(json.dumps({'sourceCommit':sha,'imageDigest':digest,'rollout':'Ready','deleteAfter':life['deleteAfter'],'budgetUSD':100,'nodeCountUnchanged':True},indent=2));print('Hardware UI rollout Ready; original cleanup deadline unchanged.',flush=True)
