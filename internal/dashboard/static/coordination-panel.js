"use strict";
(function(){
 const get=id=>document.getElementById(id);
 const shell=get("dashboard-shell"),refresh=get("coordination-refresh"),active=get("coordination-active"),queue=get("coordination-queue"),history=get("coordination-history");
 const status=get("coordination-status"),leaseState=get("coordination-lease"),memory=get("coordination-memory"),memoryValues=get("coordination-memory-values"),memoryReasons=get("coordination-memory-reasons");
 const queueCount=get("coordination-queue-count"),historyCount=get("coordination-history-count"),newer=get("coordination-newer"),older=get("coordination-older");
 if(!shell||!refresh||!active||!queue||!history||!status||!leaseState||!memory||!memoryValues||!memoryReasons||!queueCount||!historyCount||!newer||!older)return;
 const PAGE=10;
 let view=null,readStart=0,controller=null,epoch=0,timer=null,started=false,page=0;
 const node=(tag,cls,text)=>{const n=document.createElement(tag);if(cls)n.className=cls;if(text!==undefined)n.textContent=String(text);return n};
 const date=value=>{const d=new Date(value);return Number.isFinite(d.valueOf())?d.toLocaleString():"Unknown"};
 const elapsed=()=>performance.now()-readStart;
 const visible=()=>shell.isConnected&&!shell.hidden&&document.visibilityState==="visible"&&!dashboardLocked;
 function details(job){
  const d=node("details","coordination-events"),summary=node("summary","",job.events.length+" recorded events");d.append(summary);
  const list=node("ol","");
  for(const event of job.events)list.append(node("li","",event.state+" · "+date(event.at)+(event.lease_until?" · lease until "+date(event.lease_until):"")));
  d.append(list);return d;
 }
 function record(job,position){
  const row=node("li","coordination-record");
  const title=node("div","coordination-job-title");
  title.append(node("strong","",position?position+". "+job.label:job.label),node("span","status-pill status-neutral",job.state));
  row.append(title,node("small","secondary-cell",job.id+" · "+(job.requested_mib?job.requested_mib+" MiB requested (estimate)":"Requested memory unknown")),details(job));return row;
 }
 function clearRecords(){
  active.replaceChildren();queue.replaceChildren();history.replaceChildren();queueCount.textContent="Unknown";historyCount.textContent="Unknown";newer.disabled=true;older.disabled=true;
 }
 function renderHistory(){
  history.replaceChildren();
  const rows=view?.state==="ready"?view.history||[]:[];
  const pages=Math.max(1,Math.ceil(rows.length/PAGE));page=Math.min(page,pages-1);
  for(const job of rows.slice(page*PAGE,(page+1)*PAGE))history.append(record(job,0));
  if(view?.state==="ready"&&!rows.length)history.append(node("li","secondary-cell","No terminal observations recorded"));
  historyCount.textContent=view?.state==="ready"?rows.length+" terminal · page "+(page+1)+" of "+pages:"Unknown";
  newer.disabled=page===0;older.disabled=page===pages-1;
 }
 function renderRecords(){
  clearRecords();if(view?.state!=="ready")return;
  if(view.active){
   const list=node("ul","coordination-record-list");list.append(record(view.active,0));active.append(list,node("p","secondary-cell","Recorded lease until "+date(view.active.lease_until)));
  }
  const rows=view.queue||[];
  for(const [i,job] of rows.slice(0,PAGE).entries())queue.append(record(job,i+1));
  if(!rows.length)queue.append(node("li","secondary-cell","No queued requests in this read"));
  queueCount.textContent=rows.length+" queued"+(rows.length>PAGE?" · first "+PAGE+" shown; local status lists all":"");
  renderHistory();
 }
 function update(){
  if(!visible())return;
  const age=MissionCoordination.viewAge(view,elapsed());
  if(view?.state==="ready")status.textContent=(age==="fresh"?"Last read":"Stale or unverified read")+" · "+date(view.read_at)+" · last ledger change "+date(view.updated_at);
  else status.textContent=view?.reason||"Coordination unavailable · no records shown";
  leaseState.textContent=MissionCoordination.reservationStatus(view,elapsed());
  leaseState.className="job-advice "+(view?.active?.lease_stale||leaseState.textContent.toLowerCase().includes("lease expired")||leaseState.textContent.startsWith("Expired")?"job-warn":"job-unknown");
  const warning=MissionCoordination.memoryWarning(lastPressureSample,pressureAge(lastPressureSample));
  memory.textContent=warning.label;memory.className="job-advice "+({critical:"coordination-critical",caution:"job-warn",unknown:"job-unknown",low_observed:"job-low"})[warning.state];
  memoryValues.textContent="10s PSI · some "+warning.some+" · full "+warning.full;
  memoryReasons.replaceChildren(...warning.reasons.map(r=>node("li","",r)));
 }
 async function load(){
  if(!visible()||controller)return;
  const token=epoch,request=new AbortController(),start=performance.now();controller=request;refresh.disabled=true;
  const timeout=setTimeout(()=>request.abort(),5000);
  try{
   const response=await fetch("/api/coordination",{cache:"no-store",redirect:"error",signal:request.signal});
   if(!response.ok)throw Error("Coordination unavailable");
   const received=await response.json();
   if(token!==epoch||!visible())return;
   if(request.signal.aborted)throw Error("Coordination request timed out");
   view=received;readStart=start;page=0;renderRecords();update();
  }catch{
   if(token===epoch&&visible()){view=null;clearRecords();update()}
  }finally{
   clearTimeout(timeout);if(controller===request)controller=null;
   if(visible())refresh.disabled=false;
  }
 }
 function stop(){
  epoch++;if(controller){controller.abort();controller=null}
  view=null;started=false;if(timer!==null){clearInterval(timer);timer=null}
  clearRecords();status.textContent="Coordination unavailable";leaseState.textContent="Active reservation unknown";
  memory.textContent="Memory pressure unavailable";memoryValues.textContent="";memoryReasons.replaceChildren();
 }
 function sync(){
  if(!visible()){stop();return}
  if(started)return;
  started=true;refresh.disabled=false;timer=setInterval(update,5000);load();
 }
 refresh.addEventListener("click",load);
 newer.addEventListener("click",()=>{if(page>0){page--;renderHistory()}});
 older.addEventListener("click",()=>{page++;renderHistory()});
 new MutationObserver(sync).observe(shell,{attributes:true,attributeFilter:["hidden"]});
 window.addEventListener("offline",stop);window.addEventListener("pagehide",stop);document.addEventListener("visibilitychange",sync);
 sync();
})();
