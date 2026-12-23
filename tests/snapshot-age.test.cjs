const assert=require("node:assert/strict");
const {readFileSync}=require("node:fs");
const {test}=require("node:test");
const path=require("node:path");
const {snapshotAge}=require("../internal/dashboard/static/snapshot-age.js");

const NOW=Date.parse("2026-12-10T17:00:00.000Z");

test("dashboard loads the tested snapshot-age helper before the app",()=>{
 const html=readFileSync(path.join(__dirname,"../internal/dashboard/static/index.html"),"utf8");
 const app=readFileSync(path.join(__dirname,"../internal/dashboard/static/app.js"),"utf8");
 assert(html.indexOf("/snapshot-age.js")>=0&&html.indexOf("/snapshot-age.js")<html.indexOf("/app.js"));
 assert.match(app,/MissionSnapshotAge\.snapshotAge/);
 assert.match(app,/MissionSnapshotAge\.freshness/);
});

test("labels a current ready snapshot as fresh",()=>{
 const result=snapshotAge({snapshot:{generated_at:"2026-12-10T16:59:00.000Z"},refresh_state:"ready",stale:false},NOW);
 assert.deepEqual(result,{label:"Fresh",className:"fresh",text:"Fresh snapshot",badge:"FRESH SNAPSHOT",mapText:"Fresh snapshot"});
});

test("labels old data and a failed refresh as stale",()=>{
 const old=snapshotAge({snapshot:{generated_at:"2026-12-09T16:59:00.000Z"},refresh_state:"ready",stale:false},NOW);
 assert.equal(old.text,"Stale snapshot");
 assert.equal(old.className,"stale");
 const failed=snapshotAge({snapshot:{generated_at:"2026-12-10T16:59:00.000Z"},refresh_state:"failed",stale:true},NOW);
 assert.equal(failed.text,"Stale snapshot");
 assert.equal(failed.badge,"STALE SNAPSHOT");
});

test("keeps missing, invalid and future timestamps unknown",()=>{
 for(const generated_at of [undefined,"not-a-timestamp","2026-12-10T17:01:00.000Z"]){
  const result=snapshotAge({snapshot:{generated_at},refresh_state:"failed",stale:true},NOW);
  assert.equal(result.text,"Snapshot age unknown");
  assert.equal(result.badge,"SNAPSHOT AGE UNKNOWN");
  assert.equal(result.mapText,"Last-good snapshot · age unknown");
 }
});
