export const regions=['all','us-west','us-east'];
export const ranges=['15m','1h','24h'];
export function selectScope(snapshot,region='all'){
 if(!regions.includes(region))throw new Error('Unknown region');
 const match=x=>region==='all'||x.region===region;
 return {...snapshot,nodes:snapshot.nodes.filter(match),resources:snapshot.resources.filter(match),workflows:snapshot.workflows.filter(match),events:snapshot.events.filter(match)};
}
export function summarize(scope){
 const sum=k=>scope.nodes.reduce((n,x)=>n+x[k],0);
 return {nodes:scope.nodes.length,ready:scope.nodes.filter(n=>n.status==='Ready').length,gpus:sum('gpuCount'),cpuCapacity:sum('cpuCapacity'),cpuUsed:sum('cpuUsed'),memoryCapacity:sum('memoryCapacityGiB'),memoryUsed:sum('memoryUsedGiB'),workloads:scope.resources.length,running:scope.resources.filter(r=>r.state==='Running').length,active:scope.workflows.filter(w=>w.state==='Running'||w.state==='Awaiting approval').length};
}
export function createSimulation(spec,index){
 if(!/^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/.test(spec.name)||!['container','vm'].includes(spec.kind)||!['us-west','us-east'].includes(spec.region)||!Number.isInteger(spec.cpu)||spec.cpu<1||spec.cpu>64||!Number.isInteger(spec.memoryGiB)||spec.memoryGiB<1||spec.memoryGiB>512||!Number.isInteger(spec.ttlMinutes)||spec.ttlMinutes<5||spec.ttlMinutes>1440)throw new Error('Request values are outside the supported range.');
 return {id:`browser-${index}`,spec:{...spec},state:'PendingApproval',simulated:true,steps:['Validate request','Reserve demo capacity','Simulate provider creation','Simulate readiness observation'].map(name=>({name,state:'Pending'}))};
}
export function transition(request,action){
 const result=structuredClone(request);
 if(action==='approve'&&result.state==='PendingApproval')result.state='Provisioning';
 else if(action==='advance'&&result.state==='Provisioning'){
  const next=result.steps.find(step=>step.state!=='Completed');if(next)next.state='Completed';
  if(result.steps.every(step=>step.state==='Completed'))result.state='Ready';
 }else if(!(action==='advance'&&result.state==='Ready')&&!(action==='approve'&&['Provisioning','Ready'].includes(result.state)))throw new Error('Approve the request before advancing its simulation.');
 return result;
}

// Private VM demos use HTTP; getRandomValues works without a secure context.
export function createIdempotencyKey(random=globalThis.crypto){
 if(!random?.getRandomValues)throw new Error('This browser does not provide secure random values.');
 const bytes=random.getRandomValues(new Uint8Array(16));
 return 'request-'+Array.from(bytes,value=>value.toString(16).padStart(2,'0')).join('');
}
