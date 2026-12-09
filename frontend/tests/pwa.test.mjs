import test from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import vm from "node:vm";
const base=new URL("../public/",import.meta.url);
const manifest=JSON.parse(readFileSync(new URL("preview-manifest.webmanifest",base)));
test("scoped standalone manifest has real any and maskable icons and Apple icon",()=>{
 assert.equal(manifest.id,"/react-preview/");assert.equal(manifest.start_url,manifest.scope);assert.equal(manifest.display,"standalone");
 for(const icon of manifest.icons){const bytes=readFileSync(new URL(icon.src.replace("/react-preview/",""),base));if(icon.type==="image/svg+xml"){assert.equal(icon.sizes,"any");assert.match(bytes.toString(),/viewBox="0 0 512 512"/);continue}const n=Number(icon.sizes.split("x")[0]);assert.equal(bytes.readUInt32BE(16),n);assert.equal(bytes.readUInt32BE(20),n);}
 const apple=readFileSync(new URL("preview-icons/apple-touch-icon.png",base));assert.equal(apple.readUInt32BE(16),180);
});
const script=readFileSync(new URL("preview-sw.js",base),"utf8");
function run(scope){
 const handlers={},cached=[],deleted=[],origin="https://example.invalid";
 const cache={addAll:async requests=>cached.push(...requests.map(r=>r.url)),match:async path=>({path})};
 const self={registration:{scope:origin+scope},location:{origin},addEventListener:(n,fn)=>handlers[n]=fn,skipWaiting:async()=>{},clients:{claim:async()=>{}}};
 vm.runInNewContext(script,{self,URL,Request:class{constructor(url){this.url=url}},caches:{open:async()=>cache,keys:async()=>["legacy-root","mission-control-react-preview-offline-v1","mission-control-react-preview-offline-v2","mission-control-react-preview-offline-old"],delete:async n=>deleted.push(n)},fetch:async()=>{throw Error("offline")},Response:{error:()=>null}});
 const dispatch=async(name,request)=>{let result;handlers[name]({request,waitUntil:p=>result=p,respondWith:p=>result=p});return await result};
 return {cached,deleted,dispatch,request:(path,mode="cors",method="GET")=>({url:origin+path,mode,method})};
}
test("preview worker caches only generic assets and never intercepts private API, root or other static assets",async()=>{
 const w=run("/react-preview/");await w.dispatch("install");await w.dispatch("activate");
 assert.deepEqual(w.cached,["/react-preview/preview-offline.html","/react-preview/preview-offline.css","/react-preview/preview-icons/icon-192.png"]);
 assert.deepEqual(w.deleted,["mission-control-react-preview-offline-v1","mission-control-react-preview-offline-v2","mission-control-react-preview-offline-old"]);
 for(const path of ["/api/view","/api/coordination","/api/knowledge-usage","/api/system-metrics","/api/delivery-evidence","/api/health","/","/react-preview/assets/app.js","/react-preview/assets/inter-hash.woff2","/react-preview/preview-font-licenses/inter.txt"])assert.equal(await w.dispatch("fetch",w.request(path)),undefined);
 assert.equal(await w.dispatch("fetch",w.request("/","navigate")),undefined);
 assert.equal((await w.dispatch("fetch",w.request("/react-preview/","navigate"))).path,"/react-preview/preview-offline.html");
 const wrong=run("/");await wrong.dispatch("install");await wrong.dispatch("activate");assert.deepEqual(wrong.cached,[]);assert.deepEqual(wrong.deleted,[]);
});

test("original icon master, normal/maskable assets and favicons match both dashboard identities",()=>{
 const root=new URL("../../internal/dashboard/static/",import.meta.url);
 for(const file of ["mission-control.svg","icon-192.png","icon-512.png","icon-192-maskable.png","icon-512-maskable.png","apple-touch-icon.png"]){
  assert.deepEqual(readFileSync(new URL("preview-icons/"+file,base)),readFileSync(new URL("icons/"+file,root)));
 }
 const normal=readFileSync(new URL("preview-icons/icon-512.png",base)),mask=readFileSync(new URL("preview-icons/icon-512-maskable.png",base));assert.notDeepEqual(normal,mask);
 const ico=readFileSync(new URL("preview-icons/favicon.ico",base)),legacy=readFileSync(new URL("favicon.ico",root));assert.deepEqual(ico,legacy);assert.equal(ico.readUInt16LE(2),1);assert.equal(ico.readUInt16LE(4),3);
 const dims=[];for(let i=0;i<3;i++)dims.push(ico[6+i*16]);assert.deepEqual(dims.sort((a,b)=>a-b),[16,32,48]);
});
