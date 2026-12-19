"use strict";
const test=require("node:test");
const assert=require("node:assert/strict");
const M=require("../internal/dashboard/static/fleet-dashboard-model.js");
const Attention=require("../internal/dashboard/static/attention.js");
const now=Date.parse("2026-12-16T12:00:00Z");
const fresh="2026-12-16T11:30:00Z",old="2026-12-14T10:00:00Z";

test("data generation and read time remain independent across rereads and failures",()=>{
 const view={snapshot:{generated_at:"2026-12-08T23:48:46Z"},last_good_at:"2026-12-19T03:52:09Z",refresh_state:"ready"};
 const at=Date.parse(view.last_good_at);
 assert.deepEqual(M.dataTime(view,at),{generated:"2026-12-08T23:48:46Z",age:"stale",read:view.last_good_at,readLabel:"Last read"});
 const failed=M.dataTime({...view,refresh_state:"failed",last_attempt_at:"2026-12-19T04:00:00Z"},at);
 assert.equal(failed.generated,view.snapshot.generated_at);assert.equal(failed.readLabel,"Read failed");
 assert.equal(M.dataTime({...view,snapshot:{}},at).age,"unknown");
 assert.equal(M.dataTime({...view,snapshot:{generated_at:"2099-01-01T00:00:00Z"}},at).generated,null);
});

