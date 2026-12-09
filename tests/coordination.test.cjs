const {test}=require("node:test"),assert=require("node:assert/strict");
const {viewAge,reservationStatus,memoryWarning}=require("../internal/dashboard/static/coordination.js");
test("expired leases stay observed and a stale read never claims current availability",()=>{
 const view={state:"ready",read_at:"2026-12-01T12:00:00Z",updated_at:"2026-12-01T11:59:00Z",active:{state:"running",lease_until:"2026-12-01T12:00:10Z",lease_stale:false}};
 assert.equal(viewAge(view,1000),"fresh");
 assert.match(reservationStatus(view,1000),/Recorded running/);
 assert.match(reservationStatus(view,10000),/Expired lease/);
 assert.equal(viewAge(view,31000),"stale");
 assert.match(reservationStatus(view,31000),/Last observed lease expired/);
 assert.equal(viewAge({...view,updated_at:"bad"},0),"unknown");
 assert.match(reservationStatus({...view,active:null},31000),/last read/);
 assert.equal(reservationStatus({state:"unavailable"},0),"Active reservation unknown");
});
test("fresh measured memory warnings distinguish missing windows, zero and paging",()=>{
 const sample={pressure:{memory:{some:{avg10:0},full:{avg10:0}},paging:{interval_seconds:5,swap_in_pages:0,swap_out_pages:0}}};
 assert.equal(memoryWarning(sample,"fresh").state,"low_observed");
 assert.equal(memoryWarning(sample,"fresh").some,"0.00%");
 sample.pressure.paging.swap_out_pages=1;
 assert.equal(memoryWarning(sample,"fresh").state,"caution");
 assert.equal(memoryWarning(sample,"stale").state,"unknown");
 assert.equal(memoryWarning(sample,"stale").some,"Unknown");
 sample.pressure.memory={some:{avg10:20}};
 assert.equal(memoryWarning(sample,"fresh").state,"critical");
 assert.equal(memoryWarning({pressure:{memory:{some:{avg10:0}}}},"fresh").state,"unknown");
});
