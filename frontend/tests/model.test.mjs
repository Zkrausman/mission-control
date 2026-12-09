import test from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {parseView,counts,freshness,filterEvidence,sourceLink,EMPTY_FILTERS} from "../src/model.ts";
const fixture=JSON.parse(readFileSync(new URL("../fixtures/synthetic-view.json",import.meta.url),"utf8"));
test("only supplied exact-head observations contribute passing or failed counts",()=>{
 const v=parseView(fixture);
 assert.equal(v.synthetic,true);
 assert.equal(v.projects.length,3);
 assert.equal(counts(v.evidence).passed,1);
 assert.equal(counts(v.evidence).failed,1);
 assert.equal(v.evidence.find(e=>e.id==="ci-old").relation,"historical");
 assert.equal(v.evidence.find(e=>e.id==="ci-old").current,"unknown");
 const mismatch=structuredClone(fixture);
 mismatch.revision_evidence["ci-old"]={relation:"current",current_status:"passed"};
 assert.equal(counts(parseView(mismatch).evidence).passed,1);
 mismatch.revision_evidence["ci-one"]={relation:"current",current_status:"failed"};
 assert.equal(parseView(mismatch).evidence[0].current,"unknown");
});
test("unknown/stale age and refresh failure remain distinct",()=>{
 const v=parseView(fixture),now=Date.parse("2026-12-08T09:00:00Z");
 assert.equal(freshness(v,now),"fresh");
 assert.equal(freshness({...v,refreshState:"failed"},now),"stale");
 assert.equal(freshness({...v,generatedAt:undefined,stale:true},now),"unknown");
 assert.equal(freshness(v,now+25*60*60*1000),"stale");
});
test("filters use current exact-head status and bounded supplied records",()=>{
 const v=parseView(fixture);
 assert.deepEqual(filterEvidence(v,{...EMPTY_FILTERS,status:"passed"}).map(e=>e.id),["ci-one"]);
 assert.deepEqual(filterEvidence(v,{...EMPTY_FILTERS,project:"beta",query:"accessibility"}).map(e=>e.id),["test-three"]);
 const invalid=structuredClone(fixture);invalid.snapshot.projects.push(invalid.snapshot.projects[0]);
 assert.throws(()=>parseView(invalid));
});
test("only existing official source page shapes are clickable",()=>{
 assert.equal(sourceLink("https://github.com/example/project/pull/1"),"https://github.com/example/project/pull/1");
 assert.equal(sourceLink("https://github.com/example/project/actions/runs/1"),"https://github.com/example/project/actions/runs/1");
 assert.equal(sourceLink("Synthetic reference"),undefined);
 assert.equal(sourceLink("https://example.com/example/project/pull/1"),undefined);
});
