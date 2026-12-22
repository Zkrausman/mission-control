const {test}=require("node:test");
const assert=require("node:assert/strict");
const M=require("../internal/dashboard/static/fleet-timeline.js");
test("uses supplied history once, sorts date offsets chronologically and separates undated events",()=>{
 const s={projects:[{id:"a",name:"Alpha"},{id:"b",name:"Beta"}],milestones:[{id:"m",project_id:"a",title:"Milestone",status:"done",observed_at:"2026-12-08T10:00:00Z",history:[{timestamp:"2026-12-08T09:00:00Z",status:"open"},{timestamp:"2026-12-08T10:00:00Z",status:"done"}]}],evidence:[{id:"f",kind:"ci",project_id:"a",name:"Old build",status:"failed",observed_at:"2026-12-08T11:30:00+02:00",provenance:{source:"Synthetic"}}],decisions:[{id:"d",project_id:"b",title:"Owner decision",status:"pending"}],pull_requests:[{id:"p",project_id:"a",title:"PR",status:"merged",merged_at:"2026-12-07T10:00:00Z"}]};
 const result=M.build(s,{f:{relation:"historical"}});
 assert.deepEqual(result.groups.map(g=>g.date),["2026-12-08","2026-12-07","Unknown date"]);
 assert.deepEqual(result.groups[0].items.map(e=>e.key),["milestone:m:1","failure:f:0","milestone:m:0"]);
 assert.equal(result.groups[0].items[1].relation,"historical");assert.equal(result.undated,1);assert.equal(result.total,5);
 assert.equal(M.build(s,{}, {project:"b",type:"decision",query:"beta"}).matched,1);
});
test("bounds display page and never invents missing observations",()=>{
 const s={decisions:Array.from({length:60},(_,i)=>({id:"d"+i,title:"Question",status:"pending"}))};
 const result=M.build(s,{}, {page:99});assert.equal(result.page,2);assert.equal(result.visible,10);assert.equal(result.undated,60);
 assert.equal(M.build({},{}).total,0);
});
test("orders supplied sub-millisecond timestamps without inventing dates",()=>{
 const s={decisions:[{id:"a",observed_at:"2026-12-08T13:00:00.000000001Z"},{id:"z",observed_at:"2026-12-08T13:00:00.000000002Z"}]};
 assert.deepEqual(M.collect(s,{}).map(e=>e.key),["decision:z:0","decision:a:0"]);
});
test("timeline retains only supported GitHub approval pages",()=>{
 const links=["https://github.com/acme/atlas/pull/1","https://github.com/acme/atlas/actions/runs/2"];
 for(const url of [...links,"https://example.org/acme/atlas/pull/1","https://github.com/acme/atlas/issues/3"]){
  const s={decisions:[{id:"d",project_id:"p",approval_url:url}]};
  assert.equal(M.collect(s,{})[0].approval_url,links.includes(url)?url:"");
 }
});
test("maximum record-count histories keep the rendered page bounded",()=>{
 const history=Array.from({length:25},(_,i)=>({timestamp:new Date(Date.UTC(2026,11,1,0,i)).toISOString(),status:"open"}));
 const make=(n,prefix)=>Array.from({length:n},(_,i)=>({id:prefix+i,project_id:"p",title:"Synthetic observation",history}));
 const s={projects:[{id:"p",name:"Synthetic"}],tasks:make(250,"t"),milestones:make(100,"m"),decisions:make(100,"d"),evidence:make(250,"e").map(e=>({...e,status:"failed"})),pull_requests:make(250,"pr").map(p=>({...p,status:"merged"}))};
 const r=M.build(s,{});
 assert.equal(r.total,9350);assert.equal(r.visible,25);assert.equal(r.pages,374);
});
