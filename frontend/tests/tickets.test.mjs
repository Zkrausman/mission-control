import test from "node:test";
import assert from "node:assert/strict";
import {parseView} from "../src/model.ts";
import {sequence} from "../../internal/dashboard/static/tickets.js";
import {flow} from "../../internal/dashboard/static/vendor/pele-flow.js";

const at="2026-12-18T12:00:00Z",now=Date.parse(at);
const ticket=(n,...deps)=>({id:"FLEET-"+n,title:"Ticket "+n,status:"Ready for Dev",labels:[],parentId:"",blockedBy:deps.map(d=>"FLEET-"+d)});
const tickets=[ticket(515,513),ticket(513),ticket(467,487,496,489),ticket(496),ticket(489),ticket(487),
 {...ticket(500),labels:["Needs-Human"]},{...ticket(510),status:"Needs Human"}];
function fixture(records=tickets){
 return parseView({version:"1",stale:false,refresh_state:"ready",snapshot:{version:"1",generated_at:at,linear:{observed_at:at,complete:true,tickets:records}}});
}
test("Pele renders deterministic blocker to dependent edges and owner gates",()=>{
 const m=sequence(fixture(),now);
 assert.equal(m.warning,"");
 assert.deepEqual(m.batch,["FLEET-487","FLEET-489","FLEET-496","FLEET-513"]);
 assert.equal(m.source,sequence(fixture([...tickets].reverse()),now).source);
 const svg=flow(m.source);
 assert.match(svg,/^<svg /);
 for(const edge of ["513_n515","487_n467","496_n467","489_n467"])assert.ok(svg.includes("L_n"+edge+"_"));
 assert.match(svg,/FLEET-500 Owner gate/);
 assert.match(svg,/FLEET-515 Waiting/);
 assert.match(svg,/FLEET-513 Unblocked/);
});
test("Herbert's batch requires Ready for Dev while graph and list retain all unblocked work",()=>{
 const records=["Ready for Dev","Backlog","In Review"].map((status,i)=>({...ticket(513+i),status}));
 const m=sequence(fixture(records),now);
 assert.equal(m.warning,"");
 assert.deepEqual(m.rows.map(t=>t.status),records.map(t=>t.status));
 assert.deepEqual(m.rows.map(t=>t.state),["Unblocked","Unblocked","Unblocked"]);
 const svg=flow(m.source);
 for(const t of records)assert.ok(svg.includes(t.id+" Unblocked"));
 assert.deepEqual(m.batch,["FLEET-513"]);
 assert.deepEqual(sequence(fixture(records.slice(1)),now).batch,[]);
 assert.deepEqual(sequence(fixture([{...ticket(1),status:"READY_for-dev"},{...ticket(2),status:"Todo"}]),now).batch,["FLEET-1"]);
});
test("untrusted titles cannot change Mermaid or SVG",()=>{
 const baseline=flow(sequence(fixture(),now).source);
 for(const title of ['"]\nclick n513 "javascript:alert(1)"','<script>alert(1)</script>',"<svg onload=alert(1)>","[x](data:text/html,bad)","%%{init: {}}%%","\n\t🪁"]){
  const svg=flow(sequence(fixture(tickets.map(t=>({...t,title}))),now).source);
  assert.equal(svg,baseline);
  assert.doesNotMatch(svg,/<(?:script|a|foreignObject|image)\b|\son\w+=|href=/i);
 }
});
test("missing edges are omitted, cycles and incomplete data suppress every candidate",()=>{
 const broken=sequence(fixture([...tickets,ticket(520,999)]),now);
 assert.match(broken.warning,/Unknown blocker/);
 assert.doesNotMatch(flow(broken.source),/999/);
 assert.match(flow(broken.source),/FLEET-520 Waiting/);
 assert.deepEqual(broken.batch,[]);
 for(const extra of [[ticket(1,2),ticket(2,1)],[ticket(1,1)],[{...ticket(1),blockedBy:null}],[{...ticket(1),labels:null}],[{...ticket(1),blockedBy:[""]}]]){
  const m=sequence(fixture([...tickets,...extra]),now);
  assert.ok(m.warning);assert.deepEqual(m.batch,[]);
 }
});
test("both clocks, source completeness and refresh state gate copy",()=>{
 const v=fixture();
 for(const change of [{linear:null},{linear:{...v.linear,complete:false}},{linear:{...v.linear,observed_at:"2026-02-31T12:00:00Z"}},{linear:{...v.linear,observed_at:"2026-12-16T12:00:00Z"}},{generatedAt:undefined},{refreshState:"failed"},{stale:true}]){
  const m=sequence({...v,...change},now);
  assert.ok(m.warning);assert.deepEqual(m.batch,[]);
 }
 assert.deepEqual(sequence(v,now+86400001).batch,[]);
});

test("reviewed Linear export renders all edges and disables stale batches",async()=>{
 const {readFile}=await import("node:fs/promises");
 const snapshot=JSON.parse(await readFile(new URL("../../fixtures/linear-fleet.json",import.meta.url),"utf8"));
 const view=parseView({version:"1",stale:false,refresh_state:"ready",snapshot});
 const model=sequence(view,now);
 const svg=flow(model.source);
 for(const edge of ["513_n515","487_n467","496_n467","489_n467"])assert.ok(svg.includes("L_n"+edge+"_"));
 assert.match(svg,/FLEET-500 Owner gate/);
 assert.doesNotMatch(svg,/FLEET-501/);
 assert.deepEqual(model.batch,["FLEET-487","FLEET-489","FLEET-496","FLEET-513"]);
 for(const linear_status of ["stale","unconfigured"]){
  const degraded=sequence({...view,linear:{...view.linear,linear_status}},now+60000);
  assert.match(degraded.warning,new RegExp("Linear "+linear_status));
  assert.equal(degraded.ageText,"1 min ago");
  assert.deepEqual(degraded.batch,[]);
  assert.equal(degraded.source,model.source);
 }
});
