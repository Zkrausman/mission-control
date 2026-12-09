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
