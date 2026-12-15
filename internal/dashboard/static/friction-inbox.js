"use strict";
(function(root){
 function createFrictionInbox({documentRef=root.document,windowRef=root,fetcher=(...args)=>root.fetch(...args),navigatorRef=root.navigator,MutationObserverRef=root.MutationObserver}={}){
  const shell=documentRef?.getElementById("dashboard-shell");
  const list=documentRef?.getElementById("friction-reports");
  const status=documentRef?.getElementById("friction-status");
  const refreshButton=documentRef?.getElementById("friction-refresh");
  if(!shell||!list||!status||!refreshButton)return {start(){},stop(){},refresh:async()=>{}};
  let controller=null,epoch=0,started=false;
  const node=(tag,cls,text)=>{const element=documentRef.createElement(tag);if(cls)element.className=cls;if(text!==undefined)element.textContent=String(text);return element};
  const dashboardIsLocked=()=>typeof dashboardLocked!=="undefined"&&dashboardLocked===true;
  const visible=()=>shell.isConnected&&!shell.hidden&&documentRef.visibilityState==="visible"&&navigatorRef?.onLine!==false&&!dashboardIsLocked();
  function clear(){list.replaceChildren()}
  function stop(){
   epoch++;
   if(controller){controller.abort();controller=null}
   started=false;clear();status.textContent="No cached friction reports are shown.";status.className="section-note friction-state";
  }
  function reportCard(report){
   const item=node("li","friction-report"),heading=node("div","friction-report-heading"),title=node("h3","",report.title);
   heading.append(title,node("span","friction-report-id",report.id));item.append(heading);
   item.append(node("p","friction-report-meta",[report.service||"Service unknown",report.status,"Reported "+formatDate(report.created_at)].join(" · ")));
   const fields=node("dl","friction-report-fields");
   for(const [label,value] of [["Intent",report.intent],["Details",report.details],["Workaround",report.workaround]]){
    if(!value)continue;
    const row=node("div",""),term=node("dt","",label),description=node("dd","",value);
    row.append(term,description);fields.append(row);
   }
   item.append(fields);return item;
  }
  function formatDate(value){const date=new Date(value);return Number.isFinite(date.valueOf())?date.toLocaleString():"Unknown time"}
  function validPayload(value){
   const bounded=(item,max)=>typeof item==="string"&&Array.from(item).length<=max;
   const count=value?.reports?.length,skipped=value?.skipped??0,omitted=value?.omitted??0;
   const counters=Number.isInteger(skipped)&&skipped>=0&&Number.isInteger(omitted)&&omitted>=0;
   return value&&["ready","empty","partial"].includes(value.state)&&Array.isArray(value.reports)&&count<=100&&counters&&(value.state!=="partial"||skipped+omitted>0)&&value.reports.every(report=>report&&bounded(report.id,32)&&/^fr-[0-9a-f]{8}$/.test(report.id)&&bounded(report.created_at,40)&&report.status==="open"&&bounded(report.service||"",80)&&bounded(report.title,512)&&bounded(report.intent,512)&&bounded(report.details,512)&&bounded(report.workaround||"",512));
  }
  function render(value){
   clear();
   if(!validPayload(value)){status.textContent="Friction reports are unavailable. No cached entries are shown.";status.className="section-note friction-state friction-warning";return}
   for(const report of value.reports)list.append(reportCard(report));
   const count=value.reports.length;
   if(value.state==="empty"&&count===0){status.textContent="No local friction reports yet.";status.className="section-note friction-state";return}
   if(value.state==="partial"){
    const skipped=Number.isInteger(value.skipped)&&value.skipped>0?value.skipped:0;
    const omitted=Number.isInteger(value.omitted)&&value.omitted>0?value.omitted:0,notes=[];
    if(skipped)notes.push(skipped+" malformed entr"+(skipped===1?"y was":"ies were")+" omitted");
    if(omitted)notes.push(omitted+" older or over-limit report"+(omitted===1?" was":"s were")+" omitted");
    status.textContent="Showing "+count+" open report"+(count===1?"":"s")+"; "+notes.join("; ")+".";
    status.className="section-note friction-state friction-warning";return;
   }
   status.textContent=count+" open report"+(count===1?"":"s")+".";
   status.className="section-note friction-state";
  }
  async function load(){
   if(!visible()||controller)return;
   const token=++epoch,request=new AbortController();controller=request;refreshButton.disabled=true;
   status.textContent="Refreshing owner-only friction reports…";status.className="section-note friction-state";
   const timeout=setTimeout(()=>request.abort(),5000);
   try{
    const response=await fetcher("/api/friction-reports",{cache:"no-store",redirect:"error",signal:request.signal});
    if(!response.ok)throw Error("friction inbox unavailable");
    const value=await response.json();
    if(token!==epoch||!visible()||request.signal.aborted)return;
    render(value);
   }catch{
    if(token===epoch&&visible()){clear();status.textContent="Friction reports are unavailable. No cached entries are shown.";status.className="section-note friction-state friction-warning"}
   }finally{
    clearTimeout(timeout);if(controller===request)controller=null;
    if(visible())refreshButton.disabled=false;
   }
  }
  function sync(){
   if(!visible()){stop();return}
   if(started)return;
   started=true;refreshButton.disabled=false;load();
  }
  refreshButton.addEventListener("click",load);
  windowRef.addEventListener?.("offline",stop);
  windowRef.addEventListener?.("online",sync);
  windowRef.addEventListener?.("pagehide",stop);
  documentRef.addEventListener?.("visibilitychange",sync);
  if(typeof MutationObserverRef==="function")new MutationObserverRef(sync).observe(shell,{attributes:true,attributeFilter:["hidden"]});
  return {start:sync,stop,refresh:load};
 }
 const api={createFrictionInbox};
 if(typeof module==="object"&&module.exports)module.exports=api;
 else createFrictionInbox().start();
})(globalThis);
