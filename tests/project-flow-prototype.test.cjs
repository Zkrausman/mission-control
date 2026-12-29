const {test}=require("node:test"),assert=require("node:assert/strict");
const fs=require("node:fs"),vm=require("node:vm");
const projectionApi=require("../docs/prototypes/project-flow-projection.js");
const {validateProjection,adaptProjection}=projectionApi;

const page=fs.readFileSync(require.resolve("../docs/prototypes/project-flow.html"),"utf8");
const projectionBlock=page.match(/<script type="application\/json" id="projection-fixture">([\s\S]*?)<\/script>/);
assert.ok(projectionBlock,"prototype embeds an inspectable synthetic projection");
const projection=JSON.parse(projectionBlock[1]);
const validation=validateProjection(projection),adapted=adaptProjection(projection);
assert.equal(validation.valid,true,validation.errors.join("; "));
assert.equal(adapted.valid,true,adapted.errors.join("; "));
const fixture=adapted.view;

test("synthetic projection maps all evidence and gate cases without inference",()=>{
 assert.equal(fixture.project.name,"Example Project");
 assert.equal(fixture.project.currentStage,"verification");
 assert.equal(fixture.projectionAsOf,projection.as_of);
 assert.deepEqual(fixture.project.reconciliation,{timezone:"UTC",times:["09:00","15:00"]});
 assert.deepEqual(fixture.project.resourceSummary,{maxParallelWork:1,paidSpendState:"not_authorized"});
 assert.equal(fixture.stages.length,5);
 assert.equal(fixture.cases.length,5);
 assert.deepEqual([...new Set(fixture.cases.map(item=>item.evidence_state))].sort(),["fresh","stale","unavailable","unknown"]);
 const ci=fixture.cases.find(item=>item.id==="FLOW-101");
 assert.equal(ci.observed,"CI result · green");assert.equal(ci.desired,"CI result · green");assert.equal(ci.gates[0].status,"pending");
 const mismatch=fixture.cases.find(item=>item.id==="FLOW-103");
 assert.notEqual(mismatch.observed,mismatch.desired);assert.equal(mismatch.evidence_state,"stale");assert.equal(mismatch.gates[0].status,"held");
 const blocked=fixture.cases.find(item=>item.id==="FLOW-102");
 assert.equal(blocked.evidence_state,"unknown");assert.equal(blocked.gates[0].status,"blocked");
 const assignment=fixture.cases.find(item=>item.id==="FLOW-105");
 assert.equal(assignment.assignment.state,"assigned");assert.equal(assignment.work_start.state,"unknown");
 assert.ok(fixture.stages.every(stage=>stage.artifacts===null));
 assert.ok(fixture.stages.every(stage=>!Object.hasOwn(stage.evidence,"observed_at")));
 assert.equal(fixture.stages[0].evidence.age,"Item timestamp not supplied");
});

test("projection validation rejects unknown versions and extra fields at every level",()=>{
 const clone=()=>JSON.parse(JSON.stringify(projection));
 const unknownVersion=clone();unknownVersion.projection_version="2.0";
 assert.equal(validateProjection(unknownVersion).valid,false);
 const injectUnknown=[
  [value=>{value.private_endpoint="root-secret"},"private_endpoint"],
  [value=>{value.projects[0].private_owner="nested-secret"},"private_owner"],
  [value=>{value.projects[0].reconciliation.private_timezone="nested-secret"},"private_timezone"],
  [value=>{value.projects[0].resource_summary.private_budget="nested-secret"},"private_budget"],
  [value=>{value.projects[0].work_items[0].private_actor="nested-secret"},"private_actor"],
  [value=>{value.projects[0].work_items[0].approval_gate_states[0].private_decider="nested-secret"},"private_decider"],
  [value=>{value.projects[0].work_items[0].outcome_check.credentials="nested-secret"},"credentials"],
  [value=>{value.projects[0].work_items[0].assignment.token="nested-secret"},"token"],
  [value=>{value.projects[0].work_items[0].work_start.worker_pid="nested-secret"},"worker_pid"]
 ];
 for(const [inject,field] of injectUnknown){
  const candidate=clone();inject(candidate);
  const result=validateProjection(candidate);
  assert.equal(result.valid,false,field);
  assert.ok(result.errors.some(error=>error.includes(field)),field);
  assert.ok(result.errors.every(error=>!error.includes("nested-secret")&&!error.includes("root-secret")),field);
 }
});

