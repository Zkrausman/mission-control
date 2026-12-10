const {test}=require("node:test"),assert=require("node:assert/strict");
const {create,INTERVAL_MS,DEADLINE_MS}=require("../internal/dashboard/static/connectivity.js");
function scheduler(){
 let next=0;const tasks=new Map();
 return {schedule:(callback,ms)=>{const id=++next;tasks.set(id,{callback,ms});return id},
 cancel:id=>tasks.delete(id),tasks,
 async fire(ms){const entry=[...tasks].find(([,v])=>v.ms===ms);assert(entry,"scheduled timer");tasks.delete(entry[0]);await entry[1].callback()}};
}
test("foreground connectivity is a passive bounded read and locks on unavailable status",async()=>{
 const timers=scheduler();let visible=true,locked=0,requests=[],status="available";
 const monitor=create({...timers,fetcher:async(path,options)=>{requests.push({path,options});return new Response(JSON.stringify({status}))}});
 monitor.start(()=>visible,()=>locked++);
 await timers.fire(INTERVAL_MS);
 assert.equal(locked,0);assert.equal(requests[0].path,"/api/health");assert.equal(requests[0].options.cache,"no-store");
 status="unavailable";await timers.fire(INTERVAL_MS);
 assert.equal(locked,1);assert.equal(timers.tasks.size,0);
 monitor.start(()=>visible,()=>locked++);visible=false;await timers.fire(INTERVAL_MS);
 assert.equal(requests.length,2);assert.equal(timers.tasks.size,0);
});
test("oversized health responses fail closed instead of consuming an unbounded body",async()=>{
 const timers=scheduler();let locked=0;
 const body=JSON.stringify({status:"available"})+" ".repeat(1024);
 const monitor=create({...timers,fetcher:async()=>new Response(body,{headers:{"Content-Type":"application/json"}})});
 monitor.start(()=>true,()=>locked++);
 await timers.fire(INTERVAL_MS);
 assert.equal(locked,1);assert.equal(timers.tasks.size,0);
});
test("invalid UTF-8 cancels the remaining response body",async()=>{
 const timers=scheduler();let cancelled=0;
 const body=new ReadableStream({start(controller){controller.enqueue(new Uint8Array([0xc3,0x28]))},cancel(){cancelled++}});
 const monitor=create({...timers,fetcher:async()=>({ok:true,body})});
 await assert.rejects(monitor.readJSON("/api/view"));
 assert.equal(cancelled,1);assert.equal(timers.tasks.size,0);
});
test("deadline aborts unfinished reads and stop invalidates pending work",async()=>{
 const timers=scheduler();let signal;
 const monitor=create({...timers,fetcher:async(_path,options)=>{
  signal=options.signal;return new Promise((resolve,reject)=>signal.addEventListener("abort",()=>reject(new DOMException("Cancelled","AbortError")),{once:true}));
 }});
 const reading=monitor.readJSON("/api/view");const rejected=assert.rejects(reading,{name:"AbortError"});
 await timers.fire(DEADLINE_MS);await rejected;assert(signal.aborted);assert.equal(timers.tasks.size,0);
 const second=monitor.readJSON("/api/system-metrics");const secondRejected=assert.rejects(second,{name:"AbortError"});monitor.stop();await secondRejected;assert.equal(timers.tasks.size,0);
});
