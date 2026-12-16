"""Render bounded trading metrics and Grafana under its authenticated viewer URL."""
import json
from pathlib import Path
from render import OUT, ROOT

sites=json.loads((OUT/'endpoints.json').read_text())
trade=ROOT.parent/'cloudscaletrade-java'
ns='cloudscaletrade';items=[]
def cm(name,data):items.append({'apiVersion':'v1','kind':'ConfigMap','metadata':{'name':name,'namespace':ns},'data':data})
def deploy(name,image,port,res,volumes,mounts,env=None,args=None):
 c={'name':name,'image':image,'ports':[{'containerPort':port}],'resources':{'requests':{'cpu':'50m','memory':'128Mi'},'limits':{'cpu':'250m','memory':res}},'volumeMounts':mounts,'readinessProbe':{'tcpSocket':{'port':port},'periodSeconds':5}}
 if env:c['env']=[{'name':k,'value':v} for k,v in env.items()]
 if args:c['args']=args
 items.append({'apiVersion':'apps/v1','kind':'Deployment','metadata':{'name':name,'namespace':ns},'spec':{'replicas':1,'selector':{'matchLabels':{'app':name}},'template':{'metadata':{'labels':{'app':name}},'spec':{'securityContext':{'fsGroup':472 if name=='grafana' else 65534},'containers':[c],'volumes':volumes}}}})
 items.append({'apiVersion':'v1','kind':'Service','metadata':{'name':name,'namespace':ns},'spec':{'selector':{'app':name},'ports':[{'port':port,'targetPort':port}]}})
cm('prometheus',{'prometheus.yml':'''global:
  scrape_interval: 5s
  evaluation_interval: 5s
rule_files:
  - /etc/prometheus/alerts.yml
scrape_configs:
  - job_name: cloudscaletrade
    metrics_path: /actuator/prometheus
    static_configs:
      - targets: ['trading-app:8080']
''','alerts.yml':(trade/'monitoring/alerts.yml').read_text()})
deploy('prometheus','prom/prometheus:v3.7.3',9090,'256Mi',[{'name':'config','configMap':{'name':'prometheus'}},{'name':'data','emptyDir':{'sizeLimit':'256Mi'}}],[{'name':'config','mountPath':'/etc/prometheus','readOnly':True},{'name':'data','mountPath':'/prometheus'}],args=['--config.file=/etc/prometheus/prometheus.yml','--storage.tsdb.path=/prometheus','--storage.tsdb.retention.time=2h','--storage.tsdb.retention.size=128MB'])
cm('grafana-datasource',{'default.yml':(trade/'monitoring/grafana/datasources.yml').read_text()})
cm('grafana-provider',{'default.yml':(trade/'monitoring/grafana/dashboards.yml').read_text()})
cm('grafana-dashboard',{'trading.json':(trade/'monitoring/grafana/trading.json').read_text()})
deploy('grafana','grafana/grafana:12.2.1',3000,'256Mi',[{'name':'datasource','configMap':{'name':'grafana-datasource'}},{'name':'provider','configMap':{'name':'grafana-provider'}},{'name':'dashboard','configMap':{'name':'grafana-dashboard'}},{'name':'data','emptyDir':{'sizeLimit':'128Mi'}}],[{'name':'datasource','mountPath':'/etc/grafana/provisioning/datasources','readOnly':True},{'name':'provider','mountPath':'/etc/grafana/provisioning/dashboards','readOnly':True},{'name':'dashboard','mountPath':'/var/lib/grafana/dashboards','readOnly':True},{'name':'data','mountPath':'/var/lib/grafana'}],env={'GF_AUTH_ANONYMOUS_ENABLED':'true','GF_AUTH_ANONYMOUS_ORG_ROLE':'Viewer','GF_AUTH_DISABLE_LOGIN_FORM':'true','GF_AUTH_BASIC_ENABLED':'false','GF_SERVER_ROOT_URL':sites['trade']+'/grafana/','GF_SERVER_SERVE_FROM_SUB_PATH':'true','GF_USERS_ALLOW_SIGN_UP':'false','GF_ANALYTICS_REPORTING_ENABLED':'false','GF_ANALYTICS_CHECK_FOR_UPDATES':'false'})
for item in items:
 if item['kind']=='Deployment' and item['metadata']['name']=='grafana':
  item['spec']['template']['spec']['containers'][0]['env'].append({'name':'GF_SECURITY_ADMIN_PASSWORD','valueFrom':{'secretKeyRef':{'name':'cloud-credentials','key':'grafana-password'}}})
(OUT/'monitoring.json').write_text(json.dumps({'apiVersion':'v1','kind':'List','items':items},indent=2)+'\n')
print('Rendered internal measured metrics and same-origin read-only Grafana.')