test("projection validator enforces required fields, enums, and assignment/start separation",()=>{
 const clone=()=>JSON.parse(JSON.stringify(projection));
 const missingRole=clone();delete missingRole.projects[0].work_items[0].assignment.role;
 assert.equal(validateProjection(missingRole).valid,false);
 const optionalRole=clone();optionalRole.projects[0].work_items[0].assignment={state:"unassigned",role:"reviewer"};
 assert.equal(validateProjection(optionalRole).valid,true);
 const optionalRoleView=adaptProjection(optionalRole).view;
 assert.equal(optionalRoleView.cases[0].assignment.role,"reviewer");
 assert.equal(optionalRoleView.stages[0].role,"reviewer");
 const badEvidence=clone();badEvidence.projects[0].work_items[0].outcome_check.evidence_state="recent";
 assert.equal(validateProjection(badEvidence).valid,false);
 const badTimestamp=clone();badTimestamp.as_of="tomorrow";
 assert.equal(validateProjection(badTimestamp).valid,false);
 const duplicatePrerequisite=clone();duplicatePrerequisite.projects[0].work_items[1].prerequisite_ids=["FLOW-101","FLOW-101"];
 assert.equal(validateProjection(duplicatePrerequisite).valid,false);
});

test("adapter preserves every project and does not silently select one",()=>{
 const multiple=JSON.parse(JSON.stringify(projection));
 const second=JSON.parse(JSON.stringify(multiple.projects[0]));
 second.project_key="another-demo";
 multiple.projects.push(second);
 const adaptedMultiple=adaptProjection(multiple);
 assert.equal(adaptedMultiple.valid,true);
 assert.equal(adaptedMultiple.views.length,2);
 assert.equal(adaptedMultiple.view,null);
});

