"""Render namespaced applications; all secrets go to ignored local deployment state."""
import hashlib
import json
import os
import secrets
from render import ROOT, OUT

registry=json.loads((OUT/'identity.json').read_text())['registry']
images=json.loads((OUT/'image-digests.json').read_text()) if (OUT/'image-digests.json').exists() else {}
def release_image(name):return registry+'/'+name+('@'+images[name] if name in images else ':demo')
items=[]
def add(kind,name,ns,spec=None,**extra):
 d={'apiVersion':'apps/v1' if kind in ('Deployment','StatefulSet') else 'v1','kind':kind,'metadata':{'name':name,'namespace':ns,'labels':{'app.kubernetes.io/part-of':'forge-interview-demo'}}}
 if spec is not None:d['spec']=spec
 d.update(extra);items.append(d);return d

def resources(cpu,mem,limit='1',maxmem=None):return {'requests':{'cpu':cpu,'memory':mem},'limits':{'cpu':limit,'memory':maxmem or mem}}
def service(name,ns,port,target=None):
 return add('Service',name,ns,{'selector':{'app':name},'ports':[{'port':port,'targetPort':target or port}]})
def workload(name,ns,containers,volumes=None,stateful=False,security=None,claims=None):
 pod={'containers':containers}
 if volumes:pod['volumes']=volumes
 if security:pod['securityContext']=security
 spec={'replicas':1,'selector':{'matchLabels':{'app':name}},'template':{'metadata':{'labels':{'app':name}},'spec':pod}}
 if stateful:
  spec['serviceName']=name
  if claims:spec['volumeClaimTemplates']=claims
 else:spec['strategy']={'type':'Recreate'}
 return add('StatefulSet' if stateful else 'Deployment',name,ns,spec)
def env(values):return [{'name':k,'value':v} for k,v in values.items()]
def secretEnv(name,key):return {'name':name,'valueFrom':{'secretKeyRef':{'name':'cloud-credentials','key':key}}}
def probe(port):return {'tcpSocket':{'port':port},'initialDelaySeconds':5,'periodSeconds':5}
def claims(size):return [{'metadata':{'name':'data'},'spec':{'accessModes':['ReadWriteOnce'],'storageClassName':'local-path','resources':{'requests':{'storage':size}}}}]
secretfile=OUT/'app-secrets.json'
if secretfile.exists():s=json.loads(secretfile.read_text())
else:
 s={k:secrets.token_urlsafe(32) for k in ('databasePassword','jwtSecret','operator','alpha-user','beta-user')}
 fd=os.open(secretfile,os.O_WRONLY|os.O_CREAT|os.O_EXCL,0o600)
 with os.fdopen(fd,'w') as f:json.dump(s,f,indent=2)
if 'grafanaPassword' not in s:
 s['grafanaPassword']=secrets.token_urlsafe(32)
 secretfile.write_text(json.dumps(s,indent=2))
 os.chmod(secretfile,0o600)
ns='cloudscaletrade'
add('Secret','cloud-credentials',ns,type='Opaque',stringData={'database-password':s['databasePassword'],'jwt-secret':s['jwtSecret'],'grafana-password':s['grafanaPassword']})
for name,port,image,vars_,res,size,mount,security in [
 ('postgres',5432,'postgres:17-alpine',{'POSTGRES_DB':'cloudscaletrade','POSTGRES_USER':'trade','PGDATA':'/var/lib/postgresql/data/pgdata'},resources('100m','256Mi','1','768Mi'),'2Gi','/var/lib/postgresql/data',None),
 ('kafka',9092,'apache/kafka:4.0.2',{'KAFKA_NODE_ID':'1','KAFKA_PROCESS_ROLES':'broker,controller','KAFKA_LISTENERS':'PLAINTEXT://:9092,CONTROLLER://:9093','KAFKA_ADVERTISED_LISTENERS':'PLAINTEXT://kafka:9092','KAFKA_LISTENER_SECURITY_PROTOCOL_MAP':'CONTROLLER:PLAINTEXT,PLAINTEXT:PLAINTEXT','KAFKA_INTER_BROKER_LISTENER_NAME':'PLAINTEXT','KAFKA_CONTROLLER_LISTENER_NAMES':'CONTROLLER','KAFKA_CONTROLLER_QUORUM_VOTERS':'1@localhost:9093','KAFKA_OFFSETS_TOPIC_REPLICATION_FACTOR':'1','KAFKA_TRANSACTION_STATE_LOG_REPLICATION_FACTOR':'1','KAFKA_TRANSACTION_STATE_LOG_MIN_ISR':'1','KAFKA_GROUP_INITIAL_REBALANCE_DELAY_MS':'0','KAFKA_LOG_DIRS':'/var/lib/kafka/data/logs','KAFKA_HEAP_OPTS':'-Xmx512m -Xms256m'},resources('250m','768Mi','1','1280Mi'),'4Gi','/var/lib/kafka/data',{'fsGroup':1000}),
]:
 e=env(vars_)
 if name=='postgres':e.append(secretEnv('POSTGRES_PASSWORD','database-password'))
 c={'name':name,'image':image,'ports':[{'containerPort':port}],'env':e,'resources':res,'readinessProbe':probe(port),'volumeMounts':[{'name':'data','mountPath':mount}]}
 workload(name,ns,[c],stateful=True,security=security,claims=claims(size));service(name,ns,port)
