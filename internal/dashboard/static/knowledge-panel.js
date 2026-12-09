"use strict";
document.addEventListener("DOMContentLoaded",()=>{
 const get=id=>document.getElementById(id);
 const shell=get("dashboard-shell"),refresh=get("knowledge-refresh"),status=get("knowledge-status"),windowInfo=get("knowledge-window"),summary=get("knowledge-search-summary"),cross=get("knowledge-cross-reviewed"),cards=get("knowledge-providers"),coverage=get("knowledge-coverage"),previous=get("knowledge-previous"),next=get("knowledge-next");
 if(!shell||!refresh||!status||!windowInfo||!summary||!cross||!cards||!coverage||!previous||!next)return;
 const M=MissionKnowledgeUsage,PAGE=4;
 const labels={lexical:"Lexical",semantic:"Semantic",hybrid:"Hybrid",other:"Other",unique_decision_groups:"Unique reviewed decision groups",supported:"Supported",partial:"Partial",unsupported:"Unsupported",reviewed_misses:"Reviewed misses",reused_decision_groups:"Reused decision groups"};
 let view=null,controller=null,epoch=0,timer=null,started=false,readStart=0,page=0,providerStatuses=[];
 const node=(tag,cls,text)=>{const n=document.createElement(tag);if(cls)n.className=cls;if(text!==undefined)n.textContent=String(text);return n};
 const countLabel=n=>n===null||n===undefined?"Unknown":n.toLocaleString();
 const timeLabel=value=>{const t=Date.parse(value);return Number.isFinite(t)?new Date(t).toISOString().replace("T"," ").replace(/\.\d{3}Z$/," UTC").replace(/Z$/," UTC"):"Unknown"};
 const elapsed=()=>performance.now()-readStart;
 const visible=()=>shell.isConnected&&!shell.hidden&&document.visibilityState==="visible"&&!dashboardLocked;
 function values(entries){
  const dl=node("dl","knowledge-values");
  for(const [label,text] of entries){dl.append(node("dt","",label),node("dd","",text))}
  return dl;
 }
 function clear(){
  summary.replaceChildren();cross.replaceChildren();cards.replaceChildren();windowInfo.textContent="";coverage.textContent="Unknown";previous.disabled=true;next.disabled=true;providerStatuses=[];
 }
 function renderCards(){
  cards.replaceChildren();providerStatuses=[];
  if(view?.state!=="ready")return;
  const providers=[...view.snapshot.providers].sort((a,b)=>a.slot-b.slot);
  const pages=Math.max(1,Math.ceil(providers.length/PAGE));page=Math.max(0,Math.min(page,pages-1));
  coverage.textContent=providers.length+" provider slots · page "+(page+1)+" of "+pages;
  previous.disabled=page===0;next.disabled=page===pages-1;
  for(const raw of providers.slice(page*PAGE,(page+1)*PAGE)){
   const p=M.provider(raw),card=node("article","knowledge-card"),heading=node("div","knowledge-heading"),fresh=node("span","freshness unknown","Unknown");
   heading.append(node("h3","","Provider "+p.slot),fresh);providerStatuses.push({raw,fresh});card.append(heading,node("p","secondary-cell","Observed · "+timeLabel(p.observed_at)));
   card.append(node("h4","","Searches by mode"),values([...M.MODES.map(mode=>[labels[mode],countLabel(p.searches[mode])]),["Total",countLabel(p.searchTotal)]]));
   card.append(node("h4","","Reviewed decision groups"),values(M.REVIEW_FIELDS.map(key=>[labels[key],countLabel(p.reviewed[key])])));
   card.append(node("h4","","Search latency"),values([["p95",p.latency===null?"Unknown":String(p.latency)+" ms"],["Measured samples",countLabel(p.latencySamples)]]));
   cards.append(card);
  }
  update();
 }
 function render(){
  clear();if(view?.state!=="ready"){update();return}
  const s=view.snapshot;
  windowInfo.textContent=(s.synthetic?"SYNTHETIC DEMO · ":"SUPPLIED AGGREGATES · ")+"Window "+timeLabel(s.window.start)+" – "+timeLabel(s.window.end)+" · Exported "+timeLabel(s.generated_at);
  summary.append(values(M.aggregateSearches(s.providers).map(row=>[labels[row.mode],countLabel(row.count)+" · "+row.known+"/"+row.total+" slots observed"])));
  if(s.reviewed_across_providers){
   const counts=M.reviewCounts(s.reviewed_across_providers);
   cross.append(values(M.REVIEW_FIELDS.map(key=>[labels[key],countLabel(counts[key])])));
  }else cross.append(node("p","secondary-cell","Unknown — cross-provider group deduplication was not supplied. Per-provider groups are not summed."));
  renderCards();
 }
 function update(){
  if(!visible())return;
  const age=M.freshness(view,elapsed());
  status.textContent=view?.state==="ready"?(age==="fresh"?"Fresh reporting window":age==="stale"?"Stale reporting window":"Reporting freshness unknown")+" · last read "+timeLabel(view.read_at):view?.reason||"Knowledge usage unavailable · no observations displayed";
  status.className="section-note freshness "+age;
  for(const {raw,fresh} of providerStatuses){
   const f=M.providerFreshness(raw,view,elapsed());
   fresh.textContent=f==="fresh"?"Fresh":f==="stale"?"Stale":"Observation age unknown";fresh.className="freshness "+f;
  }
 }
 async function load(){
  if(!visible()||controller)return;
  const request=new AbortController(),token=epoch,start=performance.now();controller=request;refresh.disabled=true;
  const timeout=setTimeout(()=>request.abort(),5000);
  try{
   const response=await fetch("/api/knowledge-usage",{cache:"no-store",redirect:"error",signal:request.signal});
   if(!response.ok)throw Error("Knowledge usage unavailable");
   const received=await response.json();
   if(token!==epoch||!visible())return;
   if(request.signal.aborted)throw Error("Knowledge usage timeout");
   view=received;readStart=start;page=0;render();
  }catch{
   if(token===epoch&&visible()){view=null;clear();update()}
  }finally{
   clearTimeout(timeout);if(controller===request)controller=null;
   if(visible())refresh.disabled=false;
  }
 }
 function stop(){
  epoch++;if(controller){controller.abort();controller=null}
  view=null;started=false;if(timer!==null){clearInterval(timer);timer=null}
  clear();status.textContent="Knowledge usage unavailable";status.className="section-note freshness unknown";
 }
 function sync(){
  if(!visible()){stop();return}
  if(started)return;
  started=true;refresh.disabled=false;timer=setInterval(update,5000);load();
 }
 refresh.addEventListener("click",load);
 previous.addEventListener("click",()=>{if(page>0){page--;renderCards()}});
 next.addEventListener("click",()=>{page++;renderCards()});
 new MutationObserver(sync).observe(shell,{attributes:true,attributeFilter:["hidden"]});
 window.addEventListener("offline",stop);window.addEventListener("pagehide",stop);document.addEventListener("visibilitychange",sync);
 sync();
});
