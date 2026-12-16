// Browser-only simulator. No cloud, Redfish, Kubernetes or GPU API calls.
export function initialHardware(){return {version:1,hosts:[{id:'metal-01',rack:'rack-a',cpu:64,memory:512,gpus:8,state:'Discovered',tenant:null,incident:null},{id:'metal-02',rack:'rack-b',cpu:64,memory:512,gpus:8,state:'Available',tenant:null,incident:null}],events:[],samples:[],allocations:0,reclaims:0,recoveries:0,recoveryMs:[]};}
export function hardwareMetrics(s){return {allocated:s.hosts.filter(h=>h.tenant).length,available:s.hosts.filter(h=>h.state==='Available').length,incidents:s.hosts.filter(h=>h.incident).length,quarantined:s.hosts.filter(h=>h.incident&&['Quarantined','Drained','Repaired','Validated'].includes(h.incident.stage)).length,reservedGPUs:s.hosts.filter(h=>h.tenant).reduce((n,h)=>n+h.gpus,0),allocations:s.allocations,reclaims:s.reclaims,recoveries:s.recoveries,meanRecoverySeconds:s.recoveryMs.length?s.recoveryMs.reduce((a,b)=>a+b,0)/s.recoveryMs.length/1000:null};}
const stages=['Detected','Approved','Quarantined','Drained','Repaired','Validated'];
export function hardwareAction(previous,{host,action,tenant='alpha',fault='Thermal fault'},now=Date.now()){
 const s=structuredClone(previous);const h=s.hosts.find(x=>x.id===host);if(!h)throw Error('Unknown simulated host');
 if(!['alpha','beta'].includes(tenant))throw Error('Choose a configured demo tenant');
 let message='';
 if(action==='validate'){if(h.state!=='Discovered')throw Error('Only discovered hosts can be validated');h.state='Available';message='Inventory and firmware checks passed (simulated)';}
 else if(action==='allocate'){if(h.state!=='Available'||h.tenant||h.incident)throw Error('Host is not available for allocation');h.tenant=tenant;h.state='Allocated';s.allocations++;message='Assigned exclusively to tenant '+tenant;}
 else if(action==='release'){if(!h.tenant||h.incident)throw Error('Resolve the incident before reclamation');h.tenant=null;h.state='Available';s.reclaims++;message='Tenant removed; sanitization and capacity return simulated';}
 else if(action==='fault'){if(!['Available','Allocated'].includes(h.state)||h.incident)throw Error('Host cannot accept another fault');if(!['Thermal fault','NIC failure','GPU health fault'].includes(fault))throw Error('Unsupported simulated fault');h.incident={fault,stage:'Detected',startedAt:now};h.state='Degraded';message=fault+' injected; remediation requires demo approval';}
 else if(action==='recover'){
  if(!h.incident)throw Error('No active incident');const index=stages.indexOf(h.incident.stage);
  if(index===stages.length-1){s.recoveryMs.push(Math.max(0,now-h.incident.startedAt));s.recoveryMs=s.recoveryMs.slice(-100);s.recoveries++;h.incident=null;h.state=h.tenant?'Allocated':'Available';message='Health revalidated; host returned to its prior allocation';}
  else{h.incident.stage=stages[index+1];h.state=index>=1?'Quarantined':'Degraded';message='Remediation '+h.incident.stage.toLowerCase()+' (simulated); tenant reservation retained';}
 }else throw Error('Unknown simulated operation');
 s.events.push({time:now,host,action,message,actor:action==='recover'?'Demo operator':'Demo user',source:'Simulated workflow'});s.events=s.events.slice(-200);
 s.samples.push({time:now,...hardwareMetrics(s)});s.samples=s.samples.slice(-120);return s;
}
