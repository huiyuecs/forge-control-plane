"""Render deployment-scoped CloudFormation templates without making AWS calls."""
import datetime
import json
import pathlib
import sys

ROOT = pathlib.Path(__file__).resolve().parents[2]
OUT = ROOT/'.local/cloud'
OUT.mkdir(parents=True, exist_ok=True)
SCOPE='forge-demo-20261216'
TAG=[{'Key':'DeploymentScope','Value':SCOPE}]
def ref(name): return {'Ref':name}
def get(name, attr='Arn'): return {'Fn::GetAtt':[name,attr]}
def sub(s): return {'Fn::Sub':s}
def role(service, policies=None, statements=None):
    p={'AssumeRolePolicyDocument':{'Version':'2012-10-17','Statement':[{'Effect':'Allow','Principal':{'Service':service},'Action':'sts:AssumeRole'}]},'Tags':TAG}
    if policies: p['ManagedPolicyArns']=['arn:aws:iam::aws:policy/'+v for v in policies]
    if statements: p['Policies']=[{'PolicyName':'DeploymentActions','PolicyDocument':{'Version':'2012-10-17','Statement':statements}}]
    return {'Type':'AWS::IAM::Role','Properties':p}
def allow(actions, resources='*'): return {'Effect':'Allow','Action':actions,'Resource':resources}
def save(name, resources, outputs=None):
    data={'AWSTemplateFormatVersion':'2010-09-09','Description':'Bounded two-day Forge interview deployment','Resources':resources}
    if outputs:data['Outputs']={k:{'Value':v} for k,v in outputs.items()}
    (OUT/(name+'.json')).write_text(json.dumps(data,indent=2)+'\n')
    return data

