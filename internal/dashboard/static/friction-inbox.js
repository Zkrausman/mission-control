"use strict";
(function(root){
 function createFrictionInbox({documentRef=root.document,windowRef=root,fetcher=(...args)=>root.fetch(...args),navigatorRef=root.navigator,MutationObserverRef=root.MutationObserver}={}){
  const shell=documentRef?.getElementById("dashboard-shell");
  const list=documentRef?.getElementById("friction-reports");
  const status=documentRef?.getElementById("friction-status");
  const refreshButton=documentRef?.getElementById("friction-refresh");
  const triageButton=documentRef?.getElementById("friction-view-triage");
  const allButton=documentRef?.getElementById("friction-view-all");
  const serviceFilters=documentRef?.getElementById("friction-service-filters");
  const workaroundButton=documentRef?.getElementById("friction-filter-workaround");
  const moreButton=documentRef?.getElementById("friction-more");
  const history=documentRef?.getElementById("friction-history");
  const currentSlot=documentRef?.getElementById("friction-current");
  const historySlot=documentRef?.getElementById("friction-history-content");
  if(!shell||!list||!status||!refreshButton||!triageButton||!allButton||!serviceFilters||!workaroundButton||!moreButton)return {start(){},stop(){},refresh:async()=>{},loadMore:async()=>{}};
  let controller=null,summaryController=null,background=false,epoch=0,started=false,pollTimer=null,fingerprint="",lastValue=null,notice=false,paged=false,activeView="triage",activeService="",hasWorkaround=false,reports=[],nextCursor="",hasMore=false;
  const pollDelay=15000;
  const scrollableDetails=new Map();
  const node=(tag,cls,text)=>{const element=documentRef.createElement(tag);if(cls)element.className=cls;if(text!==undefined)element.textContent=String(text);return element};
  const dashboardIsLocked=()=>typeof dashboardLocked!=="undefined"&&dashboardLocked===true;
  const visible=()=>shell.isConnected&&!shell.hidden&&documentRef.visibilityState==="visible"&&navigatorRef?.onLine!==false&&!dashboardIsLocked();
  function clear(){list.replaceChildren();scrollableDetails.clear()}
  const search=node("input","friction-search"),outcome=node("select","friction-outcome");
  const filters=node("div","friction-tools"),ages=node("div","friction-ages"),downloads=node("div","friction-downloads");
  const hard=node("button","clear-button","Hard blocker");
  let text="",age="all",hardOnly=false,searchTimer=null;
  const extended=()=>!!(text||age!=="all"||hardOnly||outcome.value);
  function parameters(cursor=""){
   const q=new URLSearchParams({view:activeView});
   if(activeService)q.set("service",activeService);
   if(hasWorkaround)q.set("workaround","present");
   if(hardOnly)q.set("severity","hard_blocker");
   if(text)q.set("q",text);
   if(age!=="all")q.set("age",age);
   if(activeView==="all"&&outcome.value)q.set("status",outcome.value);
   if(cursor)q.set("cursor",cursor);
   return q;
  }
  function applySearch(){
   clearTimeout(searchTimer);searchTimer=null;
   if(!visible())return;
   text=search.value.trim();
   if(controller){controller.abort();controller=null;epoch++}
   return load();
  }
  search.type="search";search.maxLength=128;search.placeholder="Search reports";search.autocomplete="off";
  search.setAttribute("aria-label","Search friction reports");
  search.addEventListener("input",()=>{
   clearTimeout(searchTimer);
   searchTimer=setTimeout(applySearch,250);
   setBusy(true);
  });
  search.addEventListener("keydown",event=>{if(event.key==="Enter"){event.preventDefault();applySearch()}});
  ages.setAttribute("role","group");ages.setAttribute("aria-label","Report age");
  for(const [value,label] of [["all","Any age"],["active","≤ 14 days"],["stale","> 14 days"]]){
   const button=node("button","clear-button",label);
   button.type="button";button.dataset.age=value;
   button.addEventListener("click",()=>{age=value;setFilterButtons();load()});
   ages.append(button);
  }
  outcome.setAttribute("aria-label","History disposition");
  for(const [value,label] of [["","All dispositions"],["triage","Needs triage"],["tracked_in_linear","Tracked in Linear"],["resolved","Resolved"],["duplicate","Duplicate"],["no_action_needed","No action needed"]]){
   const option=node("option","",label);option.value=value;outcome.append(option);
  }
  outcome.addEventListener("change",()=>load());
  hard.type="button";
  hard.addEventListener("click",()=>{hardOnly=!hardOnly;hasWorkaround=false;setFilterButtons();load()});
  downloads.append(node("span","","Export · up to 1,000"));
  for(const format of ["csv","json"]){
   const button=node("button","clear-button",format.toUpperCase());
   button.type="button";button.setAttribute("aria-label","Export matching reports as "+format.toUpperCase());
   button.addEventListener("click",()=>{
    if(!visible()||!lastValue||lastValue.state==="unavailable"||searchTimer!==null)return;
    const q=parameters();q.set("format",format);
    const link=node("a","");link.download="friction-reports."+format;
    link.href="/api/friction-reports?"+q.toString();link.referrerPolicy="no-referrer";link.click();
   });
   downloads.append(button);
  }
  filters.append(search,ages,outcome,downloads);
  serviceFilters.parentElement?.before(filters);
  workaroundButton.textContent="Workaround";
  workaroundButton.parentElement?.append(hard);
  function updateScrollableDetail(details,{description,label}){
   const scrollable=details.open&&description.scrollHeight>description.clientHeight;
   if(scrollable){description.setAttribute("tabindex","0");description.setAttribute("role","group");description.setAttribute("aria-label",label+" report text")}
   else{description.removeAttribute("tabindex");description.removeAttribute("role");description.removeAttribute("aria-label")}
  }
  function syncScrollableDetails(){for(const [details,entry] of scrollableDetails)updateScrollableDetail(details,entry)}
  function setBusy(busy){
   refreshButton.disabled=busy;triageButton.disabled=busy;allButton.disabled=busy;moreButton.disabled=busy||!hasMore;
   for(const button of serviceFilters.querySelectorAll("button"))button.disabled=busy;
   workaroundButton.disabled=hard.disabled=outcome.disabled=busy;
   for(const button of ages.querySelectorAll("button"))button.disabled=busy;
   for(const button of downloads.querySelectorAll("button"))button.disabled=busy||!lastValue||lastValue.state==="unavailable"||searchTimer!==null;
   moreButton.hidden=!hasMore;
  }
  function setViewButtons(){
   outcome.hidden=activeView!=="all";if(outcome.hidden)outcome.value="";
   triageButton.setAttribute("aria-pressed",String(activeView==="triage"));
   if(history&&triageButton.parentElement)triageButton.parentElement.hidden=activeView==="triage";
   if(!history)allButton.setAttribute("aria-pressed",String(activeView==="all"));
  }
  function setFilterButtons(){
   for(const button of serviceFilters.querySelectorAll("button"))button.setAttribute("aria-pressed",String(button.dataset.frictionService===activeService));
   for(const button of ages.querySelectorAll("button"))button.setAttribute("aria-pressed",String(button.dataset.age===age));
   hard.setAttribute("aria-pressed",String(hardOnly));
   workaroundButton.setAttribute("aria-pressed",String(hasWorkaround));
  }
  function stop(){
   clearTimeout(searchTimer);searchTimer=null;text="";search.value="";
   epoch++;
   if(pollTimer!==null){windowRef.clearTimeout?.(pollTimer);pollTimer=null}
   if(controller){controller.abort();controller=null}
   stopSummaryRead();publishSummary(null);
   background=false;started=false;fingerprint="";lastValue=null;notice=false;paged=false;reports=[];nextCursor="";hasMore=false;clear();setBusy(true);
   status.textContent="No cached friction reports are shown.";status.className="section-note friction-state";
  }
  function dispositionLabel(report){
   const reference=report.reference?" · "+report.reference:"";
   switch(report.disposition){
    case "tracked_in_linear":return "Tracked in Linear · still open"+reference;
    case "resolved":return "Resolved · verified fix"+reference;
    case "duplicate":return "Duplicate"+reference;
    case "no_action_needed":return "No action needed";
    default:return "Needs triage";
   }
  }
  function titleMayClamp(value){return Array.from(value).reduce((width,char)=>width+(char.codePointAt(0)>0x2ff?2:1),0)>35}
  function reportCard(report){
   const expandable=titleMayClamp(report.title),item=node("li","friction-report"),heading=node("div","friction-report-heading"),title=node("h3",expandable?"friction-title-clamped":"",report.title);
   heading.append(title,node("span","friction-report-id",report.id));item.append(heading);
   if(expandable){const titleDetails=node("details","friction-title-details");titleDetails.append(node("summary","","Show full title"),node("p","friction-full-title",report.title));item.append(titleDetails)}
   item.append(node("p","friction-report-meta",[report.service||"Service unknown","Source status: Open","Reported "+formatDate(report.created_at)].join(" · ")));
   const disclosure=node("details","friction-report-disclosure");
   disclosure.append(node("summary","","Disposition and evidence"));
   disclosure.append(node("p","friction-disposition",dispositionLabel(report)));
   const hasWorkaround=Boolean(report.workaround&&report.workaround.trim());
   disclosure.append(node("span","friction-severity "+(hasWorkaround?"has-workaround":"hard-blocker"),hasWorkaround?"Workaround":"Hard Blocker · no workaround supplied"));
   const fields=node("div","friction-report-fields");
   for(const [label,value] of [["Intent",report.intent],["Details",report.details],["Workaround",report.workaround]]){
    if(!value)continue;
    const row=node("div","friction-report-detail"),details=node("details","friction-detail"),summary=node("summary","",label),description=node("div","friction-detail-body",value);
    const scrollEntry={description,label};scrollableDetails.set(details,scrollEntry);
    details.addEventListener("toggle",()=>updateScrollableDetail(details,scrollEntry));
    details.append(summary,description);row.append(details);fields.append(row);
   }
   disclosure.append(fields);item.append(disclosure);return item;
  }
  function formatDate(value){const date=new Date(value);return Number.isFinite(date.valueOf())?date.toLocaleString():"Unknown time"}
  function validReport(report){
   const bounded=(item,max)=>typeof item==="string"&&Array.from(item).length<=max;
   if(!report||!bounded(report.id,32)||!/^fr-[0-9a-f]{8}$/.test(report.id)||!bounded(report.created_at,40)||report.status!=="open"||!bounded(report.service||"",80)||!bounded(report.title,512)||!bounded(report.intent,512)||!bounded(report.details,512)||!bounded(report.workaround||"",512))return false;
   const reference=report.reference??"",verified=report.verified??false;
   if(!bounded(reference,128)||typeof verified!=="boolean")return false;
   switch(report.disposition??""){
    case "":return !reference&&!verified;
    case "tracked_in_linear":return verified&&/^FLEET-[1-9][0-9]{0,8}$/.test(reference);
    case "resolved":return verified&&(/^[0-9a-f]{40}$/i.test(reference)||/^https:\/\/github\.com\/Zkrausman\/mission-control\/pull\/[1-9][0-9]{0,8}$/.test(reference));
    case "duplicate":return !verified&&(!reference||/^FLEET-[1-9][0-9]{0,8}$/.test(reference)||/^fr-[0-9a-f]{8}$/.test(reference));
    case "no_action_needed":return !verified&&!reference;
    default:return false;
   }
  }
  function validPayload(value){
   const count=value?.reports?.length,skipped=value?.skipped??0,omitted=value?.omitted??0;
   const counters=Number.isInteger(skipped)&&skipped>=0&&Number.isInteger(omitted)&&omitted>=0;
   const sourcePending=value?.source_pending??false,pendingShape=value?.source_pending===undefined||typeof value.source_pending==="boolean";
   const dispositions=["ready","empty","unavailable"].includes(value?.dispositions_state);
   const partialReason=skipped+omitted>0||value?.dispositions_state==="unavailable"||sourcePending;
   const cursorOK=value?.next_cursor===undefined||typeof value.next_cursor==="string"&&value.next_cursor.length<=256&&/^[A-Za-z0-9_-]*$/.test(value.next_cursor);
   const rowsOK=value&&Array.isArray(value.reports)&&count<=100&&value.reports.every(validReport);
   return value&&["ready","empty","partial","unavailable"].includes(value.state)&&["triage","all"].includes(value.view)&&Number.isInteger(value.count)&&value.count===count&&counters&&pendingShape&&(!sourcePending||value.state==="partial")&&dispositions&&typeof value.has_more==="boolean"&&cursorOK&&(!value.has_more||typeof value.next_cursor==="string"&&value.next_cursor.length>0&&(count===50||count===100))&&(value.has_more||value.next_cursor===undefined||value.next_cursor==="")&&rowsOK&&(value.state!=="partial"||partialReason)&&(value.dispositions_state!=="unavailable"||value.state==="partial"||value.state==="unavailable")&&(value.state!=="ready"||count>0)&&(value.state!=="empty"||count===0)&&(value.state!=="unavailable"||count===0&&!value.has_more);
  }
  function renderReports(){clear();for(const report of reports)list.append(reportCard(report))}
  // Only the unfiltered first page can describe the triage count. No report text
  // or disposition data leaves the inbox through this event.
  function publishSummary(value){
   if(typeof windowRef.dispatchEvent!=="function"||typeof root.CustomEvent!=="function")return;
   const complete=!!value&&["ready","empty"].includes(value.state)&&!value.has_more&&
    !(value.skipped||value.omitted||value.source_pending)&&value.dispositions_state!=="unavailable";
   const detail=value?{state:value.state,count:value.count,hasMore:value.has_more,complete}:null;
   windowRef.dispatchEvent(new root.CustomEvent("mission-friction-summary",{detail}));
  }
  function stopSummaryRead(){if(summaryController){summaryController.abort();summaryController=null}}
  async function readTriageSummary(){
   if(typeof windowRef.dispatchEvent!=="function"||typeof root.CustomEvent!=="function")return;
   stopSummaryRead();
   const request=new AbortController();summaryController=request;
   const timeout=setTimeout(()=>request.abort(),5000);
   try{
    const response=await fetcher("/api/friction-reports?view=triage",{method:"GET",headers:{Accept:"application/json"},cache:"no-store",redirect:"error",signal:request.signal});
    if(!response.ok)throw Error("friction summary unavailable");
    const value=await response.json();
    if(summaryController!==request||request.signal.aborted||!visible())return;
    if(!validPayload(value)||value.view!=="triage")throw Error("invalid friction summary");
    publishSummary(value);
   }catch{if(summaryController===request&&visible())publishSummary(null)}
   finally{clearTimeout(timeout);if(summaryController===request)summaryController=null}
  }
  function renderStatus(value){
   if(value.state==="unavailable"){
    status.textContent="Report source unavailable; no reports are shown.";status.className="section-note friction-state friction-warning";return;
   }
   const count=reports.length,plural=count===1?"":"s",subject=activeView==="triage"?"report"+plural+" needing triage":"report"+plural+" in history";
   const pageCaveat=paged?" Later pages are not checked automatically; refresh to update.":"";
   const messages=[];
   if(value.state==="partial"){
    if(value.skipped)messages.push(value.skipped+" malformed entr"+(value.skipped===1?"y was":"ies were")+" skipped");
    if(value.omitted)messages.push(value.omitted+" older or over-limit report"+(value.omitted===1?" was":"s were")+" omitted");
    if(value.dispositions_state==="unavailable")messages.push("disposition ledger unavailable; no reports were filtered from triage");
    if(value.source_pending)messages.push("local report source changed since SQLite sync; new or updated entries may be missing");
    status.textContent="Partial source. Showing "+count+(paged?" previously loaded ":" ")+subject+(messages.length?"; "+messages.join("; "):"")+". This view may be incomplete."+pageCaveat;
    status.className="section-note friction-state friction-warning";return;
   }
   if(value.state==="empty"){
    status.textContent=count>0?"Showing "+count+" previously loaded "+subject+". End of results; refresh to update."+pageCaveat:activeService||hasWorkaround||extended()?"No friction reports match the selected filters.":activeView==="triage"?"No local friction reports need triage.":"No local friction report history found.";
    status.className="section-note friction-state";return;
   }
   status.textContent="Showing "+count+(paged?" previously loaded ":" ")+subject+(activeService||hasWorkaround||extended()?" matching selected filters":"")+"."+(hasMore?" More reports are available.":"")+pageCaveat;
   status.className="section-note friction-state";
  }
  async function load({cursor="",append=false,quiet=false}={}){
   if(!visible()||append&&(!hasMore||!nextCursor))return;
   if(controller){
    if(quiet||!background)return;
    controller.abort();controller=null;epoch++;
   }
   const requestedView=activeView,requestedService=activeService,requestedWorkaround=hasWorkaround,requestedCursor=append?cursor:"",moreHadFocus=append&&documentRef.activeElement===moreButton,token=++epoch,request=new AbortController();controller=request;if(!quiet)setBusy(true);
   const unfiltered=requestedView==="triage"&&!requestedService&&!requestedWorkaround&&!extended();
   if(!append){
    if(unfiltered)stopSummaryRead();
    else readTriageSummary();
   }
   background=quiet;
   if(!append&&!quiet){reports=[];nextCursor="";hasMore=false;fingerprint="";lastValue=null;notice=false;paged=false;clear()}
   if(!quiet){status.textContent="Refreshing owner-only friction reports…";status.className="section-note friction-state"}
   const timeout=setTimeout(()=>request.abort(),5000);
   try{
    const query=parameters(requestedCursor);
    const response=await fetcher("/api/friction-reports?"+query.toString(),{method:"GET",headers:{Accept:"application/json"},cache:"no-store",redirect:"error",signal:request.signal});
    if(!response.ok)throw Error("friction inbox unavailable");
    const value=await response.json();
    if(token!==epoch||!visible()||request.signal.aborted)return;
    if(!validPayload(value)||value.view!==requestedView||requestedView!==activeView||requestedService!==activeService||requestedWorkaround!==hasWorkaround)throw Error("invalid friction inbox response");
    if(unfiltered&&!append)publishSummary(value);
    const nextFingerprint=JSON.stringify(value);
    if(quiet&&nextFingerprint===fingerprint){
     if(notice&&lastValue){notice=false;renderStatus(lastValue)}
     return;
    }
    if(quiet&&value.state!=="unavailable"&&(paged||list.contains?.(documentRef.activeElement)||list.querySelector?.("details[open]"))){
     if(!notice){notice=true;status.textContent="New inbox results are available. Use Refresh to update the displayed reports.";
      status.className="section-note friction-state friction-warning"}
     return;
    }
    const lostFocus=value.state==="unavailable"&&list.contains?.(documentRef.activeElement);
    if(value.state==="unavailable")reports=[];
    else if(append){const unique=new Map(reports.map(report=>[report.id,report]));for(const report of value.reports)unique.set(report.id,report);reports=Array.from(unique.values())}else reports=value.reports;
    if(value.state==="unavailable"){fingerprint=nextFingerprint;paged=false}
    else if(append)paged=true;else{fingerprint=nextFingerprint;paged=false}
    lastValue=value;notice=false;
    nextCursor=value.next_cursor||"";hasMore=value.has_more;
    renderReports();renderStatus(value);
    if(lostFocus||moreHadFocus&&!hasMore)status.focus?.({preventScroll:true});
   }catch{
    if(token===epoch&&visible()){
     if(unfiltered&&!append)publishSummary(null);
     const lostFocus=list.contains?.(documentRef.activeElement);
     reports=[];nextCursor="";hasMore=false;fingerprint="";lastValue=null;notice=false;paged=false;clear();
     status.textContent="Friction reports are unavailable. No cached entries are shown.";status.className="section-note friction-state friction-warning";
     if(moreHadFocus||lostFocus)status.focus?.({preventScroll:true});
    }
   }finally{
    clearTimeout(timeout);if(controller===request){controller=null;background=false}
    if(token===epoch)setBusy(!visible());
   }
  }
  function changeView(view){
   if(!visible())return Promise.resolve();
   if(view===activeView)return Promise.resolve();
   if(controller&&!background){
    if(!history)return Promise.resolve();
    controller.abort();controller=null;epoch++;
   }
   activeView=view;
   if(history&&currentSlot&&historySlot){
    history.open=view==="all";
    (view==="all"?historySlot:currentSlot).append(list,moreButton);
   }
   setViewButtons();return load()
  }
  function changeService(service){if(controller&&!background||!visible()||service===activeService)return Promise.resolve();activeService=service;setFilterButtons();return load()}
  function toggleWorkaround(){if(controller&&!background||!visible())return Promise.resolve();hardOnly=false;hasWorkaround=!hasWorkaround;setFilterButtons();return load()}
  function loadMore(){if(!hasMore||!nextCursor)return Promise.resolve();return load({cursor:nextCursor,append:true})}
  function sync(){
   if(!visible()){stop();return}
   if(started)return;
   started=true;setBusy(false);load();schedulePoll();
  }
  function schedulePoll(){
   if(!started||!windowRef.setTimeout||pollTimer!==null)return;
   pollTimer=windowRef.setTimeout(async()=>{
    pollTimer=null;
    if(started&&visible())await load({quiet:true});
    if(started&&visible())schedulePoll();
   },pollDelay);
  }
  refreshButton.addEventListener("click",()=>load());
  triageButton.addEventListener("click",()=>changeView("triage"));
  if(history)history.addEventListener("toggle",()=>changeView(history.open?"all":"triage"));
  else allButton.addEventListener("click",()=>changeView("all"));
  serviceFilters.addEventListener("click",event=>{const button=event.target?.closest?.("button[data-friction-service]");if(button)return changeService(button.dataset.frictionService||"")});
  workaroundButton.addEventListener("click",()=>toggleWorkaround());
  moreButton.addEventListener("click",()=>loadMore());
  windowRef.addEventListener?.("offline",stop);
  windowRef.addEventListener?.("online",sync);
  windowRef.addEventListener?.("resize",syncScrollableDetails);
  windowRef.addEventListener?.("pagehide",stop);
  documentRef.addEventListener?.("visibilitychange",sync);
  if(typeof MutationObserverRef==="function")new MutationObserverRef(sync).observe(shell,{attributes:true,attributeFilter:["hidden"]});
  setViewButtons();setFilterButtons();setBusy(true);
  return {start:sync,stop,refresh:()=>load(),loadMore};
 }
 const api={createFrictionInbox};
 if(typeof module==="object"&&module.exports)module.exports=api;
 else createFrictionInbox().start();
})(globalThis);
