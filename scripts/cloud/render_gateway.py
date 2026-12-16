"""Render the authenticated-edge origin router; credentials stay in ignored state."""
import json
import os
from render import OUT
s=json.loads((OUT/'access.json').read_text());net=json.loads((OUT/'network.json').read_text())
config='''events {}\nhttp {
 access_log off;
 resolver __DNS__ valid=30s ipv6=off;
 map $http_x_forge_app $backend {
  control forge-live-control-plane.forge-workloads.svc.cluster.local:8080;
  agent forge-agent.forge-agent.svc.cluster.local:8080;
  trade trading-app.cloudscaletrade.svc.cluster.local:8080;
  default "";
 }
 map $http_x_forge_app $upstream_origin {
  control "";
  default $http_origin;
 }
 server { listen 8080; client_max_body_size 512k;
  if ($http_x_forge_origin_key != "__KEY__") { return 403; }
  if ($backend = "") { return 403; }
  location /grafana/ {
   if ($http_x_forge_app != "trade") { return 404; }
   set $grafana_backend grafana.cloudscaletrade.svc.cluster.local:3000;
   proxy_pass http://$grafana_backend;
   proxy_set_header Host $host;
   proxy_set_header X-Forwarded-Proto https;
   proxy_buffering off;
  }
  location / {
   proxy_pass http://$backend;
   proxy_set_header Host $host;
   proxy_set_header Origin $upstream_origin;
   proxy_set_header X-Forwarded-Proto https;
   proxy_buffering off;
   proxy_read_timeout 180s;
  }
 }
}\n'''.replace('__DNS__',net['dns']).replace('__KEY__',s['originKey'])
items=[
 {'apiVersion':'v1','kind':'ConfigMap','metadata':{'name':'cloud-gateway','namespace':'forge-workloads'},'data':{'nginx.conf':config}},
 {'apiVersion':'apps/v1','kind':'Deployment','metadata':{'name':'cloud-gateway','namespace':'forge-workloads'},'spec':{'replicas':1,'selector':{'matchLabels':{'app':'cloud-gateway'}},'template':{'metadata':{'labels':{'app':'cloud-gateway'}},'spec':{'containers':[{'name':'gateway','image':'nginx:1.28-alpine','ports':[{'containerPort':8080}],'resources':{'requests':{'cpu':'25m','memory':'32Mi'},'limits':{'cpu':'250m','memory':'128Mi'}},'volumeMounts':[{'name':'config','mountPath':'/etc/nginx/nginx.conf','subPath':'nginx.conf','readOnly':True}],'readinessProbe':{'tcpSocket':{'port':8080},'periodSeconds':5}}],'volumes':[{'name':'config','configMap':{'name':'cloud-gateway'}}]}}}},
 {'apiVersion':'v1','kind':'Service','metadata':{'name':'cloud-gateway','namespace':'forge-workloads'},'spec':{'type':'NodePort','selector':{'app':'cloud-gateway'},'ports':[{'port':8080,'targetPort':8080,'nodePort':30080}]}}
]
fd=os.open(OUT/'gateway.json',os.O_WRONLY|os.O_CREAT|os.O_TRUNC,0o600)
with os.fdopen(fd,'w') as f:json.dump({'apiVersion':'v1','kind':'List','items':items},f,indent=2)
print('Rendered gateway with deployment-specific origin key (not printed).')
