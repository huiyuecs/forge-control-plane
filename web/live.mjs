// Rendering and sampling for measured live data. No synthetic history is mixed in.
export const escapeHTML=(value='')=>String(value).replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
const e=escapeHTML;
const number=v=>Number(v||0).toLocaleString('en-US',{maximumFractionDigits:2});
const badge=state=>`<span class="badge ${state==='Ready'?'good':['PendingApproval','Provisioning','Deleting'].includes(state)?'warning':''}">${e(state)}</span>`;
const panel=(title,body,note='')=>`<section class="panel live-panel"><div class="panel-heading"><h2>${e(title)}</h2></div>${body}${note?`<p class="chart-caption">${e(note)}</p>`:''}</section>`;
const card=(name,value,note)=>`<article class="kpi"><div class="kpi-label">${e(name)}</div><div class="kpi-value">${e(value)}</div><div class="kpi-note">${e(note)}</div></article>`;
export function appendSample(samples,metric){
 const time=Date.parse(metric.observedAt),last=samples.at(-1);
 if(!Number.isFinite(time)||last&&time<=last.time)return samples;
 const reset=!last||metric.traffic.startedAt!==last.startedAt;
 const elapsed=last?(time-last.time)/1000:0;
 const sample={time,startedAt:metric.traffic.startedAt,requests:metric.traffic.requests,errors:metric.traffic.errors,rate:!reset&&elapsed>0&&metric.traffic.requests>=last.requests?(metric.traffic.requests-last.requests)/elapsed:null,errorRate:!reset&&elapsed>0&&metric.traffic.errors>=last.errors?(metric.traffic.errors-last.errors)/elapsed:null};
 return [...(reset?[]:samples),sample].slice(-180);
}
export function p95Label(histogram,unit='s'){
 if(!histogram?.count)return 'No completed samples';
 return histogram.p95UpperSeconds==null?'Above histogram range':`≤ ${number(histogram.p95UpperSeconds*(unit==='ms'?1000:1))} ${unit}`;
}
function requestTable(requests){
 return panel('Tenant environments',requests.length?`<div class="table-wrap"><table><thead><tr><th>ENVIRONMENT</th><th>STATE</th><th>RESERVATION</th><th>LEASE EXPIRES</th><th>RETRIES</th></tr></thead><tbody>${requests.map(r=>`<tr><td><button class="row-name" data-request="${e(r.id)}">${e(r.spec.name)}<small>${e(r.id)}</small></button></td><td>${badge(r.state)}</td><td>${number(r.spec.cpu)} CPU · ${number(r.spec.memoryGiB)} GiB</td><td>${e(new Date(r.expiresAt).toLocaleString())}</td><td>${number(r.retryCount)}</td></tr>`).join('')}</tbody></table></div>`:'<p class="empty">No environment requests in this tenant. Create one to begin the approval and automatic provisioning workflow.</p>','Source: persisted WorkloadRequest records in the selected tenant namespace.');
}
function quotaPanel(metric){
 const m=metric.environments;
 return panel('Tenant quota and reservations',`<div class="capacity-content">${[['CPU',m.reserved.cpu,m.quota?.cpu,'vCPU'],['Memory',m.reserved.memoryGiB,m.quota?.memoryGiB,'GiB'],['Environments',m.reserved.environments,m.quota?.environments,'requests']].map(([name,value,limit,unit])=>`<div class="capacity-row"><div class="capacity-label"><span>${name}</span><strong>${number(value)}${limit?' / '+number(limit):''} ${unit}</strong></div>${limit?`<div class="progress"><i style="width:${Math.min(100,value/limit*100)}%"></i></div>`:''}</div>`).join('')}<p class="form-note">Pending approval and deletion reserve quota. Capacity is released only after owned resources disappear. These values are reservations, not CPU or memory utilization.</p></div>`);
}
function statusPanel(metric){
 const c=metric.controller;
 return panel('Background controller',c?`<div class="capacity-content"><div class="capacity-label"><span>Worker</span>${badge(c.running?'Ready':'Stopped')}</div><div class="capacity-label"><span>Last successful discovery</span><strong>${e(new Date(c.lastScan).toLocaleTimeString())}</strong></div><div class="capacity-label"><span>Discovery status</span>${badge(c.scanError?'Failed':'Ready')}</div><div class="capacity-label"><span>Attempts / failures</span><strong>${number(c.attempts)} / ${number(c.errors)}</strong></div><div class="capacity-label"><span>Immediate queue depth</span><strong>${number(c.queueDepth)}</strong></div><div class="capacity-label"><span>Mean attempt duration</span><strong>${c.attempts?number(c.durationSeconds/c.attempts*1000)+' ms':'No samples'}</strong></div></div>`:'<p class="empty">No autonomous controller is attached to this execution mode.</p>','Source: this process. Queue depth excludes delayed retries.');
}
function measuredChart(samples,key,title,unit){
 const data=samples.filter(x=>x[key]!=null);
 if(data.length<2)return panel(title,'<p class="empty">Collecting measured samples. The chart starts after two sampling intervals.</p>','No historical samples are fabricated. Keep this page connected.');
 const width=600,height=180,left=50,top=16,bottom=38,plotWidth=530,plotHeight=height-top-bottom,max=Math.max(1,...data.map(x=>x[key]));
 const start=data[0].time,end=data.at(-1).time;
 const points=data.map(x=>`${left+(x.time-start)/(end-start)*plotWidth},${top+plotHeight-x[key]/max*plotHeight}`).join(' ');
 return panel(title,`<svg class="chart" viewBox="0 0 ${width} ${height}" role="img" aria-label="${e(title)} measured in ${unit}"><title>${e(title)} · ${unit} · browser sampling window</title>${[0,.5,1].map(f=>`<line x1="${left}" x2="580" y1="${top+plotHeight-f*plotHeight}" y2="${top+plotHeight-f*plotHeight}" stroke="var(--line2)"/><text x="42" y="${top+plotHeight-f*plotHeight+4}" text-anchor="end">${number(max*f)}</text>`).join('')}<polyline points="${points}" fill="none" stroke="var(--accent)" stroke-width="2"/><text x="50" y="12">${e(unit)}</text><text x="50" y="165">${e(new Date(start).toLocaleTimeString())}</text><text x="580" y="165" text-anchor="end">${e(new Date(end).toLocaleTimeString())}</text></svg>`,'Source: measured handler counter deltas / actual elapsed seconds. Time: local browser time. Includes dashboard polling.');
}
function eventPanel(requests){
 const events=requests.flatMap(r=>(r.events||[]).map(ev=>({...ev,name:r.spec.name}))).sort((a,b)=>Date.parse(b.time)-Date.parse(a.time)).slice(0,20);
 return panel('Durable lifecycle audit',events.length?events.map(ev=>`<div class="event"><div><strong>${e(ev.name)} · ${e(ev.state)}</strong><p>${e(ev.message)} · Actor: ${e(ev.actor)}</p></div><time>${e(new Date(ev.time).toLocaleTimeString())}</time></div>`).join(''):'<p class="empty">State transitions will appear here after approval or cancellation.</p>','Source: persisted transition events; latest 20 shown. Up to 50 events retained per request.');
}
export function renderLive({page,metric,requests,session,samples,providers}){
 const env=metric.environments,c=env.states;
 const summary=`<div class="kpi-grid">${card('Ready environments',c.Ready,'Observed provider readiness')}${card('Awaiting approval',c.PendingApproval,'Reserved, not provisioned')}${card('Provisioning / deleting',c.Provisioning+c.Deleting,'Background coordination')}${card('Overdue cleanup',env.overdue,'Expired, not yet confirmed absent')}</div>`;
 if(page==='workflows')return summary+requestTable(requests)+eventPanel(requests);
 if(page==='infrastructure')return requestTable(requests)+`<div class="grid-even" style="margin-top:20px">${quotaPanel(metric)}${panel('Provider capabilities',providers.map(p=>`<div class="provider"><strong>${e(p.name)}</strong>${badge(p.status)}</div>`).join(''),'Runtime API / CRD availability. KubeVirt VM boot requires separate validation.')}</div>`;
 if(page==='tenants')return `<p class="notice">Authenticated as ${e(session?.name||'local-operator')} · ${e(session?.role||'local operator')} · namespace ${e(metric.namespace)}. Tenant members can request and cancel; administrator approval is required before provisioning.</p><div class="grid-even">${quotaPanel(metric)}${statusPanel(metric)}</div>${eventPanel(requests)}`;
 if(page==='observability')return `<p class="notice">${e(metric.source)}. HTTP and controller counters reset on process restart. Lifecycle metrics cover retained CRDs. p95 values are histogram bucket upper bounds. No GPU utilization is inferred.</p><div class="kpi-grid">${card('HTTP handler requests',number(metric.traffic.requests),'Since handler start')}${card('HTTP latency · p95',p95Label(metric.traffic.latency,'ms'),'Cumulative bucket upper bound')}${card('Create → Ready · p95',p95Label(env.timeToReady),'Includes approval wait')}${card('Controller failures',number(metric.controller?.errors),'Since worker start')}</div><div class="grid-even">${measuredChart(samples,'rate','API request throughput','requests/s')}${measuredChart(samples,'errorRate','API error response throughput','errors/s')}${statusPanel(metric)}${quotaPanel(metric)}</div>`;
 return summary+`<div class="grid-even">${quotaPanel(metric)}${statusPanel(metric)}</div><div style="margin-top:20px">${requestTable(requests)}</div><div class="grid-even" style="margin-top:20px">${measuredChart(samples,'rate','API request throughput','requests/s')}${eventPanel(requests)}</div>`;
}
