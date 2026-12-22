"use strict";
const test=require("node:test");
const assert=require("node:assert/strict");
const fs=require("node:fs");
const path=require("node:path");
const {createFrictionInbox}=require("../internal/dashboard/static/friction-inbox.js");

class Element{
 constructor(tag="div"){this.tagName=tag;this.children=[];this.handlers={};this.attributes={};this.dataset={};this.textContent="";this.className="";this.disabled=false;this.hidden=false;this.isConnected=true;this.innerHTMLWrites=0}
 append(...children){this.children.push(...children)}
 replaceChildren(...children){this.children=[...children]}
 addEventListener(name,handler){this.handlers[name]=handler}
 setAttribute(name,value){this.attributes[name]=String(value)}
 getAttribute(name){return this.attributes[name]}
 removeAttribute(name){delete this.attributes[name]}
 querySelectorAll(selector){return selector==="button"?this.children.filter(child=>child.tagName==="button"):[]}
 closest(selector){return selector==="button[data-friction-service]"&&this.tagName==="button"?this:null}
 focus(options){this.focused=true;this.focusOptions=options}
 set innerHTML(value){this.innerHTMLWrites++;this._html=String(value)}
 get innerHTML(){return this._html||""}
}
const report=(id="fr-1234abcd",extra={})=>({id,created_at:"2026-12-14T16:30:00Z",status:"open",service:"Mission Control",title:"Synthetic report",intent:"Keep the dashboard read-only",details:"Fixture content",workaround:"Retry once",...extra});
function payload(reports,{view="triage",state="ready",skipped=0,omitted=0,source_pending,dispositions_state="empty",has_more=false,next_cursor}={}){
 return {state,view,count:reports.length,skipped,omitted,...(source_pending===undefined?{}:{source_pending}),dispositions_state,has_more,...(next_cursor?{next_cursor}:{}),reports};
}
function harness({fetcher,navigatorRef={onLine:true},timers=false}){
 const ids=["dashboard-shell","friction-reports","friction-status","friction-refresh","friction-view-triage","friction-view-all","friction-service-filters","friction-filter-workaround","friction-more"];
 const elements=Object.fromEntries(ids.map(id=>[id,new Element(id)]));
 for(const service of ["","Gelt","Brain","Earn Lab"]){const chip=new Element("button");chip.dataset.frictionService=service;elements["friction-service-filters"].append(chip)}
 const row=new Element(),extras=[],downloads=[];
 row.before=el=>extras.push(el);
 for(const id of ["friction-service-filters","friction-filter-workaround"]){elements[id].parentElement=row;row.append(elements[id])}
 const documentHandlers={};
 const documentRef={visibilityState:"visible",getElementById:id=>elements[id],createElement:tag=>{const el=new Element(tag);if(tag==="a")el.click=()=>downloads.push(el.href);return el},addEventListener:(name,handler)=>{documentHandlers[name]=handler}};
 const handlers={},pendingTimers=new Map();let nextTimer=0;
 const windowRef={addEventListener:(name,handler)=>{handlers[name]=handler}};
 if(timers){windowRef.setTimeout=(handler,delay)=>{const id=++nextTimer;pendingTimers.set(id,{handler,delay});return id};windowRef.clearTimeout=id=>pendingTimers.delete(id)}
 const inbox=createFrictionInbox({documentRef,windowRef,navigatorRef,fetcher,MutationObserverRef:null});
 return {row,extras,downloads,elements,handlers,documentHandlers,documentRef,inbox,navigatorRef,pendingTimers};
}
function allNodes(root){return [root,...root.children.flatMap(allNodes)]}

