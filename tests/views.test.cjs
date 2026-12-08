const test=require("node:test"),assert=require("node:assert/strict");
const {MAX,settings,filters,normalise,save}=require("../internal/dashboard/static/views.js");
test("layouts accept only known panels and valid density",()=>{
 assert.deepEqual(settings({density:"invalid",hidden:["portfolio","portfolio","unknown"]}),{density:"comfortable",hidden:["portfolio"]});
 assert.deepEqual(settings({density:"compact"}),{density:"compact",hidden:[]});
});
test("save/update views is bounded; query and IDs are capped",()=>{
 let views=[];
 for(let i=0;i<MAX;i++){const r=save(views,"v"+i,{density:"compact"},{query:"x".repeat(200)});assert(r.ok);views=r.views}
 assert.equal(views.length,MAX);assert.equal(views[0].filters.query.length,120);
 assert(!save(views,"overflow",{},{}).ok);
 assert(save(views,"v0",{},{}).ok);
 assert.equal(normalise([null,{},...views]).length,MAX-2);
 assert.equal(filters({showAck:1}).showAck,false);
});
