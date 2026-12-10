const test=require("node:test");
const assert=require("node:assert/strict");
const {readFileSync}=require("node:fs");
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
test("inconsistent aggregates, unavailable values, and future exports fail closed",()=>{
 const base=extras["/api/gelt-health"];
 for(const mutate of [r=>r.snapshot.journal.risk_within_limits=4,r=>r.snapshot.journal.breaker_halted=1,r=>r.snapshot.journal.entries=1000001,r=>r.snapshot.generated_at="2026-12-09T10:01:00Z",r=>r.snapshot.control.state="unexpected"]){
  const raw=structuredClone(base);mutate(raw);assert.throws(()=>parse(raw));
 }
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
