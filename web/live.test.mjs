import test from 'node:test';
import assert from 'node:assert/strict';
import {appendSample,p95Label,renderLive} from './live.mjs';
const metric=(time,requests,startedAt='2026-12-06T00:00:00Z')=>({observedAt:time,traffic:{startedAt,requests,errors:0}});
test('rates use actual elapsed time and restart clears old series',()=>{
 let samples=appendSample([],metric('2026-12-06T00:00:00Z',10));
 assert.equal(samples[0].rate,null);
 samples=appendSample(samples,metric('2026-12-06T00:00:05Z',20));assert.equal(samples[1].rate,2);
 samples=appendSample(samples,metric('2026-12-06T00:00:10Z',1,'2026-12-06T00:00:09Z'));assert.equal(samples.length,1);assert.equal(samples[0].rate,null);
});
test('empty distributions have no invented percentile',()=>{
 assert.equal(p95Label({count:0}),'No completed samples');assert.equal(p95Label({count:4,p95UpperSeconds:.05},'ms'),'≤ 50 ms');
});
test('live rendering escapes API data and does not invent GPU telemetry',()=>{
 const html=renderLive({page:'infrastructure',metric:{namespace:'test',environments:{reserved:{cpu:1,memoryGiB:1,environments:1},states:{},timeToReady:{count:0}}},requests:[{id:'<unsafe>',spec:{name:'<script>alert(1)</script>',cpu:1,memoryGiB:1},state:'Ready',expiresAt:'2026-12-06T00:00:00Z'}],providers:[],samples:[]});
 assert.ok(html.includes('&lt;script&gt;'));assert.ok(!html.includes('<script>'));assert.ok(!html.includes('GPU utilization'));
});
