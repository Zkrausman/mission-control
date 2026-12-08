const test=require("node:test");
const assert=require("node:assert/strict");
const {derive,normalise,acknowledge,restore,LIMIT}=require("../internal/dashboard/static/attention.js");
test("inbox keeps exact-head failures, owner decisions and stale observations distinct",()=>{
 const now=Date.parse("2026-12-08T12:00:00Z");
 const old="2026-12-05T12:00:00Z",recent="2026-12-08T10:00:00Z";
 const snapshot={projects:[{id:"a",name:"A",observed_at:old}],evidence:[
  {id:"old",project_id:"a",name:"Old failure",status:"failed",observed_at:old},
  {id:"new",project_id:"a",name:"Current failure",status:"failed",observed_at:recent}
 ],tasks:[{id:"task",project_id:"a",title:"Decision",status:"awaiting_owner",updated_at:recent},{id:"unknown",project_id:"a",title:"Unknown date",status:"open"}]};
 const q=derive(snapshot,{old:{current_status:"unknown"},new:{current_status:"failed"}},now);
 assert.deepEqual(q.map(x=>x.reason),["failed","owner","stale","stale"]);
 assert.equal(q.filter(x=>x.title==="Old failure")[0].reason,"stale");
 const key=q[0].key;
 assert.equal(acknowledge([],key)[0],key);
 assert.deepEqual(restore([key],key),[]);
 snapshot.evidence[1].observed_at=now;
 assert.notEqual(derive(snapshot,{new:{current_status:"failed"}},now)[0].key,key);
});
test("local acknowledgement state is bounded and deduplicated",()=>{
 assert.equal(normalise(Array.from({length:LIMIT+20},(_,i)=>String(i))).length,LIMIT);
 assert.deepEqual(normalise(["a","a",1,null,"b"]),["a","b"]);
});
