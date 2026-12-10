const {test}=require("node:test"),assert=require("node:assert/strict");
const fs=require("node:fs"),vm=require("node:vm");

const page=fs.readFileSync(require.resolve("../docs/prototypes/project-flow.html"),"utf8");
const fixtureBlock=page.match(/<script type="application\/json" id="flow-fixture">([\s\S]*?)<\/script>/);
assert.ok(fixtureBlock,"prototype embeds an inspectable synthetic fixture");
const fixture=JSON.parse(fixtureBlock[1]);

test("synthetic project flow declares roles, ordered prerequisites, artifacts and human gates",()=>{
 assert.equal(fixture.project.name,"Example Project");
 assert.ok(fixture.stages.length>=3);
 const ids=new Set(fixture.stages.map(stage=>stage.id));
 assert.equal(ids.size,fixture.stages.length);
 for(const stage of fixture.stages){
  assert.ok(stage.role);
  assert.ok(Array.isArray(stage.prerequisites));
  assert.ok(Array.isArray(stage.artifacts));
  for(const prerequisite of stage.prerequisites){assert.ok(ids.has(prerequisite));assert.notEqual(prerequisite,stage.id)}
  for(const artifact of stage.artifacts)assert.ok(["expected","supplied"].includes(artifact.state));
 }
 assert.deepEqual([...new Set(fixture.stages.map(stage=>stage.evidence.freshness))].sort(),["fresh","stale","unknown"]);
 assert.ok(fixture.stages.some(stage=>stage.gate?.state==="pending"));
 assert.ok(fixture.stages.some(stage=>stage.gate?.state==="not_ready"));
});

test("prototype is read-only, accessible, responsive and isolated from live sources",()=>{
 assert.match(page,/SYNTHETIC EXAMPLE/);
 assert.match(page,/READ ONLY/);
 assert.match(page,/aria-labelledby=/);
 assert.match(page,/role="status"/);
 assert.match(page,/@media\(max-width:800px\)/);
 assert.match(page,/@media\(max-width:520px\)/);
 assert.match(page,/:focus-visible/);
 assert.match(page,/prefers-reduced-motion/);
 assert.match(page,/textContent\s*=/);
 assert.match(page,/createElement\(/);
 assert.doesNotMatch(page,/<button\b|<form\b|\bfetch\s*\(|XMLHttpRequest|\.innerHTML\s*=/i);
});

test("synthetic renderer presents evidence states and review gates as text",()=>{
 const script=page.match(/<script>([\s\S]*?)<\/script>/);
 assert.ok(script,"prototype has an inline renderer");
 const nodes=new Map();
 const makeNode=tag=>({tag,className:"",textContent:"",children:[],attributes:{},
  append(...items){this.children.push(...items)},
  setAttribute(name,value){this.attributes[name]=value}});
 const document={
  getElementById(id){
   if(id==="flow-fixture")return {textContent:fixtureBlock[1]};
   if(!nodes.has(id))nodes.set(id,makeNode("div"));
   return nodes.get(id);
  },
  createElement:makeNode,
  createTextNode:textContent=>({textContent})
 };
 vm.runInNewContext(script[1],{document,JSON,Map,String});
 const text=node=>String(node.textContent||"")+(node.children||[]).map(text).join("");
 assert.match(text(nodes.get("project-count")),/4 declared stages/);
 assert.match(text(nodes.get("stage-list")),/Scope and ownership/);
 assert.match(text(nodes.get("stage-list")),/Human review · Pending/);
 assert.match(text(nodes.get("gate-list")),/Owner approval/);
 assert.match(text(nodes.get("evidence-list")),/Fresh · example/);
 assert.match(text(nodes.get("evidence-list")),/Stale · example/);
 assert.match(text(nodes.get("evidence-list")),/Unknown · no evidence/);
 assert.equal(nodes.get("flow-status").textContent,"Synthetic example displayed; no live source is connected.");
});
