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

test("narrow layouts keep long supplied labels inside the flow cards",()=>{
 assert.match(page,/\.stage-head h3\{[^}]*overflow-wrap:anywhere/);
 assert.match(page,/\.pill,\.artifact\{[^}]*overflow-wrap:anywhere/);
 assert.match(page,/\.layout\{grid-template-columns:1fr\}/);
 const smallScreen=page.slice(page.indexOf("@media(max-width:520px)"),page.indexOf("@media(prefers-reduced-motion"));
 assert.match(smallScreen,/\.stage-head\{flex-direction:column/);
 assert.match(smallScreen,/\.stage-section\{grid-template-columns:1fr/);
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
