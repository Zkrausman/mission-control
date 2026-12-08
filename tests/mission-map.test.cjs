const test=require("node:test"),assert=require("node:assert/strict");
const {build,PAGE_SIZE,MILESTONES_PER_PROJECT}=require("../internal/dashboard/static/mission-map.js");
test("draws only declared prerequisite edges between visible milestones",()=>{
 const snapshot={projects:[{id:"p",name:"P"},{id:"q",name:"Q"}],milestones:[
  {id:"m1",project_id:"p"},{id:"m2",project_id:"q",depends_on:["m1"]},{id:"m3",project_id:"q"}
 ],evidence:[{id:"old",project_id:"p",status:"passed",observed_at:"2020-01-01T00:00:00Z"}]};
 const model=build(snapshot,{old:{current_status:"unknown",relation:"historical"}});
 assert.deepEqual(model.edges,[{from:"m1",to:"m2"}]);
 assert.equal(model.lanes[0].currentStatus,"unknown");
 assert.equal(model.lanes[1].evidence,null);
});
test("bounds visible nodes, pages and reports hidden declared edges",()=>{
 const projects=Array.from({length:PAGE_SIZE+1},(_,i)=>({id:"p"+i}));
 const milestones=Array.from({length:MILESTONES_PER_PROJECT+1},(_,i)=>({id:"m"+i,project_id:"p0",depends_on:i?["m"+(i-1)]:[]}));
 const snapshot={projects,milestones};
 const first=build(snapshot,{},-1),last=build(snapshot,{},999);
 assert.equal(first.lanes.length,PAGE_SIZE);
 assert.equal(first.lanes[0].milestones.length,MILESTONES_PER_PROJECT);
 assert.equal(first.lanes[0].milestoneTotal,MILESTONES_PER_PROJECT+1);
 assert.equal(first.declaredEdges,MILESTONES_PER_PROJECT);
 assert.equal(first.edges.length,MILESTONES_PER_PROJECT-1);
 assert.equal(last.page,1);assert.equal(last.lanes.length,1);
});

test("all undated evidence is labelled undated rather than latest",()=>{
 const snapshot={projects:[{id:"a"}],evidence:[{id:"z",project_id:"a"},{id:"a",project_id:"a"}]};
 const model=build(snapshot,{});
 assert.equal(model.lanes[0].evidenceLabel,"UNDATED CI / TEST");
 assert.equal(model.lanes[0].undatedEvidence,2);
 snapshot.evidence[0].observed_at="2026-12-08T10:00:00Z";
 const lane=build(snapshot,{}).lanes[0];
 assert.equal(lane.evidenceLabel,"LATEST DATED CI / TEST");
 assert.equal(lane.evidence.id,"z");
});
