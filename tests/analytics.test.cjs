const {test}=require("node:test");
const assert=require("node:assert/strict");
const M=require("../internal/dashboard/static/analytics.js");
test("analytics counts supplied dates, exact duration samples, and reported statuses",()=>{
 const snapshot={pull_requests:[
  {id:"1",project_id:"a",status:"merged",merged_at:"2026-12-08T00:20:00+01:00",review_requested_at:"2026-12-07T12:00:00Z",reviewed_at:"2026-12-07T14:00:00Z"},
  {id:"2",project_id:"a",status:"merged"},
  {id:"3",project_id:"b",status:"open",review_requested_at:"2026-12-07T10:00:00Z"}],
 evidence:[{project_id:"a",kind:"ci",status:"failed",queued_at:"2026-12-07T12:00:00Z",started_at:"2026-12-07T12:05:00Z",observed_at:"2026-12-07T13:00:00Z"},{project_id:"a",kind:"test",status:"passed"},{project_id:"b",kind:"ci",status:"pending",observed_at:"2026-12-08T00:00:00Z"}],
 tasks:[{id:"t",title:"Task",project_id:"a",history:["stalled","awaiting_owner","unknown","stalled","in_progress","stalled"].map(status=>({status}))}]};
 const a=M.build(snapshot,"a");
 assert.deepEqual(a.throughput,[{date:"2026-12-07",count:1}]);
 assert.equal(a.undatedMerged,1);assert.deepEqual(a.review,{count:1,value:7200000});assert.deepEqual(a.ci,{count:1,value:300000});
 assert.deepEqual(a.quality,[{date:"2026-12-07",counts:{failed:1}}]);assert.equal(a.undatedEvidence,1);assert.equal(a.blockers[0].count,2);
 assert.deepEqual(M.build(snapshot,"b").review,{count:0,value:null});
});
test("unknown inputs are not inferred as zero waits or recorded days",()=>{
 const a=M.build({});
 assert.equal(a.review.value,null);assert.equal(a.ci.value,null);assert.equal(a.historyCount,0);assert.deepEqual(a.throughput,[]);assert.deepEqual(a.quality,[]);
 assert.equal(M.duration("2026-12-08T12:00:00Z","2026-12-08T11:00:00Z"),null);
 assert.equal(M.episodes([{status:"stalled"},{status:"unknown"},{status:"awaiting_owner"}]),1);
});

test("legacy freshness remains consistent across snapshot surfaces as time advances",()=>{
 const {readFileSync}=require("node:fs"),{runInNewContext}=require("node:vm");
 const {freshness,snapshotAge}=require("../internal/dashboard/static/snapshot-age.js");
 const source=readFileSync("internal/dashboard/static/app.js","utf8");
 const start=source.indexOf("function updateSnapshotAge()"),end=source.indexOf("\nfunction statusClass(",start);
 assert.ok(start>=0&&end>start);
 let clock=Date.parse("2026-12-09T12:00:00Z");
 const snapshot={generated_at:"2026-12-08T12:00:00Z"};
 const nodes={"snapshot-label":{textContent:"Headroom normal"},"snapshot-dot":{className:"health-dot"}},context={Date:class extends Date{static now(){return clock}},freshness:timestamp=>freshness(timestamp,clock),snapshotFreshness:view=>snapshotAge(view,clock),state:{snapshot,view:{snapshot,stale:false,refresh_state:"ready"}},dashboardLocked:false,
  dateLabel:v=>v,$:id=>nodes[id]??={}};
 runInNewContext(source.slice(start,end),context);
 const evaluate=code=>runInNewContext(code,context);
 assert.equal(evaluate('freshness("2026-12-09T12:00:01Z").className'),"unknown");
 evaluate("updateSnapshotAge()");
 assert.equal(nodes["analytics-freshness"].textContent,"Fresh snapshot · supplied history");
 clock+=1;evaluate("updateSnapshotAge()");
 assert.equal(nodes["snapshot-label"].textContent,"Headroom normal");
 assert.equal(nodes["analytics-freshness"].textContent,"Stale snapshot · supplied history");
 assert.equal(nodes["fleet-freshness"].textContent,"Stale snapshot");
 assert.match(nodes["map-freshness"].textContent,/^Stale snapshot/);
 assert.equal(nodes["snapshot-dot"].className,"health-dot");
 snapshot.generated_at="2026-12-09T11:59:00Z";context.state.view.refresh_state="failed";
 evaluate("updateSnapshotAge()");assert.equal(nodes["fleet-freshness"].textContent,"Stale snapshot");
 context.state.view.refresh_state="ready";context.state.view.stale=true;
 evaluate("updateSnapshotAge()");assert.equal(nodes["fleet-freshness"].textContent,"Stale snapshot");
 snapshot.generated_at="2026-12-09T12:01:00Z";
 evaluate("updateSnapshotAge()");assert.equal(nodes["fleet-freshness"].textContent,"Snapshot age unknown");
 context.dashboardLocked=true;snapshot.generated_at="2026-12-08T10:00:00Z";
 evaluate("updateSnapshotAge()");assert.equal(nodes["fleet-freshness"].textContent,"Snapshot age unknown");
});