test("pins exact service names and leaves other projects separate",()=>{
 const p=[{id:"g",name:"example/Gelt"},{id:"m",name:"mission-control"},{id:"x",name:"Gelt Tools"}];
 const result=M.pinned(p);
 assert.deepEqual(result.cards.map(c=>c.project?.id||null),["g",null,"m",null]);
 assert.deepEqual(result.other.map(p=>p.id),["x"]);
});
test("CI requires fresh exact-head observations and uses the latest run per check",()=>{
 const s={projects:[{id:"g",head_sha:"1".repeat(40),observed_at:fresh}],evidence:[
  {id:"old",project_id:"g",kind:"ci",name:"Build",observed_at:"2026-12-16T10:00:00Z"},
  {id:"new",project_id:"g",kind:"ci",name:"Build",observed_at:fresh},
  {id:"other",project_id:"g",kind:"ci",name:"Other",observed_at:old}]};
 const rev={old:{relation:"current",current_status:"failed"},new:{relation:"current",current_status:"passed"},other:{relation:"historical",current_status:"unknown"}};
 assert.equal(M.ci(s,rev,"g",now).label,"Passing");
 s.evidence.push({id:"unknown",project_id:"g",kind:"ci",name:"Unidentified",observed_at:fresh});
 rev.unknown={relation:"unknown",current_status:"unknown"};
 assert.equal(M.ci(s,rev,"g",now).label,"Incomplete");
 s.evidence.pop();delete rev.unknown;
 s.evidence[2].observed_at=fresh;rev.other={relation:"current",current_status:"failed"};
 assert.equal(M.ci(s,rev,"g",now).label,"Failing");
 s.evidence[1].observed_at=old;s.evidence[0].observed_at=old;rev.other.relation="historical";
 assert.equal(M.ci(s,rev,"g",now).label,"Stale");
 assert.equal(M.ci(s,{},"g",now).label,"Unavailable");
 s.projects[0].observed_at=old;
 assert.equal(M.ci(s,rev,"g",now).label,"Stale");
 s.projects[0].observed_at="";
 assert.equal(M.ci(s,rev,"g",now).label,"Unavailable");
});
test("CI cannot pass when an exact-head workflow has an unorderable run",()=>{
 const pass={id:"pass",project_id:"g",kind:"ci",name:"Build",observed_at:fresh,unused:{anything:[1,null]}};
 const fail={id:"fail",project_id:"g",kind:"ci",name:"Build"};
 const revision={pass:{relation:"current",current_status:"passed"},fail:{relation:"current",current_status:"failed"}};
 const snapshot={projects:[{id:"g",head_sha:"1".repeat(40),observed_at:fresh}],evidence:[pass,fail]};
 for(const observed_at of [undefined,"not a timestamp","2099-01-01T00:00:00Z"]){
  fail.observed_at=observed_at;
  assert.equal(M.ci(snapshot,revision,"g",now).label,"Incomplete");
  snapshot.evidence.reverse();
  assert.equal(M.ci(snapshot,revision,"g",now).label,"Incomplete");
 }
 fail.observed_at="2026-12-16T10:00:00Z";
 assert.equal(M.ci(snapshot,revision,"g",now).label,"Passing");
 fail.name="Other";fail.observed_at=fresh;
 assert.equal(M.ci(snapshot,revision,"g",now).label,"Failing");
});
test("missing and stale work, pressure and dates never imply health",()=>{
 assert.equal(M.work({tasks:[{project_id:"g",status:"in_progress",updated_at:old}]},"g",now).label,"Stale work");
 assert.equal(M.work({tasks:[{project_id:"g",status:"in_progress"}]},"g",now).label,"Status unavailable");
 const view={snapshot:{generated_at:fresh},refresh_state:"ready",stale:false};
 assert.equal(M.health(view,null,now).value,"Unknown");
 const sample={enabled:true,observed_at:fresh,resources:{headroom:{state:"observed_headroom"}}};
 assert.equal(M.health(view,sample,now).value,"Unknown");
 sample.observed_at="2026-12-16T11:59:55Z";
 assert.equal(M.health(view,sample,now).value,"Normal");
 assert.equal(M.health({...view,stale:true},sample,now).value,"Stale");
 assert.equal(M.health({...view,refresh_state:"failed"},sample,now).tone,"bad");
 assert.equal(M.health({...view,stale:true,snapshot:{}},sample,now).value,"Unknown");
 assert.equal(M.age("2026-12-17T12:00:00Z",now),"unknown");
});
test("friction counts only complete unfiltered first pages as exact",()=>{
 assert.equal(M.friction(null).label,"Unavailable");
 assert.equal(M.friction({state:"partial",count:0,complete:false}).label,"Incomplete");
 assert.equal(M.friction({state:"unavailable",count:0}).count,null);
 assert.equal(M.friction({state:"ready",count:100,hasMore:true,complete:false}).label,"100+");
 assert.equal(M.friction({state:"empty",count:0,complete:true}).label,"0");
 assert.equal(M.friction({state:"partial",count:2,complete:false}).label,"2+");
});
test("activity uses source times, excludes undated and ignores unused fields",()=>{
 const s={pull_requests:[{id:"p",project_id:"g",title:"Example",status:"merged",merged_at:fresh,unused:"secret"}],
  tasks:[{id:"t",project_id:"g",title:"Undated",status:"open"}],unused:"secret"};
 const a=M.activity(s,{}),b=M.activity({...s,unused:"different"},{});
 assert.deepEqual(a,b);assert.equal(a.undated,1);assert.equal(a.dated[0].type,"merge");
 assert.ok(!JSON.stringify(a).includes("secret"));
 assert.equal(M.githubPull("https://github.com/example/demo/pull/12"),"https://github.com/example/demo/pull/12");
 for(const url of ["javascript:alert(1)","https://github.com.evil/example/demo/pull/12","https://example.test/private"])assert.equal(M.githubPull(url),"");
});
test("blockers use existing acknowledgements and pending decisions",()=>{
 const s={projects:[{id:"g"}],tasks:[{id:"t",project_id:"g",title:"Blocked",status:"stalled",updated_at:fresh}],decisions:[{id:"d",status:"pending"}]};
 const a=M.blockers(s,{},[],now,Attention);
 assert.equal(a.count,2);
 assert.equal(M.blockers(s,{},[a.queue[0].key],now,Attention).count,1);
});
test("cross-source attention stays qualified even with a complete friction page",()=>{
 const view={snapshot:{projects:[{id:"g"}],tasks:[],milestones:[],evidence:[],reviews:[],
  decisions:[{id:"d",status:"pending",title:"Decision"}]},revision_evidence:{}};
 const result=M.attentionSummary(view,{state:"ready",count:2,complete:true},[],now,Attention);
 assert.equal(result.value,"3+");
 assert.equal(result.complete,false);
 assert.match(result.note,/2 returned friction · 1 observed blockers/);
 view.snapshot.decisions=[];
 assert.equal(M.attentionSummary(view,{state:"partial",count:0,complete:false},[],now,Attention).value,"Incomplete");
 assert.equal(M.attentionSummary(view,{state:"unavailable",count:0},[],now,Attention).value,"Unavailable");
});