test("defaults to triage and renders sanitized owner fields as bounded plain text",async()=>{
 const entry=report("fr-1234abcd",{title:"Signal: A < B & C",details:"Observed <brackets> and & punctuation"}),calls=[];
 const app=harness({fetcher:async(url,options)=>{calls.push([url,options]);return {ok:true,json:async()=>payload([entry])}}});
 await app.inbox.refresh();
 assert.equal(calls[0][0],"/api/friction-reports?view=triage");
 assert.equal(calls[0][1].method,"GET");assert.equal(calls[0][1].cache,"no-store");assert.equal(calls[0][1].redirect,"error");
 assert.equal(app.elements["friction-view-triage"].getAttribute("aria-pressed"),"true");
 assert.match(app.elements["friction-status"].textContent,/1 report needing triage/);
 const nodes=allNodes(app.elements["friction-reports"]);
 assert.ok(nodes.some(node=>node.tagName==="h3"&&node.textContent==="Signal: A < B & C"));
 assert.ok(!nodes.some(node=>node.tagName==="h3"&&node.className.includes("friction-title-clamped")));
 assert.ok(nodes.some(node=>node.className==="friction-detail-body"&&node.textContent==="Observed <brackets> and & punctuation"));
 const detailBody=nodes.find(node=>node.className==="friction-detail-body"&&node.textContent==="Observed <brackets> and & punctuation");
 assert.equal(detailBody.getAttribute("tabindex"),undefined,"short text does not add an unnecessary tab stop");
 assert.ok(nodes.some(node=>node.className==="friction-disposition"&&node.textContent==="Needs triage"));
 assert.ok(nodes.some(node=>node.className==="friction-severity has-workaround"&&node.textContent==="Workaround"));
 assert.ok(nodes.some(node=>node.tagName==="summary"&&node.textContent==="Details"));
 assert.ok(nodes.some(node=>node.tagName==="summary"&&node.textContent==="Workaround"));
 assert.equal(nodes.reduce((total,node)=>total+node.innerHTMLWrites,0),0);
});

test("service and workaround chips use bounded read-only filter queries",async()=>{
 const calls=[],app=harness({fetcher:async(url,options)=>{
  calls.push([url,options.method]);
  const query=new URL("http://local"+url).searchParams,service=query.get("service"),hasWorkaround=query.get("workaround")==="present";
  const rows=[report("fr-00000001",{service:"Gelt",workaround:"Retry once"}),report("fr-00000002",{service:"Brain",workaround:""})].filter(row=>(!service||row.service===service)&&(!hasWorkaround||row.workaround));
  return {ok:true,json:async()=>payload(rows,{state:rows.length?"ready":"empty"})};
 }});
 await app.inbox.refresh();
 const chips=app.elements["friction-service-filters"],gelt=chips.children[1];
 await chips.handlers.click({target:gelt});
 assert.equal(gelt.getAttribute("aria-pressed"),"true");
 assert.deepEqual(calls.map(([url,method])=>[url,method]),[["/api/friction-reports?view=triage","GET"],["/api/friction-reports?view=triage&service=Gelt","GET"]]);
 await app.elements["friction-filter-workaround"].handlers.click();
 assert.equal(app.elements["friction-filter-workaround"].getAttribute("aria-pressed"),"true");
 assert.equal(calls[2][0],"/api/friction-reports?view=triage&service=Gelt&workaround=present");
 assert.equal(calls[2][1],"GET");
 assert.equal(app.elements["friction-reports"].children.length,1);
});

test("missing workaround is explicitly labelled as a hard blocker",async()=>{
 const app=harness({fetcher:async()=>({ok:true,json:async()=>payload([report("fr-00000002",{workaround:""})])})});
 await app.inbox.refresh();
 const nodes=allNodes(app.elements["friction-reports"]);
 assert.ok(nodes.some(node=>node.className==="friction-severity hard-blocker"&&node.textContent==="Hard Blocker · no workaround supplied"));
 assert.ok(!nodes.some(node=>node.tagName==="summary"&&node.textContent==="Workaround"));
});

