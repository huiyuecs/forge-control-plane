"""Render three deployment-owned ECR repos and one bounded remote image build."""
import json
from render import OUT, ROOT, SCOPE, TAG, role, allow, ref, get, sub, save

COMMITS={
 'control':'c2bf02c97f38d45aa839318fcecbdce73be49082',
 'agent':'1fbea04a4210d51910c13ee91646cc442b094662',
 'trade':'a1088f037c31523f9a21684885d8789367ebeedf',
}
commands=[]
for name,repo in [('control','forge-control-plane'),('agent','Forge-Self-Evolving-Agent-Runtime'),('trade','cloudscaletrade-java')]:
 commands += [f'git init {name}',f'git -C {name} remote add origin https://github.com/huiyuecs/{repo}.git',f'git -C {name} fetch --depth 1 origin {COMMITS[name]}',f'git -C {name} checkout FETCH_HEAD']
commands += [
 'docker build -t "$REGISTRY/forge-demo/control:demo" control',
 'docker build -f agent/deploy/cloud/Dockerfile -t "$REGISTRY/forge-demo/agent:demo" agent',
 'docker build --build-arg VITE_GRAFANA_URL=/grafana/d/cloudscaletrade -t "$REGISTRY/forge-demo/trade:demo" trade',
 'docker push "$REGISTRY/forge-demo/control:demo"',
 'docker push "$REGISTRY/forge-demo/agent:demo"',
 'docker push "$REGISTRY/forge-demo/trade:demo"',
]
buildspec={'version':0.2,'phases':{'pre_build':{'commands':['aws ecr get-login-password --region "$AWS_DEFAULT_REGION" | docker login --username AWS --password-stdin "$REGISTRY"']},'build':{'commands':commands}}}
r={}
for name in ('control','agent','trade'):
 r['Repo'+name]={'Type':'AWS::ECR::Repository','Properties':{'RepositoryName':'forge-demo/'+name,'EmptyOnDelete':True,'ImageScanningConfiguration':{'ScanOnPush':True},'Tags':TAG}}
r['BuildRole']=role('codebuild.amazonaws.com',statements=[
 allow(['ecr:GetAuthorizationToken']),
 allow(['ecr:BatchCheckLayerAvailability','ecr:GetDownloadUrlForLayer','ecr:BatchGetImage','ecr:InitiateLayerUpload','ecr:UploadLayerPart','ecr:CompleteLayerUpload','ecr:PutImage'],[get('Repo'+n) for n in ('control','agent','trade')]),
 allow(['logs:CreateLogStream','logs:PutLogEvents'],sub('arn:aws:logs:${AWS::Region}:${AWS::AccountId}:log-group:/aws/codebuild/forge-demo-images:*'))])
r['BuildRole']['Properties']['RoleName']='forge-demo-build-role'
r['Log']={'Type':'AWS::Logs::LogGroup','Properties':{'LogGroupName':'/aws/codebuild/forge-demo-images','RetentionInDays':3}}
r['Builder']={'Type':'AWS::CodeBuild::Project','DependsOn':['Log','Repocontrol','Repoagent','Repotrade'],'Properties':{'Name':'forge-demo-images','ServiceRole':get('BuildRole'),'Source':{'Type':'NO_SOURCE','BuildSpec':json.dumps(buildspec)},'Artifacts':{'Type':'NO_ARTIFACTS'},'TimeoutInMinutes':25,'QueuedTimeoutInMinutes':10,'ConcurrentBuildLimit':1,'Environment':{'Type':'LINUX_CONTAINER','ComputeType':'BUILD_GENERAL1_MEDIUM','Image':'aws/codebuild/standard:7.0','PrivilegedMode':True,'EnvironmentVariables':[{'Name':'REGISTRY','Value':sub('${AWS::AccountId}.dkr.ecr.${AWS::Region}.amazonaws.com')}]},'LogsConfig':{'CloudWatchLogs':{'Status':'ENABLED','GroupName':'/aws/codebuild/forge-demo-images'}},'Tags':TAG}}
save('build',r,{'BuildProject':ref('Builder')})
print('Rendered bounded CodeBuild + three ECR repositories')
