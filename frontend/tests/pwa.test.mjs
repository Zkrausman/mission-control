import test from "node:test";
import assert from "node:assert/strict";
import {existsSync,readFileSync} from "node:fs";
import vm from "node:vm";
const base=new URL("../public/",import.meta.url);
const manifest=JSON.parse(readFileSync(new URL("preview-manifest.webmanifest",base)));
test("scoped standalone manifest has exactly two normal PNG icons and Apple icon",()=>{
 assert.equal(manifest.id,"/react-preview/");assert.equal(manifest.start_url,manifest.scope);assert.equal(manifest.display,"standalone");
 assert.deepEqual(manifest.icons.map(i=>[i.type,i.purpose,i.sizes]),[["image/png","any","192x192"],["image/png","any","512x512"]]);
 for(const icon of manifest.icons){const bytes=readFileSync(new URL(icon.src.replace("/react-preview/",""),base));const n=Number(icon.sizes.split("x")[0]);assert.equal(bytes.readUInt32BE(16),n);assert.equal(bytes.readUInt32BE(20),n);assert.equal(bytes[25],6,"PNG must retain RGBA alpha");}

 const apple=readFileSync(new URL("preview-icons/apple-touch-icon.png",base));assert.equal(apple.readUInt32BE(16),180);assert.equal(apple.readUInt32BE(20),180);assert.equal(apple[25],6);
});
const script=readFileSync(new URL("preview-sw.js",base),"utf8");
function run(scope){
 const handlers={},cached=[],deleted=[],origin="https://example.invalid";
 const cache={addAll:async requests=>cached.push(...requests.map(r=>r.url)),match:async path=>({path})};
 const self={registration:{scope:origin+scope},location:{origin},addEventListener:(n,fn)=>handlers[n]=fn,skipWaiting:async()=>{},clients:{claim:async()=>{}}};
 vm.runInNewContext(script,{self,URL,Request:class{constructor(url){this.url=url}},caches:{open:async()=>cache,keys:async()=>["legacy-root","mission-control-react-preview-offline-v1","mission-control-react-preview-offline-v2","mission-control-react-preview-offline-v3","mission-control-react-preview-offline-v4","mission-control-react-preview-offline-old"],delete:async n=>deleted.push(n)},fetch:async()=>{throw Error("offline")},Response:{error:()=>null}});
 const dispatch=async(name,request)=>{let result;handlers[name]({request,waitUntil:p=>result=p,respondWith:p=>result=p});return await result};
 return {cached,deleted,dispatch,request:(path,mode="cors",method="GET")=>({url:origin+path,mode,method})};
}
test("preview worker caches only generic assets and never intercepts private API, root or other static assets",async()=>{
 const w=run("/react-preview/");await w.dispatch("install");await w.dispatch("activate");
 assert.deepEqual(w.cached,["/react-preview/preview-offline.html","/react-preview/preview-offline.css","/react-preview/preview-icons/icon-192.png"]);
 assert.deepEqual(w.deleted,["mission-control-react-preview-offline-v1","mission-control-react-preview-offline-v2","mission-control-react-preview-offline-v3","mission-control-react-preview-offline-v4","mission-control-react-preview-offline-old"]);
 for(const path of ["/api/view","/api/coordination","/api/knowledge-usage","/api/system-metrics","/api/delivery-evidence","/api/gelt-health","/api/health","/","/react-preview/assets/app.js","/react-preview/assets/inter-hash.woff2","/react-preview/preview-font-licenses/inter.txt"])assert.equal(await w.dispatch("fetch",w.request(path)),undefined);
 assert.equal(await w.dispatch("fetch",w.request("/","navigate")),undefined);
 assert.equal((await w.dispatch("fetch",w.request("/react-preview/","navigate"))).path,"/react-preview/preview-offline.html");
 const wrong=run("/");await wrong.dispatch("install");await wrong.dispatch("activate");assert.deepEqual(wrong.cached,[]);assert.deepEqual(wrong.deleted,[]);
});

test("owner-approved normal artwork and favicons match both dashboard identities",()=>{
 const root=new URL("../../internal/dashboard/static/",import.meta.url);
 for(const file of ["icon-192.png","icon-512.png","apple-touch-icon.png"]){
  assert.deepEqual(readFileSync(new URL("preview-icons/"+file,base)),readFileSync(new URL("icons/"+file,root)));
 }
 for(const obsolete of ["mission-control.svg","icon-192-maskable.png","icon-512-maskable.png"]){assert.equal(existsSync(new URL("preview-icons/"+obsolete,base)),false);assert.equal(existsSync(new URL("icons/"+obsolete,root)),false);}
 const ico=readFileSync(new URL("preview-icons/favicon.ico",base)),legacy=readFileSync(new URL("favicon.ico",root));assert.deepEqual(ico,legacy);assert.equal(ico.readUInt16LE(2),1);assert.equal(ico.readUInt16LE(4),3);
 const dims=[];for(let i=0;i<3;i++)dims.push(ico[6+i*16]);assert.deepEqual(dims.sort((a,b)=>a-b),[16,32,48]);
});