test("prototype is read-only, accessible, responsive and isolated from live sources",()=>{
 assert.match(page,/SYNTHETIC EXAMPLE/);
 assert.match(page,/READ ONLY/);
 assert.match(page,/aria-labelledby=/);
 assert.match(page,/role="status"/);
 assert.match(page,/<script src="project-flow-projection\.js"><\/script>/);
 assert.match(page,/@media\(max-width:800px\)/);
 assert.match(page,/@media\(max-width:520px\)/);
 assert.match(page,/:focus-visible/);
 assert.match(page,/prefers-reduced-motion/);
 assert.match(page,/textContent\s*=/);
 assert.match(page,/createElement\(/);
 assert.doesNotMatch(page,/<button\b|<form\b|\bfetch\s*\(|XMLHttpRequest|\.innerHTML\s*=/i);
});

test("narrow layouts keep long supplied labels inside the flow cards",()=>{
 assert.match(page,/\.stage-head h3\{[^}]*overflow-wrap:anywhere/);
 assert.match(page,/\.pill,\.artifact\{[^}]*overflow-wrap:anywhere/);
 assert.match(page,/\.layout\{grid-template-columns:1fr\}/);
 const smallScreen=page.slice(page.indexOf("@media(max-width:520px)"),page.indexOf("@media(prefers-reduced-motion"));
 assert.match(smallScreen,/\.stage-head\{flex-direction:column/);
 assert.match(smallScreen,/\.stage-section\{grid-template-columns:1fr/);
 assert.match(smallScreen,/\.case-grid\{grid-template-columns:1fr/);
 assert.match(page,/@media\(max-width:1000px\)\{\.case-grid\{grid-template-columns:repeat\(2,minmax\(0,1fr\)\)\}\}/);
});

test("prototype text and state colors meet static contrast checks",()=>{
 const root=page.match(/:root\{([^}]+)\}/);
 assert.ok(root,"prototype declares a local color palette");
 const colors=Object.fromEntries([...root[1].matchAll(/--([\w-]+):(#[0-9a-f]{6})/gi)].map(([,name,value])=>[name,value]));
 const luminance=hex=>{
  const channels=hex.slice(1).match(/../g).map(value=>parseInt(value,16)/255).map(value=>value<=0.04045?value/12.92:((value+0.055)/1.055)**2.4);
  return 0.2126*channels[0]+0.7152*channels[1]+0.0722*channels[2];
 };
 const ratio=(foreground,background)=>{
  const values=[luminance(foreground),luminance(background)].sort((a,b)=>b-a);
  return (values[0]+0.05)/(values[1]+0.05);
 };
 const pairs=[
  [colors.text,colors.bg],[colors.muted,"#142334"],[colors.accent,"#102735"],
  [colors.green,"#183226"],[colors.amber,"#302718"],[colors.red,"#35232b"],
  [colors.blue,"#182b3d"],["#d3dbe6","#242c39"]
 ];
 for(const [foreground,background] of pairs)assert.ok(ratio(foreground,background)>=4.5,`${foreground} on ${background} meets 4.5:1`);
});

test("synthetic adapter renders distinct states and keeps as-of separate from item evidence",()=>{
 const script=page.match(/<script>([\s\S]*?)<\/script>/);
 assert.ok(script,"prototype has an inline renderer");
 const nodes=new Map();
 const makeNode=tag=>({tag,className:"",textContent:"",children:[],attributes:{},
  append(...items){this.children.push(...items)},
  setAttribute(name,value){this.attributes[name]=value}});
 const document={
  getElementById(id){
   if(id==="projection-fixture")return {textContent:projectionBlock[1]};
   if(!nodes.has(id))nodes.set(id,makeNode("div"));
   return nodes.get(id);
  },
  createElement:makeNode,
  createTextNode:textContent=>({textContent})
 };
 vm.runInNewContext(script[1],{document,JSON,Map,String,MissionControlProjection:projectionApi});
 const text=node=>String(node.textContent||"")+(node.children||[]).map(text).join("");
 assert.match(text(nodes.get("project-count")),/5 declared work items/);
 assert.match(nodes.get("projection-as-of").textContent,/Projection created ·/);
 assert.match(nodes.get("project-constraints").textContent,/Reconciliation · UTC · 09:00, 15:00/);
 assert.match(nodes.get("project-constraints").textContent,/Parallel work limit · 1/);
 assert.match(nodes.get("project-constraints").textContent,/Paid spend · Not authorized/);
 assert.match(text(nodes.get("stage-list")),/CI green; acceptance pending/);
 assert.match(text(nodes.get("stage-list")),/Artifact recordsNot included in the v1 projection/);
 const staleStage=nodes.get("stage-list").children.find(stage=>stage.attributes["data-work-item-id"]==="FLOW-103");
 assert.ok(staleStage,"stale synthetic item is rendered as a stage card");
 assert.match(text(staleStage),/Stale · last-known outcome/);
 assert.match(text(staleStage),/Projection as-of · 2026-12-10T12:00:00Z · item timestamp not supplied/);
 assert.match(text(staleStage),/Observed · Review outcome · draft/);
 assert.doesNotMatch(text(staleStage),/\bRunning\b|\bIn progress\b/i);
 assert.match(text(nodes.get("gate-list")),/Human acceptance · Pending/);
 assert.match(text(nodes.get("case-grid")),/Fresh · example/);
 assert.match(text(nodes.get("case-grid")),/Stale · example/);
 assert.match(text(nodes.get("case-grid")),/Unavailable · source did not respond/);
 assert.match(text(nodes.get("case-grid")),/Unknown · missing evidence/);
 assert.match(text(nodes.get("case-grid")),/Human review · Held · human pause/);
 assert.match(text(nodes.get("case-grid")),/Approval prerequisite · Blocked · unmet prerequisite/);
 assert.match(text(nodes.get("case-grid")),/Assignment is not proof of work started/);
 assert.equal(nodes.get("flow-status").textContent,"Synthetic projection displayed; no live source is connected.");
});