test("long friction titles keep a keyboard-accessible full-text disclosure",async()=>{
 const title="Synthetic report title with enough detail to wrap past the card preview";
 const app=harness({fetcher:async()=>({ok:true,json:async()=>payload([report("fr-00000003",{title})])})});
 await app.inbox.refresh();
 const nodes=allNodes(app.elements["friction-reports"]);
 assert.ok(nodes.some(node=>node.className==="friction-title-details"));
 assert.ok(nodes.some(node=>node.tagName==="h3"&&node.className==="friction-title-clamped"));
 assert.ok(nodes.some(node=>node.className==="friction-full-title"&&node.textContent===title));
 const fields=nodes.find(node=>node.className==="friction-report-fields");
 assert.equal(fields.tagName,"div","disclosures use a neutral container, not a malformed definition list");
});

test("keyboard scroll focus follows expanded report overflow across viewport resize",async()=>{
 const body=Array.from({length:16},(_,i)=>`ERR ${i+1}: /fx.js:${i+1}`).join("\n");
 const app=harness({fetcher:async()=>({ok:true,json:async()=>payload([report("fr-00000004",{details:body})])})});
 await app.inbox.refresh();
 const nodes=allNodes(app.elements["friction-reports"]),detailBody=nodes.find(node=>node.className==="friction-detail-body"&&node.textContent===body),details=nodes.find(node=>node.tagName==="details"&&node.className==="friction-detail"&&node.children.includes(detailBody));
 details.open=true;detailBody.clientHeight=240;detailBody.scrollHeight=336;
 await details.handlers.toggle();
 assert.equal(detailBody.getAttribute("tabindex"),"0");assert.equal(detailBody.getAttribute("role"),"group");assert.equal(detailBody.getAttribute("aria-label"),"Details report text");
 detailBody.clientHeight=336;app.handlers.resize();
 assert.equal(detailBody.getAttribute("tabindex"),undefined,"landscape-sized viewport removes the unnecessary tab stop");
 assert.equal(detailBody.getAttribute("role"),undefined);assert.equal(detailBody.getAttribute("aria-label"),undefined);
 detailBody.clientHeight=240;app.handlers.resize();
 assert.equal(detailBody.getAttribute("tabindex"),"0","portrait-sized viewport restores keyboard access to scrolling content");
 assert.equal(detailBody.getAttribute("role"),"group");assert.equal(detailBody.getAttribute("aria-label"),"Details report text");
 details.open=false;await details.handlers.toggle();
 assert.equal(detailBody.getAttribute("tabindex"),undefined,"collapsed details do not leave a hidden tab stop");
 assert.equal(detailBody.getAttribute("role"),undefined);assert.equal(detailBody.getAttribute("aria-label"),undefined);
});

test("All / History labels dispositions separately from the still-open source status",async()=>{
 const records=[
  report("fr-00000001",{disposition:"tracked_in_linear",reference:"FLEET-999999",verified:true}),
  report("fr-00000002",{disposition:"resolved",reference:"0123456789abcdef0123456789abcdef01234567",verified:true}),
  report("fr-00000003",{disposition:"duplicate",reference:"fr-00000001"}),
  report("fr-00000004",{disposition:"no_action_needed"})
 ];
 const calls=[],app=harness({fetcher:async(url,options)=>{calls.push([url,options.method]);const view=url.includes("view=all")?"all":"triage";return {ok:true,json:async()=>payload(view==="all"?records:[],{view,state:view==="all"?"ready":"empty"})}}});
 await app.inbox.refresh();
 assert.equal(app.elements["friction-status"].textContent,"No local friction reports need triage.");
 await app.elements["friction-view-all"].handlers.click();
 assert.deepEqual(calls.map(([url,method])=>[url,method]),[["/api/friction-reports?view=triage","GET"],["/api/friction-reports?view=all","GET"]]);
 assert.equal(app.elements["friction-view-all"].getAttribute("aria-pressed"),"true");
 const cards=allNodes(app.elements["friction-reports"]);
 for(const text of ["Tracked in Linear · still open · FLEET-999999","Resolved · verified fix · 0123456789abcdef0123456789abcdef01234567","Duplicate · fr-00000001","No action needed","Source status: Open"]){assert.ok(cards.some(node=>node.textContent.includes(text)),"missing "+text)}
 assert.match(app.elements["friction-status"].textContent,/4 reports in history/);
});

