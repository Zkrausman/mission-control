"use strict";
const test=require("node:test");
const assert=require("node:assert/strict");
const fs=require("node:fs");
const path=require("node:path");
const {createFrictionInbox}=require("../internal/dashboard/static/friction-inbox.js");

class Element{
 constructor(tag="div"){this.tagName=tag;this.children=[];this.handlers={};this.textContent="";this.className="";this.disabled=false;this.hidden=false;this.isConnected=true;this.innerHTMLWrites=0}
 append(...children){this.children.push(...children)}
 replaceChildren(...children){this.children=[...children]}
 addEventListener(name,handler){this.handlers[name]=handler}
 set innerHTML(value){this.innerHTMLWrites++;this._html=String(value)}
 get innerHTML(){return this._html||""}
}
function harness({fetcher,navigatorRef={onLine:true}}){
 const ids=["dashboard-shell","friction-reports","friction-status","friction-refresh"];
 const elements=Object.fromEntries(ids.map(id=>[id,new Element(id)]));
 const documentHandlers={};
 const documentRef={visibilityState:"visible",getElementById:id=>elements[id],createElement:tag=>new Element(tag),addEventListener:(name,handler)=>{documentHandlers[name]=handler}};
 const handlers={};const windowRef={addEventListener:(name,handler)=>{handlers[name]=handler}};
 const inbox=createFrictionInbox({documentRef,windowRef,navigatorRef,fetcher,MutationObserverRef:null});
 return {elements,handlers,documentHandlers,documentRef,inbox};
}
function allNodes(root){return [root,...root.children.flatMap(allNodes)]}

test("renders owner report fields as bounded plain text without HTML parsing",async()=>{
 const payload={state:"ready",count:1,reports:[{id:"fr-1234abcd",created_at:"2026-12-14T16:30:00Z",status:"open",service:"Mission Control",title:"Signal: A < B & C",intent:"Keep the dashboard read-only",details:"Observed <brackets> and & punctuation",workaround:"Retry once"}]};
 const calls=[];
 const app=harness({fetcher:async(path,options)=>{calls.push([path,options.cache,options.redirect]);return {ok:true,json:async()=>payload}}});
 await app.inbox.refresh();
 assert.deepEqual(calls,[["/api/friction-reports","no-store","error"]]);
 assert.match(app.elements["friction-status"].textContent,/1 open report/);
 const nodes=allNodes(app.elements["friction-reports"]);
 assert.ok(nodes.some(node=>node.tagName==="h3"&&node.textContent==="Signal: A < B & C"));
 assert.ok(nodes.some(node=>node.tagName==="dd"&&node.textContent==="Observed <brackets> and & punctuation"));
 assert.equal(nodes.reduce((total,node)=>total+node.innerHTMLWrites,0),0);
});

test("clears displayed reports on offline and failed refresh",async()=>{
 let fail=false;
 const payload={state:"ready",count:1,reports:[{id:"fr-1234abcd",created_at:"2026-12-14T16:30:00Z",status:"open",service:"Other",title:"Synthetic note",intent:"Test",details:"Fixture",workaround:""}]};
 const app=harness({fetcher:async()=>{if(fail)throw Error("offline");return {ok:true,json:async()=>payload}}});
 await app.inbox.refresh();
 assert.equal(app.elements["friction-reports"].children.length,1);
 app.handlers.offline();
 assert.equal(app.elements["friction-reports"].children.length,0);
 assert.match(app.elements["friction-status"].textContent,/No cached/);
 app.elements["dashboard-shell"].hidden=false;app.elements["dashboard-shell"].isConnected=true;
 fail=true;
 await app.inbox.refresh();
 assert.equal(app.elements["friction-reports"].children.length,0);
 assert.match(app.elements["friction-status"].textContent,/No cached entries/);
});

test("invalid or absent response state clears prior items",async()=>{
 let payload={state:"ready",count:1,reports:[{id:"fr-1234abcd",created_at:"2026-12-14T16:30:00Z",status:"open",title:"First",intent:"Test",details:"Fixture"}]};
 const app=harness({fetcher:async()=>({ok:true,json:async()=>payload})});
 await app.inbox.refresh();
 assert.equal(app.elements["friction-reports"].children.length,1);
 payload={state:"unexpected",reports:[]};
 await app.inbox.refresh();
 assert.equal(app.elements["friction-reports"].children.length,0);
 assert.match(app.elements["friction-status"].textContent,/unavailable/);
});

test("labels malformed and over-limit omissions in text",async()=>{
 const payload={state:"partial",count:1,skipped:2,omitted:3,reports:[{id:"fr-1234abcd",created_at:"2026-12-14T16:30:00Z",status:"open",service:"Other",title:"Synthetic note",intent:"Test",details:"Fixture",workaround:""}]};
 const app=harness({fetcher:async()=>({ok:true,json:async()=>payload})});
 await app.inbox.refresh();
 assert.match(app.elements["friction-status"].textContent,/2 malformed entries were omitted/);
 assert.match(app.elements["friction-status"].textContent,/3 older or over-limit reports were omitted/);
});

test("accepts a maximum-length Unicode field by code point",async()=>{
 const title="🙂".repeat(512);
 const payload={state:"ready",count:1,reports:[{id:"fr-1234abcd",created_at:"2026-12-14T16:30:00Z",status:"open",service:"Other",title,intent:"Test",details:"Fixture",workaround:""}]};
 const app=harness({fetcher:async()=>({ok:true,json:async()=>payload})});
 await app.inbox.refresh();
 assert.equal(app.elements["friction-reports"].children.length,1);
 assert.equal(allNodes(app.elements["friction-reports"]).some(node=>node.tagName==="h3"&&node.textContent===title),true);
});

test("a late report response cannot refill the inbox after the page is hidden",async()=>{
 let resolveResponse;
 const app=harness({fetcher:()=>new Promise(resolve=>{resolveResponse=resolve})});
 const pending=app.inbox.refresh();
 await Promise.resolve();
 app.documentRef.visibilityState="hidden";
 app.documentHandlers.visibilitychange();
 resolveResponse({ok:true,json:async()=>({state:"ready",count:1,reports:[{id:"fr-1234abcd",created_at:"2026-12-14T16:30:00Z",status:"open",service:"Other",title:"Late fixture",intent:"Test",details:"Fixture",workaround:""}]})});
 await pending;
 assert.equal(app.elements["friction-reports"].children.length,0);
 assert.match(app.elements["friction-status"].textContent,/No cached/);
});

test("dashboard entry links the panel without adding it to offline caches",()=>{
 const staticDir=path.join(__dirname,"../internal/dashboard/static");
 const html=fs.readFileSync(path.join(staticDir,"index.html"),"utf8");
 const worker=fs.readFileSync(path.join(staticDir,"sw.js"),"utf8");
 assert.match(html,/<link rel="stylesheet" href="\/friction-inbox\.css">/);
 assert.match(html,/<script src="\/friction-inbox\.js" defer><\/script>/);
 assert.match(html,/id="friction-inbox"/);
 assert.doesNotMatch(worker,/friction-reports/);
});
