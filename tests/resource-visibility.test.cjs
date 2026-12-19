const {test}=require("node:test"),assert=require("node:assert/strict");
const {byteLabel,capacity,memoryPressure,advisory}=require("../internal/dashboard/static/resource-visibility.js");
const GiB=2**30;
test("capacity renders measured bytes and distinguishes non-applicable versus missing",()=>{
 assert.equal(byteLabel(0),"0 B");
 assert.equal(byteLabel(null),"Unknown");
 assert.equal(byteLabel(Number.MAX_SAFE_INTEGER+1),"Unknown");
 const ram=capacity("ram",{state:"available",total_bytes:16*GiB,available_bytes:8*GiB,occupied_bytes:null,source:"Fixture"});
 assert.equal(ram.value,"8.00 GiB");assert.equal(ram.percent,50);assert.match(ram.detail,/50.0% available/);
 const swap=capacity("swap",{state:"available",total_bytes:4*GiB,available_bytes:GiB,occupied_bytes:3*GiB});
 assert.equal(swap.value,"3.00 GiB");assert.equal(swap.percent,75);
 assert.equal(capacity("swap",{state:"not_configured",total_bytes:0,occupied_bytes:0}).value,"Not configured");
 assert.equal(capacity("tmp",{state:"not_ram_backed"}).value,"Not RAM-backed");
 assert.equal(capacity("tmp",{state:"unbounded"}).value,"No bounded quota");
 assert.equal(capacity("tmp",{state:"available",total_bytes:100,available_bytes:40,occupied_bytes:80}).value,"Unknown");
 assert.equal(capacity("ram",{}).percent,null);
});
test("memory pressure treats measured zero as real and missing windows as unknown",()=>{
 const p=memoryPressure({some:{avg10:0},full:{avg10:0}});
 assert.equal(p.value,"0.00% some");assert.equal(p.detail,"0.00% full");
 assert.equal(memoryPressure({full:{avg10:2}}).value,"Some unknown");
 assert.equal(memoryPressure({}).detail,"Full unknown");
});
test("headroom warnings are never presented as current when sample is stale",()=>{
 const s={resources:{headroom:{state:"critical",reasons:["Fixture warning"]}}};
 assert.equal(advisory(s,"fresh").state,"critical");
 assert.equal(advisory(s,"stale").state,"unknown");
 assert.match(advisory(s,"stale").label,/Stale/);
 assert.equal(advisory({},"fresh").state,"unknown");
 assert.equal(advisory(s,"disabled").state,"unknown");
});

test("legacy resource freshness renders even when no pressure sample is available",()=>{
 const {readFileSync}=require("node:fs"),{runInNewContext}=require("node:vm");
 const script=readFileSync(require.resolve("../internal/dashboard/static/app.js"),"utf8");
 const start=script.indexOf("function updatePressureAge(){"),end=script.indexOf("\nfunction svgEl(",start);
 assert.ok(start>=0&&end>start);
 const nodes=new Map();
 const events=[];
 const $=id=>{if(!nodes.has(id))nodes.set(id,{replaceChildren(){},append(){}});return nodes.get(id)};
 const context={state:{snapshot:{}},lastPressureSample:null,pressureAge:()=>"unknown",$,
  MissionResources:{advisory},el:()=>({}),titleCase:s=>s,metricDate:()=>"",
  Event,window:{dispatchEvent:event=>events.push(event.type)}};
 runInNewContext(script.slice(start,end)+"\nupdatePressureAge();",context);
 assert.equal($("resource-freshness").textContent,"Sample unavailable");
 assert.match($("heavy-job-advice").textContent,/Unknown/);
 assert.deepEqual(events,["mission-pressure-updated"]);
});