workload('redis',ns,[{'name':'redis','image':'redis:7.4-alpine','ports':[{'containerPort':6379}],'resources':resources('25m','64Mi','250m','128Mi'),'readinessProbe':probe(6379)}]);service('redis',ns,6379)
trade={'name':'app','image':release_image('trade'),'ports':[{'containerPort':8080}],'env':env({'DB_URL':'jdbc:postgresql://postgres:5432/cloudscaletrade','DB_USER':'trade','KAFKA_BOOTSTRAP_SERVERS':'kafka:9092','REDIS_HOST':'redis','SECURE_COOKIES':'true','CONSUMER_DRILL_ENABLED':'true','JAVA_TOOL_OPTIONS':'-XX:MaxRAMPercentage=65.0 -XX:ActiveProcessorCount=2'})+[secretEnv('DB_PASSWORD','database-password'),secretEnv('JWT_SECRET','jwt-secret')],'resources':resources('250m','768Mi','1','1536Mi'),'startupProbe':{'httpGet':{'path':'/actuator/health/liveness','port':8080},'failureThreshold':60,'periodSeconds':5},'readinessProbe':{'httpGet':{'path':'/actuator/health/readiness','port':8080},'periodSeconds':5}}
d=workload('trading-app',ns,[trade]);d['spec']['template']['spec']['enableServiceLinks']=False
d['spec']['template']['spec']['initContainers']=[{'name':'wait-for-dependencies','image':'busybox:1.37','command':['sh','-c','until nc -z postgres 5432 && nc -z kafka 9092 && nc -z redis 6379; do sleep 3; done'],'resources':resources('10m','16Mi','100m','32Mi')}];service('trading-app',ns,8080)
# The Go service uses its committed runtime RBAC and CRD, applied separately.
config={'tenants':[{'id':t,'namespace':'forge-'+t,'quota':{'cpu':1,'memoryGiB':2,'environments':1}} for t in ('alpha','beta')],'principals':[{'name':name,'role':'admin' if name=='operator' else 'tenant','tokenSHA256':hashlib.sha256(s[name].encode()).hexdigest(),**({} if name=='operator' else {'tenantId':name.split('-')[0]})} for name in ('operator','alpha-user','beta-user')]}
add('Secret','forge-tenants','forge-workloads',type='Opaque',stringData={'tenants.json':json.dumps(config)})
control={'name':'api','image':release_image('control'),'args':['-mode','kubernetes','-addr','0.0.0.0:8080','-tenants','/etc/forge/tenants.json','-region','us-east','-web','/web'],'ports':[{'containerPort':8080}],'volumeMounts':[{'name':'tenants','mountPath':'/etc/forge','readOnly':True}],'resources':resources('100m','128Mi','1','512Mi'),'startupProbe':{'httpGet':{'path':'/healthz','port':8080},'periodSeconds':5,'failureThreshold':60},'readinessProbe':{'httpGet':{'path':'/readyz','port':8080},'periodSeconds':5},'securityContext':{'allowPrivilegeEscalation':False,'readOnlyRootFilesystem':True,'capabilities':{'drop':['ALL']}}}
d=workload('forge-control-plane','forge-workloads',[control],[{'name':'tenants','secret':{'secretName':'forge-tenants'}}],security={'runAsNonRoot':True,'runAsUser':65532,'seccompProfile':{'type':'RuntimeDefault'}});d['spec']['template']['spec']['serviceAccountName']='forge-control-plane';service('forge-live-control-plane','forge-workloads',8080)['spec']['selector']={'app':'forge-control-plane'}
# Existing runtime Roles in each tenant namespace are copied from the committed role.
for t in ('alpha','beta'):
 ns='forge-'+t
 add('ResourceQuota','tenant-workloads',ns,{'hard':{'requests.cpu':'1','requests.memory':'2Gi','limits.cpu':'1','limits.memory':'2Gi','pods':'2','services':'2','count/deployments.apps':'2'}})
# The agent stays loopback-only; only its same-Pod proxy can reach it.
ns='forge-agent'
agentconf='''events {}\nhttp { access_log off; server { listen 8080; location / { proxy_pass http://127.0.0.1:8765; proxy_set_header Host 127.0.0.1:8765; proxy_set_header Origin ""; proxy_buffering off; proxy_read_timeout 180s; proxy_cookie_flags forge_web secure httponly samesite=strict; } } }\n'''
add('ConfigMap','agent-proxy',ns,data={'nginx.conf':agentconf})
agent={'name':'runtime','image':release_image('agent'),'resources':resources('100m','256Mi','1','768Mi'),'volumeMounts':[{'name':'workspace','mountPath':'/workspace'},{'name':'home','mountPath':'/home/forge'}]}
proxy={'name':'proxy','image':'nginx:1.28-alpine','ports':[{'containerPort':8080}],'resources':resources('25m','32Mi','250m','128Mi'),'volumeMounts':[{'name':'proxy-config','mountPath':'/etc/nginx/nginx.conf','subPath':'nginx.conf','readOnly':True}],'readinessProbe':{'httpGet':{'path':'/','port':8080},'periodSeconds':5}}
workload('forge-agent',ns,[agent,proxy],[{'name':'workspace','emptyDir':{}},{'name':'home','emptyDir':{}},{'name':'proxy-config','configMap':{'name':'agent-proxy'}}],security={'fsGroup':10001});service('forge-agent',ns,8080)
# Secrets are stored only in this ignored manifest, never printed or committed.
fd=os.open(OUT/'apps.json',os.O_WRONLY|os.O_CREAT|os.O_TRUNC,0o600)
with os.fdopen(fd,'w') as f:json.dump({'apiVersion':'v1','kind':'List','items':items},f,indent=2)
print('Rendered application workloads and generated secrets into ignored local state.')