test("history pagination uses the read-only cursor and appends the next bounded page",async()=>{
 const first=Array.from({length:100},(_,i)=>report("fr-"+i.toString(16).padStart(8,"0"))),last=report("fr-000000ff"),calls=[];
 const app=harness({fetcher:async(url,options)=>{calls.push([url,options.method]);const second=url.includes("cursor=page_cursor");return {ok:true,json:async()=>second?payload([last],{view:"all"}):payload(first,{view:"all",has_more:true,next_cursor:"page_cursor"})}}});
 await app.elements["friction-view-all"].handlers.click();
 assert.equal(app.elements["friction-reports"].children.length,100);
 assert.equal(app.elements["friction-more"].hidden,false);
 app.documentRef.activeElement=app.elements["friction-more"];
 await app.inbox.loadMore();
 assert.equal(app.elements["friction-reports"].children.length,101);
 assert.deepEqual(calls.map(([url,method])=>[url,method]),[["/api/friction-reports?view=all","GET"],["/api/friction-reports?view=all&cursor=page_cursor","GET"]]);
 assert.equal(app.elements["friction-more"].hidden,true);
 assert.equal(app.elements["friction-status"].focused,true,"focus should move to the completion status when the focused Load more button disappears");
});

test("an empty later page keeps accumulated rows and labels them as previously loaded",async()=>{
 const first=Array.from({length:100},(_,i)=>report("fr-"+i.toString(16).padStart(8,"0"))),calls=[];
 const app=harness({fetcher:async(url,options)=>{
  calls.push([url,options.method]);
  const later=url.includes("cursor=page_cursor");
  return {ok:true,json:async()=>later?payload([],{view:"triage",state:"empty"}):payload(first,{view:"triage",has_more:true,next_cursor:"page_cursor"})};
 }});
 await app.inbox.refresh();
 assert.equal(app.elements["friction-reports"].children.length,100,"first page did not render: "+app.elements["friction-status"].textContent+"; calls="+JSON.stringify(calls));
 await app.inbox.loadMore();
 assert.equal(app.elements["friction-reports"].children.length,100,"empty append must retain rows loaded from the earlier page");
 assert.equal(app.elements["friction-status"].textContent,"Showing 100 previously loaded reports needing triage. End of results; refresh to update. Later pages are not checked automatically; refresh to update.");
 assert.doesNotMatch(app.elements["friction-status"].textContent,/No local friction report/);
 assert.deepEqual(calls,[["/api/friction-reports?view=triage","GET"],["/api/friction-reports?view=triage&cursor=page_cursor","GET"]]);
});

test("an unavailable later page clears accumulated rows in triage and history",async()=>{
 const first=Array.from({length:100},(_,i)=>report("fr-"+i.toString(16).padStart(8,"0")));
 for(const view of ["triage","all"]){
  const app=harness({fetcher:async(url)=>{
   const requestedView=url.includes("view=all")?"all":"triage",later=url.includes("cursor=page_cursor");
   const value=later?payload([],{view:requestedView,state:"unavailable"}):payload(first,{view:requestedView,has_more:true,next_cursor:"page_cursor"});
   return {ok:true,json:async()=>value};
  }});
  if(view==="all")await app.elements["friction-view-all"].handlers.click();
  else await app.inbox.refresh();
  assert.equal(app.elements["friction-reports"].children.length,100,view+" first page should render before the unavailable response");
  await app.inbox.loadMore();
  assert.equal(app.elements["friction-reports"].children.length,0,view+" must clear earlier cards when the source becomes unavailable");
  assert.equal(app.elements["friction-status"].textContent,"Report source unavailable; no reports are shown.");
 }
});

