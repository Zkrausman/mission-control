const {test}=require("node:test"),assert=require("node:assert/strict");
const fs=require("node:fs"),vm=require("node:vm");
const worker=fs.readFileSync("internal/dashboard/static/sw.js","utf8");
const origin="https://dashboard.example";
function harness(){
 const listeners={},stored=[],deleted=[],offline={type:"generic offline"};
 let network=async()=>({ok:true,type:"network"});
 const cache={addAll:async requests=>stored.push(...requests.map(r=>new URL(r.url).pathname)),match:async p=>p==="/offline.html"?offline:undefined};
 const context={URL,Request:class {constructor(p,options){this.url=new URL(p,origin).href;this.options=options}},Response:{error:()=>({error:true})},
  fetch:(...args)=>network(...args),caches:{open:async()=>cache,keys:async()=>["mission-control-offline-old","mission-control-offline-v1","mission-control-offline-v2","mission-control-offline-v3","unrelated-cache"],delete:async name=>deleted.push(name)},
  self:{location:{origin},addEventListener:(name,f)=>listeners[name]=f,skipWaiting:async()=>{},clients:{claim:async()=>{}}}};
 vm.runInNewContext(worker,context);
 function dispatch(type,req){let result;listeners[type]({request:req,waitUntil:p=>result=p,respondWith:p=>result=p});return result}
 return {dispatch,stored,deleted,offline,failNetwork:()=>{network=async()=>{throw Error("unavailable")}}};
}
test("worker installs only data-free fallback assets and removes own obsolete cache",async()=>{
 const h=harness();await h.dispatch("install");await h.dispatch("activate");
 assert.deepEqual(h.stored.sort(),["/icons/icon-192.png","/offline.css","/offline.html"]);
 assert.deepEqual(h.deleted,["mission-control-offline-old","mission-control-offline-v1","mission-control-offline-v2","mission-control-offline-v3"]);
});
test("only known dashboard navigations get offline fallback; APIs are never intercepted",async()=>{
 const h=harness(),req=(p,mode="navigate",method="GET")=>({url:new URL(p,origin).href,method,mode});
 assert.equal((await h.dispatch("fetch",req("/"))).type,"network");
 h.failNetwork();
 assert.equal(await h.dispatch("fetch",req("/")),h.offline);
 for(const p of ["/api/health","/api/view","/api/view?refresh=1","/api/snapshot","/api/system-metrics","/api/gelt-health","/unrelated","https://other.example/"]){
  assert.equal(h.dispatch("fetch",req(p)),undefined);
  assert.equal(h.dispatch("fetch",req(p,"cors")),undefined);
 }
 assert.equal(h.dispatch("fetch",req("/","navigate","POST")),undefined);
});
test("acknowledgement persistence can use only opaque fingerprints",async()=>{
 const {fingerprint,normaliseFingerprints}=require("../internal/dashboard/static/attention.js");
 const raw='["project","record","source reference"]';
 const hash=await fingerprint(raw);
 assert.match(hash,/^[0-9a-f]{64}$/);assert.equal(hash,await fingerprint(raw));assert.notEqual(hash,await fingerprint(raw+"new"));
 assert.deepEqual(normaliseFingerprints([raw,hash,hash,"not-a-digest"]),[hash]);
});
test("empty acknowledgement preferences remove their storage key",()=>{
 const {storeFingerprints}=require("../internal/dashboard/static/attention.js");
 const data=new Map(),storage={setItem:(k,v)=>data.set(k,v),removeItem:k=>data.delete(k)};
 const hash="a".repeat(64);
 assert.deepEqual(storeFingerprints(storage,"ack",[hash,"raw observation"]),[hash]);
 assert.equal(data.get("ack"),JSON.stringify([hash]));
 assert.deepEqual(storeFingerprints(storage,"ack",[]),[]);
 assert.equal(data.has("ack"),false);
});
