const {test}=require("node:test"),assert=require("node:assert/strict");
const fs=require("node:fs"),vm=require("node:vm");
const {shouldLockDashboardOnMetricsFailure}=require("../internal/dashboard/static/connectivity.js");
const {advisory}=require("../internal/dashboard/static/resource-visibility.js");

function definition(source,startMarker,endMarker){
 const start=source.indexOf(startMarker),end=source.indexOf(endMarker,start);
 assert.ok(start>=0&&end>start,`definition markers exist: ${startMarker}`);
 return source.slice(start,end);
}

function metricFixture(){
 const source=fs.readFileSync(require.resolve("../internal/dashboard/static/app.js"),"utf8");
 const node=()=>({textContent:"",className:"",disabled:false,hidden:false,children:[],
  append(...items){this.children.push(...items)},replaceChildren(...items){this.children=[...items]},
  setAttribute(){}});
 const nodes=new Map();
 const $=id=>{if(!nodes.has(id))nodes.set(id,node());return nodes.get(id)};
 let clock=1_000_000;
 class ClockDate extends Date{static now(){return clock}}
 const responses=[{error:new DOMException("deadline","AbortError")}];
 const context={
  Date:ClockDate,DOMException,Number,Math,Intl,
  state:{snapshot:{}},dashboardEpoch:0,dashboardLocked:false,
  navigator:{onLine:true},
  connection:{readJSON:async()=>{const next=responses.shift();if(next?.error)throw next.error;return next?.sample}},
  shouldLockDashboardOnMetricsFailure,
  $,
  el:(tag,className="",textContent="")=>Object.assign(node(),{tag,className,textContent}),
  titleCase:value=>value[0].toUpperCase()+value.slice(1),metricDate:()=>"fixture time",
  trendGraph:()=>node(),
  MissionResources:{advisory},
  renderCapacityCards:sample=>{context.capacitySamples.push(sample)},capacitySamples:[],
  setTimeout:()=>1,
  lockDashboard:()=>{context.dashboardLocked=true;context.lockCount++},lockCount:0,
  setCurrentTime:value=>{clock=value},
  makeSample:observedAt=>({enabled:true,observed_at:new Date(observedAt).toISOString(),
   cpu:{percent:4},gpu:{percent:2},disk:{percent:8},pressure:{}})
 };
 context.connection.shouldLockDashboardOnMetricsFailure=shouldLockDashboardOnMetricsFailure;
 const sourceParts=[
  "let lastPressureSample=null,pressureRequestFailed=false,metricsLoading=false;",
  definition(source,"function pressureAge(sample){","\nfunction updatePressureAge()"),
  definition(source,"function updatePressureAge(){","\nfunction svgEl("),
  definition(source,"function renderPressure(sample){","\n$(\"pressure-refresh\")"),
  definition(source,"async function loadMetrics(initial=false) {","\n$(\"metrics-refresh\")"),
  "this.updatePressureAge=updatePressureAge;"
 ];
 vm.runInNewContext(sourceParts.join("\n"),context);
 return {context,$,setResponses(...items){responses.push(...items)},setCurrentTime:value=>context.setCurrentTime(value)};
}

test("metrics timeout stays panel-local, freshness changes, and a later sample recovers",async()=>{
 const h=metricFixture(),{context,$}=h;
 const firstTime=1_000_000;
 h.setResponses({sample:context.makeSample(firstTime)},{sample:context.makeSample(firstTime+20_000)});

 await vm.runInNewContext("loadMetrics(false)",context);
 assert.equal(context.dashboardLocked,false);
 assert.equal(context.lockCount,0);
 assert.equal($("metrics-state").textContent,"Local metrics unavailable; no previous readings are displayed.");
 assert.equal($("pressure-cards").children.length,0);
 assert.equal($("stall-trends").children.length,0);
 assert.equal($("paging-deltas").children.length,0);
 assert.equal($("paging-source").textContent,"Unknown source");
 assert.equal($("metrics-refresh").disabled,false);
 assert.equal($("pressure-refresh").disabled,false);
 assert.equal($("pressure-freshness").textContent,"Sample freshness unknown");
 assert.equal($("resource-freshness").textContent,"Sample unavailable");
 assert.match($("heavy-job-advice").textContent,/Unknown/);
 assert.equal(context.capacitySamples[0],null);

 h.setCurrentTime(firstTime);
 await vm.runInNewContext("loadMetrics(false)",context);
 assert.equal($("metrics-state").textContent,"Local OS sample · fixture time · no process data");
 assert.equal($("pressure-cards").children.length,3);
 assert.equal($("stall-trends").children.length,3);
 assert.equal($("paging-deltas").children.length,3);
 assert.match($("pressure-freshness").textContent,/Fresh local sample/);
 assert.match($("resource-freshness").textContent,/Fresh sample/);
 assert.equal(vm.runInNewContext("pressureRequestFailed",context),false);

 h.setCurrentTime(firstTime+20_000);
 vm.runInNewContext("updatePressureAge()",context);
 assert.match($("pressure-freshness").textContent,/Stale local sample/);
 assert.match($("resource-freshness").textContent,/Stale sample/);
 assert.match($("resource-advice").textContent,/Stale/);
 assert.match($("heavy-job-advice").textContent,/Unknown/);

 await vm.runInNewContext("loadMetrics(false)",context);
 assert.match($("pressure-freshness").textContent,/Fresh local sample/);
 assert.match($("resource-freshness").textContent,/Fresh sample/);
 assert.equal(vm.runInNewContext("pressureRequestFailed",context),false);
});