test("polling restores the first page after an unavailable later page",async()=>{
 const first=Array.from({length:100},(_,i)=>report("fr-"+i.toString(16).padStart(8,"0")));
 const app=harness({timers:true,fetcher:async url=>({ok:true,json:async()=>url.includes("cursor=")?payload([],{state:"unavailable"}):payload(first,{has_more:true,next_cursor:"page_cursor"})})});
 app.inbox.start();await new Promise(resolve=>setImmediate(resolve));
 assert.equal(app.elements["friction-reports"].children.length,100);
 await app.inbox.loadMore();assert.equal(app.elements["friction-reports"].children.length,0);
 const [id,{handler}]=app.pendingTimers.entries().next().value;app.pendingTimers.delete(id);await handler();
 assert.equal(app.elements["friction-reports"].children.length,100);
 assert.match(app.elements["friction-status"].textContent,/100 reports needing triage/);
 app.inbox.stop();
});

test("paged results remain explicitly historical when only a later page changes",async()=>{
 const first=Array.from({length:100},(_,i)=>report("fr-"+i.toString(16).padStart(8,"0")));
 const older=[report("fr-00000100"),report("fr-00000101")];let changed=false;
 const app=harness({timers:true,fetcher:async url=>({ok:true,json:async()=>url.includes("cursor=")?
  payload(changed?older.slice(1):older):payload(first,{has_more:true,next_cursor:"page_cursor"})})});
 app.inbox.start();await new Promise(resolve=>setImmediate(resolve));await app.inbox.loadMore();
 assert.equal(app.elements["friction-reports"].children.length,102);
 changed=true;
 for(let i=0;i<2;i++){const [id,{handler}]=app.pendingTimers.entries().next().value;app.pendingTimers.delete(id);await handler()}
 assert.match(app.elements["friction-status"].textContent,/102 previously loaded reports needing triage/);
 assert.match(app.elements["friction-status"].textContent,/Later pages are not checked automatically; refresh to update/);
 await app.inbox.refresh();assert.equal(app.elements["friction-reports"].children.length,100);
 await app.inbox.loadMore();assert.equal(app.elements["friction-reports"].children.length,101);
 app.inbox.stop();
});

test("partial or unavailable disposition data stays visible and never implies caught up",async()=>{
 const row=report(),app=harness({fetcher:async()=>({ok:true,json:async()=>payload([row],{state:"partial",omitted:1,dispositions_state:"unavailable"})})});
 await app.inbox.refresh();
 assert.equal(app.elements["friction-reports"].children.length,1);
 assert.match(app.elements["friction-status"].textContent,/disposition ledger unavailable; no reports were filtered from triage/);
 assert.match(app.elements["friction-status"].textContent,/view may be incomplete/);
 assert.ok(allNodes(app.elements["friction-reports"]).some(node=>node.textContent==="Needs triage"));
 const unavailable=harness({fetcher:async()=>({ok:true,json:async()=>payload([],{state:"unavailable"})})});
 await unavailable.inbox.refresh();
 assert.equal(unavailable.elements["friction-reports"].children.length,0);
 assert.match(unavailable.elements["friction-status"].textContent,/source unavailable; no reports are shown/);
});

test("a changed SQLite source is labeled pending sync while known reports stay visible",async()=>{
 const app=harness({fetcher:async()=>({ok:true,json:async()=>payload([report()],{state:"partial",source_pending:true})})});
 await app.inbox.refresh();
 assert.equal(app.elements["friction-reports"].children.length,1);
 assert.match(app.elements["friction-status"].textContent,/local report source changed since SQLite sync/);
 assert.match(app.elements["friction-status"].textContent,/new or updated entries may be missing/);
 assert.match(app.elements["friction-status"].textContent,/view may be incomplete/);
});

test("clears displayed reports on offline and failed refresh",async()=>{
 let fail=false;
 const app=harness({fetcher:async()=>{if(fail)throw Error("offline");return {ok:true,json:async()=>payload([report()])}}});
 await app.inbox.refresh();assert.equal(app.elements["friction-reports"].children.length,1);
 app.handlers.offline();assert.equal(app.elements["friction-reports"].children.length,0);
 assert.match(app.elements["friction-status"].textContent,/No cached/);
 app.navigatorRef.onLine=true;app.elements["dashboard-shell"].hidden=false;app.elements["dashboard-shell"].isConnected=true;
 fail=true;await app.inbox.refresh();
 assert.equal(app.elements["friction-reports"].children.length,0);
 assert.match(app.elements["friction-status"].textContent,/No cached entries/);
});

