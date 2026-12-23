"use strict";
(function(){
 const get=id=>document.getElementById(id),shell=get("dashboard-shell"),section=get("gelt-health"),status=get("gelt-health-status"),content=get("gelt-health-content");
 if(!shell||!section||!status||!content)return;
 let view=null,readStart=0,controller=null,epoch=0,timer=null,started=false;
 const node=(tag,cls,text)=>{const n=document.createElement(tag);if(cls)n.className=cls;if(text!==undefined)n.textContent=String(text);return n};
 const date=value=>{const d=new Date(value);return Number.isFinite(d.valueOf())?d.toLocaleString():"Unknown"};
 const title=value=>value.replaceAll("_"," ").replace(/^./,c=>c.toUpperCase());
 const count=value=>value===null?"Unknown":value.toLocaleString();
 const page=section.closest("[data-dashboard-page]");
 const visible=()=>!page?.hidden&&shell.isConnected&&!shell.hidden&&section.isConnected&&!section.hidden&&document.visibilityState==="visible"&&!dashboardLocked;
 async function body(response,signal){
  if(!response.body)throw Error("Summary unavailable");
  const reader=response.body.getReader(),decoder=new TextDecoder("utf-8",{fatal:true});let size=0,text="",bodyEnded=false;
  try{while(true){const result=await reader.read();if(signal.aborted)throw Error("Summary unavailable");if(result.done){bodyEnded=true;break}size+=result.value.byteLength;if(size>32768)throw Error("Summary unavailable");text+=decoder.decode(result.value,{stream:true})}return text+decoder.decode()}
  finally{if(!bodyEnded){try{await reader.cancel()}catch{}}reader.releaseLock()}
 }
 function addRows(parent,rows){
  const list=node("dl","gelt-health-values");for(const [name,value] of rows){const row=node("div",""),term=node("dt","",name),desc=node("dd","",value);row.append(term,desc);list.append(row)}parent.append(list);
 }
 function clear(){content.replaceChildren();status.textContent="Gelt health unavailable"}
 function render(){
  content.replaceChildren();if(!view)return;
  if(view.state!=="ready"){status.textContent=view.state==="disabled"?"Gelt health input not configured":"Configured Gelt health summary unavailable or invalid";return}
  const age=MissionGeltHealth.freshness(view,performance.now()-readStart);
  status.textContent=(view.synthetic?"Synthetic demo · ":"")+title(age)+" summary";
  const grid=node("div","gelt-health-grid"),control=node("section","coordination-card"),journal=node("section","coordination-card"),c=view.control,j=view.journal;
  control.append(node("h3","","Caller-supplied recorded control"));journal.append(node("h3","","Caller supplied journal aggregates"));
  addRows(control,[["State",title(c.state)],["Initialized",c.initialized===null?"Unknown":c.initialized?"Yes":"No"],["Breaker",title(c.breaker)],["Lockout",title(c.lockout)],["Reconciliation",title(c.reconciliation)],["Consistent",c.consistent===null?"Unknown":c.consistent?"Yes":"No"],["Observed",date(c.observedAt)]]);
  addRows(journal,[["Journal summary",title(j.state)],["Entries",count(j.entries)],["Observations",count(j.observations)],["Risk within limits",count(j.riskWithinLimits)],["Risk limit exceeded",count(j.riskLimitExceeded)],["Risk unavailable",count(j.riskUnavailable)],["Breaker clear",count(j.breakerClear)],["Breaker halted",count(j.breakerHalted)],["Breaker unavailable",count(j.breakerUnavailable)],["Observed",date(j.observedAt)]]);
  grid.append(control,journal);content.append(grid,node("p","section-note","Generated "+date(view.generatedAt)+" · read "+date(view.readAt)+" · "+age+" · control: caller supplied recorded local control · journal: caller supplied analytical aggregates."));
 }
 async function load(){
  if(!visible()||controller)return;
  const token=epoch,request=new AbortController(),start=performance.now();controller=request;const timeout=setTimeout(()=>request.abort(),5000);
  try{
   const response=await fetch("/api/gelt-health",{method:"GET",headers:{Accept:"application/json"},cache:"no-store",redirect:"error",signal:request.signal});
   if(!response.ok)throw Error("Summary unavailable");
   const received=MissionGeltHealth.parse(JSON.parse(await body(response,request.signal)));
   if(token!==epoch||!visible()||request.signal.aborted)return;
   view=received;readStart=start;render();
  }catch{if(token===epoch&&visible()){view=null;clear()}}
  finally{clearTimeout(timeout);if(controller===request)controller=null}
 }
 function stop(){epoch++;if(controller){controller.abort();controller=null}view=null;started=false;if(timer!==null){clearInterval(timer);timer=null}clear()}
 function sync(){if(!visible()){stop();return}if(started)return;started=true;timer=setInterval(()=>{if(view?.state==="ready")render()},5000);load()}
 new MutationObserver(sync).observe(shell,{attributes:true,attributeFilter:["hidden"]});
 new MutationObserver(sync).observe(section,{attributes:true,attributeFilter:["hidden"]});
 if(page)new MutationObserver(sync).observe(page,{attributes:true,attributeFilter:["hidden"]});
 window.addEventListener("offline",stop);window.addEventListener("online",sync);window.addEventListener("pagehide",stop);window.addEventListener("pageshow",sync);document.addEventListener("visibilitychange",sync);sync();
})();
