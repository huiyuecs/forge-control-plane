"""Render three private HTTPS viewer endpoints; uses locally stored generated secrets."""
import base64
import json
import os
import secrets
from render import OUT, ROOT, TAG, get, save

state=json.loads((OUT/'network.json').read_text())
secretfile=OUT/'access.json'
if secretfile.exists(): secret=json.loads(secretfile.read_text())
else:
 secret={'username':'interviewer','password':secrets.token_urlsafe(24),'session':secrets.token_urlsafe(32),'originKey':secrets.token_urlsafe(32)}
 fd=os.open(secretfile,os.O_WRONLY|os.O_CREAT|os.O_EXCL,0o600)
 with os.fdopen(fd,'w') as f:json.dump(secret,f,indent=2)
code=(ROOT/'scripts/cloud/viewer-auth.js').read_text().replace('__SESSION__',secret['session']).replace('__BASIC__','Basic '+base64.b64encode((secret['username']+':'+secret['password']).encode()).decode())
r={
 'OriginIngress':{'Type':'AWS::EC2::SecurityGroupIngress','Properties':{'GroupId':state['clusterSecurityGroup'],'IpProtocol':'tcp','FromPort':30080,'ToPort':30080,'SourcePrefixListId':state['cloudFrontPrefixList'],'Description':'Private demo origin: CloudFront origin-facing network only'}}
}
outputs={}
for app in ('control','agent','trade'):
 r['Auth'+app]={'Type':'AWS::CloudFront::Function','Properties':{'Name':'forge-demo-auth-'+app,'AutoPublish':True,'FunctionCode':code,'FunctionConfig':{'Comment':'Temporary private interview demo access','Runtime':'cloudfront-js-2.0'}}}
 r['Site'+app]={'Type':'AWS::CloudFront::Distribution','Properties':{'Tags':TAG,'DistributionConfig':{'Enabled':True,'Comment':'Temporary '+app+' interview demo','PriceClass':'PriceClass_100','HttpVersion':'http2','Origins':[{'Id':'eks-origin','DomainName':state['nodeDNS'],'CustomOriginConfig':{'HTTPPort':30080,'OriginProtocolPolicy':'http-only','OriginReadTimeout':60},'OriginCustomHeaders':[{'HeaderName':'X-Forge-Origin-Key','HeaderValue':secret['originKey']},{'HeaderName':'X-Forge-App','HeaderValue':app}]}],'DefaultCacheBehavior':{'TargetOriginId':'eks-origin','ViewerProtocolPolicy':'redirect-to-https','AllowedMethods':['GET','HEAD','OPTIONS','POST','PUT','PATCH','DELETE'],'CachedMethods':['GET','HEAD'],'Compress':True,'DefaultTTL':0,'MinTTL':0,'MaxTTL':0,'ForwardedValues':{'QueryString':True,'Headers':['*'],'Cookies':{'Forward':'all'}},'FunctionAssociations':[{'EventType':'viewer-request','FunctionARN':get('Auth'+app,'FunctionARN')}]},'ViewerCertificate':{'CloudFrontDefaultCertificate':True}}}}
 outputs[app+'Domain']=get('Site'+app,'DomainName')
save('edge',r,outputs)
print('Rendered private CloudFront endpoints. Access credentials remain in ignored local state.')
