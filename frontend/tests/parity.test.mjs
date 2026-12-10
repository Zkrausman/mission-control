import test from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {parseView} from "../src/model.ts";
import {attention,analytics,missionMap,timeline,fingerprint,normalizeFingerprints} from "../src/domain.ts";
import {parseCoordination,coordinationFreshness,leaseStatus,parseKnowledge,aggregateSearches,knowledgeFreshness,parseMetrics,measuredMemoryWarning} from "../src/extras.ts";
const fixture=JSON.parse(readFileSync(new URL("../fixtures/synthetic-view.json",import.meta.url)));
const extras=JSON.parse(readFileSync(new URL("../fixtures/synthetic-extras.json",import.meta.url)));
const now=Date.parse("2026-12-08T09:00:00Z");
test("attention separates exact-head failures, owner asks, review changes and stale observations",()=>{
 const v=parseView(fixture),rows=attention(v,now);
 assert.equal(rows.filter(r=>r.reason==="failed").length,1);
 assert.equal(rows.filter(r=>r.reason==="owner").length,2);
 assert.equal(rows.filter(r=>r.reason==="review").length,1);
 assert.ok(rows.some(r=>r.reason==="stale"&&r.title==="Previous revision checks"));
 assert.notEqual(rows.find(r=>r.reason==="failed").key,attention({...v,evidence:v.evidence.map(e=>e.id==="test-two"?{...e,observedAt:"2026-12-08T08:18:00Z"}:e)},now).find(r=>r.reason==="failed").key);
});
test("dependency map, lifecycle samples, history and timeline are supplied only",()=>{
 const v=parseView(fixture),map=missionMap(v,0),a=analytics(v),t=timeline(v);
 assert.deepEqual(map.edges,[{from:"milestone-1",to:"milestone-2"}]);
 assert.equal(a.review.value,30*60000);assert.equal(a.ci.value,4*60000);
 assert.equal(a.blockers[0].count,2);assert.equal(a.datedMerged,1);
 assert.equal(analytics(v,"gamma").review.value,null);
 assert.equal(t.filter(r=>r.type==="merge").length,1);
 assert.equal(t.filter(r=>r.type==="failure").length,1);
 assert.equal(t.filter(r=>r.type==="task").length,3);
});
test("coordination never releases an expired lease and detects stale reads",()=>{
 const v=parseCoordination(extras["/api/coordination"]);
 assert.equal(coordinationFreshness(v,0),"fresh");
 assert.match(leaseStatus(v,16*60000),/manual confirmation required/);
 assert.equal(coordinationFreshness(v,31000),"stale");
 assert.equal(parseCoordination({state:"disabled"}).state,"disabled");
 assert.throws(()=>parseCoordination({...extras["/api/coordination"],queue:[extras["/api/coordination"].active]}));
});
test("knowledge mode sums require coverage; explicit cross-provider groups are not inferred",()=>{
 const v=parseKnowledge(extras["/api/knowledge-usage"]),m=aggregateSearches(v.providers);
 assert.equal(m.find(r=>r.mode==="semantic").count,null);
 assert.equal(m.find(r=>r.mode==="other").count,0);
 assert.equal(v.cross.unique_decision_groups,28);
 const raw=structuredClone(extras["/api/knowledge-usage"]);delete raw.snapshot.reviewed_across_providers;
 assert.equal(parseKnowledge(raw).cross,undefined);
 assert.equal(knowledgeFreshness(v,25*3600000),"stale");
});
test("only fresh measured memory pressure produces a headroom warning",()=>{
 const m=parseMetrics({enabled:true,observed_at:"2026-12-08T09:00:00Z",pressure:{memory:{some:{avg10:22},full:{avg10:0}},paging:{}}});
 assert.equal(measuredMemoryWarning(m,now).severity,"error");
 assert.equal(measuredMemoryWarning(m,now+16000).severity,"info");
 assert.equal(measuredMemoryWarning(parseMetrics(extras["/api/system-metrics"]),now).severity,"info");
});
test("opaque fingerprint normalization never stores raw record identity",async()=>{
 const digest=await fingerprint("synthetic identity");
 assert.deepEqual(normalizeFingerprints([digest,digest,"synthetic identity"]),[digest]);
});
test("layout preferences persist only allowlisted display fields",async()=>{
 const {normalizeLayout}=await import("../src/preferences.ts");
 assert.deepEqual(normalizeLayout({dense:true,hidden:["map","analytics","map","private project"],query:"private search",name:"private name"}),{dense:true,hidden:["map","analytics"]});
 assert.deepEqual(normalizeLayout(null),{dense:false,hidden:[]});
});
test("provider observation age is independent of aggregate window and unknown remains unknown",async()=>{
 const {providerFreshness}=await import("../src/extras.ts");
 const v=parseKnowledge(extras["/api/knowledge-usage"]);
 assert.equal(providerFreshness(v,v.providers[0],0),"fresh");
 assert.equal(providerFreshness(v,v.providers[0],25*3600000),"stale");
 assert.equal(providerFreshness(v,v.providers[1],25*3600000),"unknown");
 assert.equal(providerFreshness(v,{...v.providers[0],observedAt:"2026-12-06T00:00:00Z"},0),"unknown");
});
test("resource history timings use actual lifecycle endpoints, not lease duration",async()=>{
 const {jobTiming}=await import("../src/extras.ts"),v=parseCoordination(extras["/api/coordination"]);
 const active=jobTiming(v.active),queued=jobTiming(v.queue[0]),history=jobTiming(v.history[0]);
 assert.equal(active.queueWait,5*60000);assert.equal(active.observedRun,null);assert.equal(queued.queueWait,null);
 assert.equal(history.queueWait,5*60000);assert.equal(history.observedRun,10*60000);assert.equal(history.observedLifecycle,20*60000);
});
test("saved views include attention and evidence filters, replace names and reject stale project IDs",async()=>{
 const {saveView,reconcileFilters,reconcileAttention,EMPTY_ATTENTION}=await import("../src/preferences.ts");
 const v=parseView(fixture),layout={dense:true,hidden:["map"]},filters={project:"alpha",status:"passed",query:"unit"},attention={...EMPTY_ATTENTION,project:"beta",reason:"review",include:true};
 let views=saveView([],{name:"  Example  ",filters,attention,layout});
 assert.deepEqual(views[0].attention,attention);assert.equal(views[0].name,"Example");
 views=saveView(views,{name:"Example",filters:{...filters,project:"removed"},attention:{...attention,project:"removed"},layout});
 assert.equal(views.length,1);assert.equal(reconcileFilters(views[0].filters,v).project,"");assert.equal(reconcileAttention(views[0].attention,v).project,"");
 for(let i=0;i<20;i++)views=saveView(views,{name:"View "+i,filters,attention,layout});
 assert.equal(views.length,10);
});
test("delivery evidence preserves actual counts, measured sample means, nulls and unknown denominators",async()=>{
 const {parseDelivery,deliveryFreshness,coverage,sampleMean}=await import("../src/delivery.ts"),v=parseDelivery(extras["/api/delivery-evidence"]);
 assert.equal(v.work.completed,7);assert.equal(sampleMean(v.work.elapsed),1080000);
 assert.equal(v.responses.receipt,0);assert.equal(v.tokens.total.total,null);assert.equal(v.tokens.total.samples,0);
 assert.equal(coverage(0,0).percentage,null);assert.equal(coverage(null,10).percentage,null);
 assert.equal(coverage(v.verification.repeat,v.verification.eligible).percentage,100*2/6);
 assert.equal(deliveryFreshness(v,0),"fresh");assert.equal(deliveryFreshness(v,25*3600000),"stale");
 assert.equal(parseDelivery({state:"disabled"}).state,"disabled");assert.equal(parseDelivery({state:"unavailable"}).work.observed,null);
});
test("delivery evidence rejects inconsistent and unsupported aggregates without exposing raw data",async()=>{
 const {parseDelivery}=await import("../src/delivery.ts");
 const mutate=fn=>{const r=structuredClone(extras["/api/delivery-evidence"]);fn(r.snapshot);return r};
 for(const fn of [r=>r.token_usage.total.total_tokens=1,r=>r.verification.unchanged_head_repeat_checks=7,r=>r.work.elapsed.total_ms=Number.MAX_SAFE_INTEGER,r=>r.work.observed_items=1,r=>r.window.start=r.window.end,r=>r.work.path="synthetic sentinel",r=>r.token_usage.input.total_tokens=-1]){
  assert.throws(()=>parseDelivery(mutate(fn)),error=>!error.message.includes("synthetic sentinel"));
 }
 const v=parseDelivery(mutate(r=>{r.window.start="2026-12-08T08:00:00.000000001Z";r.window.end="2026-12-08T08:00:00.000000002Z";r.work=null;r.verification=null;}));
 assert.equal(v.work.elapsed.total,null);
});
test("timeline groups actual instants by UTC date and preserves unknown",async()=>{
 const {groupTimeline}=await import("../src/domain.ts"),rows=timeline(parseView(fixture)),undated={...rows[0],key:"undated",at:undefined},offset={...rows[0],key:"offset",at:"2026-12-09T00:15:00+02:00"};
 const groups=groupTimeline([offset,...rows,undated]);
 assert.equal(groups[0].day,"2026-12-08");assert.equal(groups.at(-1).day,"unknown");assert.equal(groups.at(-1).events[0].key,"undated");
});

test("removed project filters reconcile to all projects while valid scope remains stable",async()=>{
 const {reconcileProjectFilter}=await import("../src/preferences.ts");
 const v=parseView(fixture),removed={...v,projects:v.projects.filter(p=>p.id!=="alpha")};
 for(const kind of ["evidence","reviews","tasks","milestones","decisions","pullRequests"])removed[kind]=v[kind].filter(r=>r.projectID!=="alpha");
 assert.equal(reconcileProjectFilter("alpha",v),"alpha");
 assert.equal(reconcileProjectFilter("alpha",removed),"");
 assert.equal(reconcileProjectFilter("beta",removed),"beta");
 assert.equal(reconcileProjectFilter("",removed),"");
 assert.equal(reconcileProjectFilter("alpha",{...v,projects:[]}),"");
 // Analytics uses the reconciled scope; an invisible removed selection
 // cannot silently make all existing project records appear absent.
 assert.deepEqual(analytics(removed,reconcileProjectFilter("alpha",removed)),analytics(removed,""));
});