test("invalid responses clear prior items and malformed or over-limit entries are explicit",async()=>{
 let value=payload([report()]);const app=harness({fetcher:async()=>({ok:true,json:async()=>value})});
 await app.inbox.refresh();assert.equal(app.elements["friction-reports"].children.length,1);
 value={...payload([]),state:"unexpected"};await app.inbox.refresh();
 assert.equal(app.elements["friction-reports"].children.length,0);
 assert.match(app.elements["friction-status"].textContent,/unavailable/);
 value={...payload([report()],{state:"partial"}),source_pending:"yes"};await app.inbox.refresh();
 assert.equal(app.elements["friction-reports"].children.length,0);
 assert.match(app.elements["friction-status"].textContent,/unavailable/);
 value=payload([report()],{state:"partial",skipped:2,omitted:3});await app.inbox.refresh();
 assert.match(app.elements["friction-status"].textContent,/2 malformed entries were skipped/);
 assert.match(app.elements["friction-status"].textContent,/3 older or over-limit reports were omitted/);
});

test("accepts a maximum-length Unicode field by code point",async()=>{
 const title="🙂".repeat(512),app=harness({fetcher:async()=>({ok:true,json:async()=>payload([report("fr-1234abcd",{title})])})});
 await app.inbox.refresh();
 assert.equal(app.elements["friction-reports"].children.length,1);
 assert.equal(allNodes(app.elements["friction-reports"]).some(node=>node.tagName==="h3"&&node.textContent===title),true);
});

test("a late report response cannot refill the inbox after the page is hidden",async()=>{
 let resolveResponse;
 const app=harness({fetcher:()=>new Promise(resolve=>{resolveResponse=resolve})});
 const pending=app.inbox.refresh();await Promise.resolve();
 app.documentRef.visibilityState="hidden";app.documentHandlers.visibilitychange();
 resolveResponse({ok:true,json:async()=>payload([report("fr-1234abcd",{title:"Late fixture"})])});
 await pending;assert.equal(app.elements["friction-reports"].children.length,0);
 assert.match(app.elements["friction-status"].textContent,/No cached/);
});

test("visible inbox polls for new reports, preserves open details, and stops on hide",async()=>{
 let rows=[report("fr-00000001")],calls=0;
 const app=harness({timers:true,fetcher:async()=>{calls++;return {ok:true,json:async()=>payload(rows)}}});
 app.inbox.start();await new Promise(resolve=>setImmediate(resolve));
 assert.equal(app.elements["friction-reports"].children.length,1);
 const poll=async()=>{assert.equal(app.pendingTimers.size,1);const [id,{handler,delay}]=app.pendingTimers.entries().next().value;assert.equal(delay,15000);app.pendingTimers.delete(id);await handler()};
 rows=[report("fr-00000002"),...rows];
 await poll();assert.equal(calls,2);assert.equal(app.elements["friction-reports"].children.length,2);
 const list=app.elements["friction-reports"],existing=list.children[0];
 list.querySelector=selector=>selector==="details[open]"?{}:null;
 rows=[report("fr-00000003"),...rows];
 await poll();assert.equal(list.children[0],existing,"quiet refresh must preserve expanded details");
 assert.match(app.elements["friction-status"].textContent,/New inbox results are available/);
 await app.inbox.refresh();assert.equal(list.children.length,3,"explicit refresh adopts new results");
 app.documentRef.visibilityState="hidden";app.documentHandlers.visibilitychange();
 assert.equal(app.pendingTimers.size,0);assert.equal(list.children.length,0);
 assert.match(app.elements["friction-status"].textContent,/No cached/);
});

