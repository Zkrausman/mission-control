const {test}=require("node:test");
const assert=require("node:assert/strict");
const api=import("../internal/dashboard/static/tickets.js");
const now=Date.parse("2026-12-21T12:00:00Z"),hour=3600000;
const at=age=>new Date(now-age).toISOString();
function ticket(n,status,...deps){
 return {id:"FLEET-"+n,title:"Fixture "+n,status,blockedBy:deps.map(id=>"FLEET-"+id),labels:[]};
}
function view(rows){
 return {generatedAt:at(0),refreshState:"ready",stale:false,
  linear:{observed_at:at(0),linear_status:"ok",complete:true,tickets:rows}};
}
const done=(i,age)=>({...ticket(100+i,"Done"),completedAt:at(age),completed:true});
function fixture(count,recent=16,week=48){
 return view([ticket(1,"AI Executing"),
  ...Array.from({length:count},(_,i)=>ticket(i+2,"Backlog",1)),
  ...Array.from({length:week},(_,i)=>done(i,i<recent?hour:48*hour))]);
}

test("runway uses the faster rate and inclusive badge thresholds",async()=>{
 const {RunwayMetrics}=await api;
 for(const [count,hours,status] of [[40,60,"GREEN"],[32,48,"GREEN"],[16,24,"AMBER"],[10,15,"RED"],[0,0,"RED"]]){
  const m=RunwayMetrics(fixture(count),now);
  assert.equal(m.dag_queued,count);
  assert.equal(m.completed_24h,16);
  assert.equal(m.completed_7d,48);
  assert.equal(m.velocity_per_hour,16/24);
  assert.equal(m.runway_hours,hours);
  assert.equal(m.status,status);
 }
 const weekly=RunwayMetrics(fixture(10,0,5),now);
 assert.equal(weekly.velocity_per_hour,5/168);
 assert.equal(weekly.runway_hours,336);
});

test("UTC windows count Done only, including both endpoints exactly once",async()=>{
 const {RunwayMetrics}=await api;
 const ages=[-1,0,24*hour,24*hour+1,48*hour,72*hour,96*hour,120*hour,144*hour,168*hour,168*hour+1];
 const rows=ages.map((age,i)=>done(i,age));
 rows.push({...done(20,0),status:"Cancelled"},{...done(21,0),completedAt:"2026-12-21T13:00:00+01:00"});
 const m=RunwayMetrics(view(rows),now);
 assert.deepEqual(m.daily,[1,1,1,1,1,2,3]);
 assert.equal(m.completed_7d,10);
 assert.equal(m.completed_24h,3);
});

test("owner gates, watch chains and unrelated states cannot inflate the queue",async()=>{
 const {RunwayMetrics}=await api;
 const v=fixture(0);
 v.linear.tickets.push(ticket(2,"In Review"),ticket(3,"Ready for Dev"),ticket(4,"Ready for Dev",1),
  ticket(5,"Todo",1,2),ticket(6,"Backlog",5),ticket(7,"Todo"),
  {...ticket(8,"Ready for Dev"),labels:["Needs-Human"]},ticket(9,"Todo",8),ticket(10,"Todo",9,1),
  {...ticket(11,"Backlog",1),labels:["Standing watch"]},ticket(12,"Todo",11),
  {...ticket(13,"Todo",1),title:"Standing watch · service"},ticket(14,"Paused"),ticket(15,"Todo",14),
  {...ticket(16,"Backlog",1),labels:["Owner gate"]});
 const m=RunwayMetrics(v,now);
 assert.deepEqual([m.ready_unblocked,m.dag_queued,m.in_flight],[1,2,2]);
 assert.equal(m.runway_hours,4.5);
});

test("insufficient or missing completion history cannot yield hours",async()=>{
 const {RunwayMetrics}=await api;
 const v=fixture(5,0,2);
 const m=RunwayMetrics(v,now);
 assert.equal(m.reason,"INSUFFICIENT_HISTORY");
 assert.equal(m.status,"UNKNOWN");
 assert.equal(m.velocity_per_hour,null);
 assert.equal(m.runway_hours,null);
 const legacy=fixture(40);
 const last=legacy.linear.tickets.at(-1);
 delete last.completedAt;
 last.updatedAt=at(0);
 assert.equal(RunwayMetrics(legacy,now).reason,"Done timestamps unavailable");
});

test("six-hour freshness expires on either clock and incomplete graphs fail closed",async()=>{
 const {RunwayMetrics}=await api;
 const v=fixture(40);
 assert.equal(RunwayMetrics(v,now+6*hour).status,"GREEN");
 assert.equal(RunwayMetrics(v,now+6*hour+1).reason,"Stale snapshot");
 for(const change of [{generatedAt:at(6*hour+1)},{linear:{...v.linear,observed_at:at(6*hour+1)}},
  {linear:{...v.linear,complete:false}},{stale:true},{refreshState:"failed"},{linear:null},
  view([ticket(1,"Todo",2),ticket(2,"Todo",1)]),view([ticket(1,"Todo",42)])]){
  const m=RunwayMetrics({...v,...change},now);
  assert.equal(m.status,"UNKNOWN");
  assert.equal(m.runway_hours,null);
 }
});

test("resolved edges do not block runway or change Pele dispatch",async()=>{
 const {RunwayMetrics,sequence}=await api;
 const v=fixture(0);
 v.linear.tickets.push(ticket(2,"Ready for Dev",100),ticket(3,"Todo",100,1),ticket(4,"Todo",100));
 const m=RunwayMetrics(v,now);
 assert.equal(m.ready_unblocked,1);
 assert.equal(m.dag_queued,1);
 assert.deepEqual(sequence(v,now).batch,[]);
 v.linear.tickets.push(ticket(5,"Ready for Dev",100,999));
 assert.equal(RunwayMetrics(v,now).status,"UNKNOWN");
});
