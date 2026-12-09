const {test}=require("node:test"),assert=require("node:assert/strict");
const K=require("../internal/dashboard/static/knowledge-usage.js");
const demo=require("../fixtures/knowledge-usage-demo.json");
test("no partial sums or inferred cross-provider deduplication",()=>{
 const rows=K.aggregateSearches(demo.providers);
 assert.deepEqual(rows.map(r=>r.count),[32,null,29,0]);
 assert.equal(rows[1].known,1);assert.equal(rows[1].total,2);
 assert.equal(K.provider(demo.providers[0]).searchTotal,84);
 assert.equal(K.provider(demo.providers[1]).searchTotal,null);
 assert.equal(K.reviewCounts(null).unique_decision_groups,null);
 assert.equal(K.reviewCounts({unique_decision_groups:0}).unique_decision_groups,0);
 assert.equal(K.provider(demo.providers[1]).latency,null);
});
test("reporting and provider timestamps distinguish stale and unknown",()=>{
 const view={state:"ready",read_at:"2026-12-08T10:00:00Z",freshness:"fresh",snapshot:demo};
 assert.equal(K.freshness(view,0),"fresh");
 assert.equal(K.providerFreshness(demo.providers[0],view,0),"fresh");
 assert.equal(K.providerFreshness(demo.providers[1],view,0),"unknown");
 assert.equal(K.freshness(view,24*60*60*1000),"stale");
 assert.equal(K.freshness({...view,freshness:"unknown"},0),"unknown");
 assert.equal(K.freshness({...view,state:"unavailable"},0),"unknown");
});