test("background refresh cannot replace a later filter or refill a locked view",async()=>{
 let pending,calls=0;
 const app=harness({timers:true,fetcher:async url=>{
  calls++;if(calls===2)return new Promise(resolve=>{pending=resolve});
  return {ok:true,json:async()=>payload([report()],{view:url.includes("view=all")?"all":"triage"})};
 }});
 app.inbox.start();await new Promise(resolve=>setImmediate(resolve));
 const [id,{handler}]=app.pendingTimers.entries().next().value;app.pendingTimers.delete(id);
 const polling=handler();await Promise.resolve();
 await app.elements["friction-view-all"].handlers.click();
 pending({ok:true,json:async()=>payload([report("fr-00000009")])});await polling;
 assert.equal(app.elements["friction-view-all"].getAttribute("aria-pressed"),"true");
 assert.ok(!allNodes(app.elements["friction-reports"]).some(node=>node.textContent==="fr-00000009"));
 app.inbox.stop();assert.equal(app.elements["friction-reports"].children.length,0);
});

test("dashboard links the read-only panel without adding it to offline caches or write controls",()=>{
 const staticDir=path.join(__dirname,"../internal/dashboard/static"),html=fs.readFileSync(path.join(staticDir,"index.html"),"utf8"),worker=fs.readFileSync(path.join(staticDir,"sw.js"),"utf8"),script=fs.readFileSync(path.join(staticDir,"friction-inbox.js"),"utf8"),css=fs.readFileSync(path.join(staticDir,"friction-inbox.css"),"utf8");
 assert.match(html,/<link rel="stylesheet" href="\/friction-inbox\.css">/);
 assert.match(html,/<script src="\/friction-inbox\.js" defer><\/script>/);
 assert.match(html,/id="friction-inbox"/);assert.match(html,/id="friction-view-triage"/);assert.match(html,/id="friction-view-all"/);
 assert.doesNotMatch(html,/id="friction-(?:disposition-save|mark-resolved|mark-duplicate|mark-tracked)/);
 assert.doesNotMatch(script,/method\s*:\s*["']POST/i);
 assert.match(script,/method:"GET"/);assert.doesNotMatch(worker,/friction-reports/);
 assert.match(html,/role="status" aria-live="polite" tabindex="-1"/);assert.match(css,/grid-template-columns:1fr 1fr/);assert.match(css,/\.friction-view-controls \.clear-button\{min-height:44px\}/);
});

test("search, age and severity survive cursor paging and filtered downloads",async()=>{
 const calls=[],first=Array.from({length:50},(_,i)=>report("fr-"+i.toString(16).padStart(8,"0")));
 const app=harness({fetcher:async url=>{
  calls.push(url);
  return {ok:true,json:async()=>url.includes("cursor=")?payload([report()]):payload(first,{has_more:true,next_cursor:"more"})};
 }});
 await app.inbox.refresh();
 const [search,ages,outcome,downloads]=app.extras[0].children;
 assert.equal(outcome.hidden,true);
 search.value="Sam's 50%_note";
 search.handlers.input();
 search.handlers.keydown({key:"Enter",preventDefault(){}});
 await new Promise(resolve=>setImmediate(resolve));
 ages.children[2].handlers.click();
 await new Promise(resolve=>setImmediate(resolve));
 app.row.children.at(-1).handlers.click();
 await new Promise(resolve=>setImmediate(resolve));
 await app.inbox.loadMore();
 assert.equal(app.elements["friction-reports"].children.length,51);
 const params=url=>Object.fromEntries(new URL(url,"http://local").searchParams);
 const filters={view:"triage",age:"stale",severity:"hard_blocker",q:search.value};
 assert.deepEqual(params(calls.at(-1)),{...filters,cursor:"more"});
 downloads.children[1].handlers.click();
 assert.deepEqual(params(app.downloads[0]),{...filters,format:"csv"});
 app.inbox.stop();
 assert.equal(search.value,"");
 assert.equal(downloads.children[1].disabled,true);
});