def render():
    statefile=OUT/'lifecycle.json'
    if statefile.exists(): life=json.loads(statefile.read_text())
    else:
        start=datetime.datetime.now(datetime.timezone.utc)
        life={'scope':SCOPE,'region':'us-east-2','budgetUSD':100,'preparedAt':start.isoformat(),'deleteAfter':(start+datetime.timedelta(hours=44)).isoformat(),'latestFinish':(start+datetime.timedelta(hours=48)).isoformat(),'stackOrder':['forge-demo-edge','forge-demo-build','forge-demo-infra','forge-demo-guard']}
        statefile.write_text(json.dumps(life,indent=2)+'\n')
    if datetime.datetime.now(datetime.timezone.utc) >= datetime.datetime.fromisoformat(life['deleteAfter']):
        raise SystemExit('Saved deployment lifecycle has expired; do not reuse its scope or silently extend its deadline.')
    # One stack owns the cluster and node group. CloudFormation deletes nodes
    # before the control plane and networking because of these references.
    r={
      'VPC':{'Type':'AWS::EC2::VPC','Properties':{'CidrBlock':'10.84.0.0/16','EnableDnsSupport':True,'EnableDnsHostnames':True,'Tags':TAG}},
      'IGW':{'Type':'AWS::EC2::InternetGateway','Properties':{'Tags':TAG}},
      'Attachment':{'Type':'AWS::EC2::VPCGatewayAttachment','Properties':{'VpcId':ref('VPC'),'InternetGatewayId':ref('IGW')}},
      'Routes':{'Type':'AWS::EC2::RouteTable','Properties':{'VpcId':ref('VPC'),'Tags':TAG}},
      'DefaultRoute':{'Type':'AWS::EC2::Route','DependsOn':'Attachment','Properties':{'RouteTableId':ref('Routes'),'DestinationCidrBlock':'0.0.0.0/0','GatewayId':ref('IGW')}},
      'ClusterRole':role('eks.amazonaws.com',['AmazonEKSClusterPolicy']),
      'NodeRole':role('ec2.amazonaws.com',['AmazonEKSWorkerNodePolicy','AmazonEC2ContainerRegistryPullOnly','AmazonEKS_CNI_Policy']),
    }
    for suffix,index,cidr in [('A',0,'10.84.1.0/24'),('B',1,'10.84.2.0/24')]:
        r['Subnet'+suffix]={'Type':'AWS::EC2::Subnet','Properties':{'VpcId':ref('VPC'),'CidrBlock':cidr,'AvailabilityZone':{'Fn::Select':[index,{'Fn::GetAZs':''}]},'MapPublicIpOnLaunch':True,'Tags':TAG}}
        r['Assoc'+suffix]={'Type':'AWS::EC2::SubnetRouteTableAssociation','Properties':{'SubnetId':ref('Subnet'+suffix),'RouteTableId':ref('Routes')}}
    r['Cluster']={'Type':'AWS::EKS::Cluster','Properties':{'Name':'forge-interview-demo','Version':'1.35','RoleArn':get('ClusterRole'),'AccessConfig':{'AuthenticationMode':'API','BootstrapClusterCreatorAdminPermissions':True},'UpgradePolicy':{'SupportType':'STANDARD'},'ResourcesVpcConfig':{'SubnetIds':[ref('SubnetA'),ref('SubnetB')],'EndpointPublicAccess':True,'EndpointPrivateAccess':True},'Tags':TAG}}
    operator_network = OUT/'operator-network.json'
    if operator_network.exists():
        r['Cluster']['Properties']['ResourcesVpcConfig']['PublicAccessCidrs'] = json.loads(operator_network.read_text())['publicAccessCidrs']
    r['NodeTemplate']={'Type':'AWS::EC2::LaunchTemplate','Properties':{'LaunchTemplateName':'forge-demo-nodes','LaunchTemplateData':{'MetadataOptions':{'HttpEndpoint':'enabled','HttpTokens':'required','HttpPutResponseHopLimit':1},'BlockDeviceMappings':[{'DeviceName':'/dev/xvda','Ebs':{'VolumeSize':20,'VolumeType':'gp3','Encrypted':True,'DeleteOnTermination':True}}]},'TagSpecifications':[{'ResourceType':'launch-template','Tags':TAG}]}}
    r['Nodes']={'Type':'AWS::EKS::Nodegroup','DependsOn':['DefaultRoute','AssocA','AssocB'],'Properties':{'ClusterName':ref('Cluster'),'NodegroupName':'demo-workers','NodeRole':get('NodeRole'),'Subnets':[ref('SubnetA')],'InstanceTypes':['m7i-flex.large'],'AmiType':'AL2023_x86_64_STANDARD','CapacityType':'ON_DEMAND','LaunchTemplate':{'Id':ref('NodeTemplate'),'Version':get('NodeTemplate','LatestVersionNumber')},'ScalingConfig':{'MinSize':2,'MaxSize':2,'DesiredSize':2},'Tags':{'DeploymentScope':SCOPE}}}
    save('infra',r,{'ClusterName':ref('Cluster'),'VpcId':ref('VPC'),'NodeRole':get('NodeRole')})
    account='${AWS::AccountId}';region='${AWS::Region}'
    stacks=[sub('arn:${AWS::Partition}:cloudformation:${AWS::Region}:${AWS::AccountId}:stack/'+v+'/*') for v in life['stackOrder']]
    # The role has no creation, launch, IAM grant or general compute execution permissions.
    # Cleanup uses CloudFormation's exact registered stack IDs and verifies tags first.
    actions=[allow(['cloudformation:DescribeStacks','cloudformation:DeleteStack','cloudformation:ListStackResources'],stacks),
      allow(['eks:DescribeCluster','eks:DeleteCluster','eks:DescribeNodegroup','eks:DeleteNodegroup'],[sub('arn:aws:eks:${AWS::Region}:${AWS::AccountId}:cluster/forge-interview-demo'),sub('arn:aws:eks:${AWS::Region}:${AWS::AccountId}:nodegroup/forge-interview-demo/*/*')]),
      allow(['ec2:Describe*','ec2:DeleteVpc','ec2:DeleteSubnet','ec2:DeleteSecurityGroup','ec2:RevokeSecurityGroupIngress','ec2:DeleteRoute','ec2:DeleteRouteTable','ec2:DisassociateRouteTable','ec2:DetachInternetGateway','ec2:DeleteInternetGateway','ec2:DeleteLaunchTemplate']),
      allow(['iam:GetRole','iam:DeleteRole','iam:DetachRolePolicy','iam:DeleteRolePolicy','iam:ListRolePolicies','iam:ListAttachedRolePolicies','iam:ListInstanceProfilesForRole','iam:ListRoleTags'],sub('arn:aws:iam::${AWS::AccountId}:role/forge-demo-*')),
      allow(['codebuild:DeleteProject','codebuild:BatchGetProjects'],sub('arn:aws:codebuild:${AWS::Region}:${AWS::AccountId}:project/forge-demo-*')),
      allow(['ecr:DeleteRepository','ecr:DescribeRepositories','ecr:ListImages','ecr:BatchDeleteImage'],sub('arn:aws:ecr:${AWS::Region}:${AWS::AccountId}:repository/forge-demo/*')),
      allow(['cloudfront:GetDistribution','cloudfront:GetDistributionConfig','cloudfront:UpdateDistribution','cloudfront:DeleteDistribution','cloudfront:ListTagsForResource','cloudfront:DeleteFunction','cloudfront:DescribeFunction','cloudfront:GetFunction']),
      allow(['events:RemoveTargets','events:DeleteRule','events:DescribeRule','events:ListTargetsByRule'],sub('arn:aws:events:${AWS::Region}:${AWS::AccountId}:rule/forge-demo-*')),
      allow(['lambda:DeleteFunction','lambda:GetFunction','lambda:RemovePermission','lambda:GetPolicy'],sub('arn:aws:lambda:${AWS::Region}:${AWS::AccountId}:function:forge-demo-*')),
      allow(['logs:DescribeLogGroups']),
      allow(['logs:DeleteLogGroup','logs:ListTagsForResource'],sub('arn:aws:logs:${AWS::Region}:${AWS::AccountId}:log-group:/aws/*/forge-demo-*')),
      allow(['logs:CreateLogStream','logs:PutLogEvents'],sub('arn:aws:logs:${AWS::Region}:${AWS::AccountId}:log-group:/aws/lambda/forge-demo-cleanup:*'))]
    guard={
      'Role':role('lambda.amazonaws.com',statements=actions),
      'Log':{'Type':'AWS::Logs::LogGroup','Properties':{'LogGroupName':'/aws/lambda/forge-demo-cleanup','RetentionInDays':3}},
      'Cleanup':{'Type':'AWS::Lambda::Function','DependsOn':'Log','Properties':{'FunctionName':'forge-demo-cleanup','Runtime':'python3.13','Handler':'index.handler','Role':get('Role'),'Timeout':60,'MemorySize':128,'Environment':{'Variables':{'DELETE_AFTER':life['deleteAfter'],'DEPLOYMENT_SCOPE':SCOPE,'STACKS':json.dumps(life['stackOrder'])}},'Code':{'ZipFile':(ROOT/'scripts/cloud/cleanup.py').read_text()},'Tags':TAG}},
      'Schedule':{'Type':'AWS::Events::Rule','Properties':{'Name':'forge-demo-ttl','ScheduleExpression':'rate(5 minutes)','State':'ENABLED','Targets':[{'Id':'ttl-cleanup','Arn':get('Cleanup')}] }},
      'Permission':{'Type':'AWS::Lambda::Permission','Properties':{'Action':'lambda:InvokeFunction','FunctionName':ref('Cleanup'),'Principal':'events.amazonaws.com','SourceArn':get('Schedule')}}
    }
    guard['Role']['Properties']['RoleName']='forge-demo-cleanup-role'
    save('guard',guard,{'DeleteAfter':life['deleteAfter'],'CleanupFunction':ref('Cleanup')})
    print(json.dumps(life,indent=2))

if __name__=='__main__':render()
