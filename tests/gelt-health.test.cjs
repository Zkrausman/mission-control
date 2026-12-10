const test=require("node:test");
const assert=require("node:assert/strict");
const {readFileSync}=require("node:fs");
const {runInNewContext}=require("node:vm");
const {parse,freshness}=require("../internal/dashboard/static/gelt-health.js");
const extras=JSON.parse(readFileSync("frontend/fixtures/synthetic-extras.json","utf8"));
test("sanitized Gelt summary preserves provenance and measured zero",()=>{
 const view=parse(extras["/api/gelt-health"]);
 assert.equal(view.state,"ready");assert.equal(view.synthetic,true);assert.equal(view.journal.entries,0);assert.equal(view.journal.riskLimitExceeded,0);
 assert.equal(view.control.breaker,"clear");assert.equal(view.journal.observations,3);
});
test("control provenance explicitly identifies its caller-supplied origin",()=>{
 const base=extras["/api/gelt-health"],supplied=structuredClone(base);
 supplied.snapshot.provenance.control_source="caller_supplied_recorded_local_control";
 assert.doesNotThrow(()=>parse(supplied));
 const ambiguous=structuredClone(supplied);ambiguous.snapshot.provenance.control_source="recorded_local_control";
 assert.throws(()=>parse(ambiguous));
});
test("disabled, missing counts and zero remain distinct",()=>{
 assert.equal(parse({state:"disabled",read_at:"2026-12-09T10:00:00Z",freshness:"unknown",reason:"Gelt health input not configured"}).state,"disabled");
 const raw=structuredClone(extras["/api/gelt-health"]);raw.snapshot.journal.entries=null;raw.snapshot.journal.observations=null;
 assert.equal(parse(raw).journal.entries,null);assert.equal(parse(extras["/api/gelt-health"]).journal.entries,0);
});
test("unknown fields, private-shaped fields and unsupported status values fail closed",()=>{
 const base=extras["/api/gelt-health"];
 for(const mutate of [r=>r.snapshot.control.position="private sentinel",r=>r.snapshot.journal.pnl_usd=1,r=>r.snapshot.journal.raw_journal=[],r=>r.snapshot.control.breaker="start-trading",r=>r.snapshot.provenance.journal_source="unverified"]){
  const raw=structuredClone(base);mutate(raw);assert.throws(()=>parse(raw),error=>!error.message.includes("private sentinel"));
 }
});
test("inconsistent aggregates and future exports beyond the clock-skew bound fail closed",()=>{
 const base=extras["/api/gelt-health"];
 for(const mutate of [r=>r.snapshot.journal.risk_within_limits=4,r=>r.snapshot.journal.breaker_halted=1,r=>r.snapshot.journal.entries=1000001,r=>r.snapshot.control.state="unexpected"]){
  const raw=structuredClone(base);mutate(raw);assert.throws(()=>parse(raw));
 }
 const skewed=structuredClone(base);skewed.snapshot.generated_at=new Date(Date.parse(skewed.read_at)+60_000).toISOString();skewed.freshness="unknown";
 assert.doesNotThrow(()=>parse(skewed));
 assert.equal(freshness(parse(skewed),0),"unknown");
 const excessive=structuredClone(base);excessive.snapshot.generated_at=new Date(Date.parse(excessive.read_at)+6*60_000).toISOString();
 assert.throws(()=>parse(excessive));
 const unknown=structuredClone(base);unknown.snapshot.journal.risk_within_limits=null;unknown.snapshot.journal.risk_limit_exceeded=null;unknown.snapshot.journal.risk_unavailable=null;
 assert.equal(parse(unknown).journal.riskWithinLimits,null);
});
test("freshness expires and static dashboard uses safe DOM writes with lifecycle clearing",()=>{
 const view=parse(extras["/api/gelt-health"]);assert.equal(freshness(view,0),"fresh");assert.equal(freshness(view,25*60*60*1000),"stale");
 const script=readFileSync("internal/dashboard/static/gelt-health-panel.js","utf8");
 assert.match(script,/textContent/);assert.match(script,/cache:"no-store"/);assert.match(script,/pagehide/);assert.match(script,/visibilitychange/);assert.match(script,/offline/);
 assert.match(script,/caller supplied recorded local control/);
 assert.doesNotMatch(script,/innerHTML|localStorage|sessionStorage/);
 const html=readFileSync("internal/dashboard/static/index.html","utf8");assert.match(html,/id="gelt-health"/);assert.match(html,/gelt-health-panel\.js/);
});
test("invalid UTF-8 cancels the unread bounded Gelt summary body",async()=>{
 const script=readFileSync("internal/dashboard/static/gelt-health-panel.js","utf8"),start=script.indexOf("async function body("),end=script.indexOf("\n function addRows(",start);
 assert.ok(start>=0&&end>start);
 const context={TextDecoder};runInNewContext(script.slice(start,end)+"\nthis.readBody=body;",context);
 let cancelled=0;const stream=new ReadableStream({start(controller){controller.enqueue(new Uint8Array([0xc3,0x28]))},cancel(){cancelled++}});
 await assert.rejects(context.readBody({body:stream},{aborted:false}));
 assert.equal(cancelled,1);
});
