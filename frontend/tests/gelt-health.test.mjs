import test from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {parseGeltHealth,geltHealthFreshness} from "../src/geltHealth.ts";

const extras=JSON.parse(readFileSync(new URL("../fixtures/synthetic-extras.json",import.meta.url)));
const base=extras["/api/gelt-health"];

test("Gelt health parser preserves fixed provenance and measured zero",()=>{
 const view=parseGeltHealth(base);
 assert.equal(view.state,"ready");assert.equal(view.synthetic,true);assert.equal(view.journal?.entries,0);assert.equal(view.journal?.riskLimitExceeded,0);
 assert.equal(view.journal?.observations,3);assert.equal(view.control?.breaker,"clear");assert.equal(geltHealthFreshness(view,0),"fresh");
});

test("control provenance explicitly identifies its caller-supplied origin",()=>{
 const supplied=structuredClone(base);
 supplied.snapshot.provenance.control_source="caller_supplied_recorded_local_control";
 assert.doesNotThrow(()=>parseGeltHealth(supplied));
 const ambiguous=structuredClone(supplied);
 ambiguous.snapshot.provenance.control_source="recorded_local_control";
 assert.throws(()=>parseGeltHealth(ambiguous));
 const component=readFileSync(new URL("../src/GeltHealth.tsx",import.meta.url),"utf8");
 assert.match(component,/Caller-supplied recorded control/);
});

test("unknown counts remain distinct from zero and stale observations make the feed stale",()=>{
 const raw=structuredClone(base);raw.snapshot.journal.entries=null;
 const view=parseGeltHealth(raw);assert.equal(view.journal?.entries,null);assert.equal(parseGeltHealth(base).journal?.entries,0);
 assert.equal(geltHealthFreshness(view,25*60*60*1000),"stale");
 const old=structuredClone(base);old.snapshot.control.observed_at="2026-12-07T09:04:00Z";
 assert.equal(geltHealthFreshness(parseGeltHealth(old),0),"stale");
});

test("small future clock skew remains visible with unknown freshness",()=>{
 const skewed=structuredClone(base);skewed.snapshot.generated_at=new Date(Date.parse(skewed.read_at)+60_000).toISOString();skewed.freshness="unknown";
 const view=parseGeltHealth(skewed);assert.equal(geltHealthFreshness(view,0),"unknown");
 const excessive=structuredClone(base);excessive.snapshot.generated_at=new Date(Date.parse(excessive.read_at)+6*60_000).toISOString();
 assert.throws(()=>parseGeltHealth(excessive));
});

test("unsupported raw fields, status values, provenance and inconsistent totals fail closed",()=>{
 for(const mutate of [r=>r.snapshot.control.position="private sentinel",r=>r.snapshot.journal.pnl_usd=1,r=>r.snapshot.journal.raw_journal=[],r=>r.snapshot.control.breaker="start-trading",r=>r.snapshot.provenance.journal_source="unverified",r=>r.snapshot.journal.risk_within_limits=4]){
  const raw=structuredClone(base);mutate(raw);assert.throws(()=>parseGeltHealth(raw),error=>!error.message.includes("private sentinel"));
 }
 assert.equal(parseGeltHealth({state:"disabled",reason:"Gelt health input not configured"}).state,"disabled");
});
