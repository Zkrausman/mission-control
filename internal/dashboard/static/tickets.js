import {renderRunway} from "./runway.js";
import {flow} from "./vendor/pele-flow.js";

const day=86400000;
const fleet=/^FLEET-[1-9]\d{0,8}$/;
const byNumber=(a,b)=>Number(a.slice(6))-Number(b.slice(6));
const normalize=s=>s.toLowerCase().replace(/[\s_-]/g,"");
const gates=new Set(["needshuman","ownergated","awaitingowner","needsowner","ownergate"]);
const closed=new Set(["completed","done","canceled","cancelled","duplicate","closed"]);

function elapsed(value,now){
 if(typeof value!=="string"||!/^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?(Z|[+-]\d\d:\d\d)$/.test(value))return NaN;
 const date=new Date(value.slice(0,10)+"T00:00:00Z");
 if(!Number.isFinite(+date)||date.toISOString().slice(0,10)!==value.slice(0,10))return NaN;
 return now-Date.parse(value);
}

export function sequence({linear,generatedAt,stale,refreshState},now=Date.now()){
 const age=elapsed(linear?.observed_at,now),outer=elapsed(generatedAt,now);
 const ageText=age>=0?Math.floor(age/60000)+" min ago":"age unknown";
 const issues=new Set();
 if(linear?.linear_status==="unconfigured")issues.add("Linear unconfigured");
 else if(linear?.linear_status!==undefined&&linear.linear_status!=="ok")issues.add("Linear stale");
 if(!(age>=0&&age<=day&&outer>=0&&outer<=day)||stale!==false||refreshState!=="ready")issues.add("Stale or unavailable data");
 if(linear?.complete!==true)issues.add("Incomplete observation");
 const tickets=linear?.tickets;
 const unavailable={warning:linear?.linear_status==="unconfigured"?"Linear unconfigured":linear?.linear_status==="stale"?"Linear stale":"Linear unavailable",ageText,rows:[],batch:[],source:""};
 if(!Array.isArray(tickets)||tickets.length>250)return unavailable;
 const rows=new Map(),seen=new Set();
 for(const t of tickets){
  if(typeof t?.id!=="string"||!fleet.test(t.id)||typeof t.status!=="string"||!t.status.trim()||typeof t.title!=="string"||!t.title.trim())return unavailable;
  if(seen.has(t.id))return unavailable;
  seen.add(t.id);
  if(t.completed===true||closed.has(normalize(t.status)))continue;
  const labelsKnown=Array.isArray(t.labels)&&t.labels.every(l=>typeof l==="string"&&l.trim());
  const known=Array.isArray(t.blockedBy)&&labelsKnown;
  if(!known)issues.add("Missing labels or blockers");
  const gated=[t.status,...(labelsKnown?t.labels:[])].some(s=>gates.has(normalize(s)));
  const blockers=Array.isArray(t.blockedBy)?[...new Set(t.blockedBy.filter(id=>typeof id==="string"&&fleet.test(id)))].sort(byNumber):[];
  if(!known||blockers.length!==new Set(t.blockedBy).size)issues.add("Unknown blocker");
  const unresolved=["blocked","waiting","unknown"].includes(normalize(t.status))&&!blockers.length;
  if(unresolved)issues.add("Unresolved status");
  const state=gated?"Owner gate":!known||unresolved||t.blockedBy.length?"Waiting":"Unblocked";
  rows.set(t.id,{...t,blockers,state});
 }
 const ids=[...rows.keys()].sort(byNumber),edges=[],visited=new Set(),active=new Set();
 function visit(id){
  if(active.has(id)){issues.add("Dependency cycle");return}
  if(visited.has(id))return;
  active.add(id);
  for(const blocker of rows.get(id).blockers){
   if(!rows.has(blocker)){issues.add("Unknown blocker");continue}
   edges.push("n"+blocker.slice(6)+" --> n"+id.slice(6));
   visit(blocker);
  }
  active.delete(id);visited.add(id);
 }
 ids.forEach(visit);
 const ordered=ids.map(id=>rows.get(id));
 // Only validated numeric identities and constant state names reach Pele.
 const nodes=ordered.map(({id,state})=>'n'+id.slice(6)+'["'+id+' '+state+'"]');
 if(edges.length>500)issues.add("Graph too large");
 const source=nodes.length&&edges.length<=500?["flowchart LR",...nodes,...edges].join("\n"):"";
 const batch=issues.size?[]:ordered.filter(t=>t.state==="Unblocked"&&normalize(t.status)==="readyfordev").map(t=>t.id);
 return {warning:[...issues].join(" · "),ageText,rows:ordered,batch,source};
}

// Use the same validated dependency graph as Pele. No dispatch state is changed.
export function RunwayMetrics(view,now=Date.now(),model=sequence(view,now)){
 const {linear,generatedAt}=view;
 const result={status:"UNKNOWN",reason:"",runway_hours:null,velocity_per_hour:null,
  ready_unblocked:null,dag_queued:null,in_flight:null,completed_24h:null,completed_7d:null,daily:null};
 const unknown=reason=>({...result,reason});
 if(!linear)return unknown("Linear unavailable");
 const age=elapsed(linear.observed_at,now),outer=elapsed(generatedAt,now);
 if(age>day/4||outer>day/4||linear.linear_status==="stale"||view.stale)
  return unknown("Stale snapshot");
 // The feed omits resolved edges, but supplied snapshots may retain them.
 // Recheck the runway graph only. Never relax Pele's clipboard gates.
 if(model.warning.includes("Unknown blocker")){
  const resolved=new Set(linear.tickets.filter(t=>t.completed===true||closed.has(normalize(t.status))).map(t=>t.id));
  const tickets=linear.tickets.map(t=>Array.isArray(t.blockedBy)?
   {...t,blockedBy:t.blockedBy.filter(id=>!resolved.has(id))}:t);
  model=sequence({...view,linear:{...linear,tickets}},now);
 }
 if(model.warning||!(age>=0&&outer>=0))return unknown(model.warning||"Observation time unavailable");

 const rows=new Map(model.rows.map(row=>[row.id,row]));
 const queued=new Set(["backlog","todo"]),active=new Set(["aiexecuting","inreview"]);
 const eligible=new Map();
 // sequence rejects cycles and missing dependencies before this walk.
 function available(row){
  if(eligible.has(row.id))return eligible.get(row.id);
  const status=normalize(row.status);
  const watch=row.labels.some(l=>["watch","standingwatch","watchonly"].includes(normalize(l)))||
   /\b(standing[ -]watch|watch[ -]only)\b/i.test(row.title);
  const ok=row.state!=="Owner gate"&&!watch&&
   (queued.has(status)||active.has(status)||status==="readyfordev")&&
   row.blockers.every(id=>available(rows.get(id)));
  eligible.set(row.id,ok);
  return ok;
 }
 result.ready_unblocked=0;
 result.dag_queued=0;
 result.in_flight=0;
 for(const row of model.rows){
  const status=normalize(row.status);
  if(active.has(status))result.in_flight++;
  if(!available(row))continue;
  if(status==="readyfordev"&&!row.blockers.length)result.ready_unblocked++;
  if(queued.has(status)&&row.blockers.length)result.dag_queued++;
 }

 // Rolling UTC windows, oldest first. A completion exactly 24h ago belongs to today.
 const daily=Array(7).fill(0);
 for(const ticket of linear.tickets){
  if(normalize(ticket.status)!=="done")continue;
  const since=elapsed(ticket.completedAt,now);
  if(!Number.isFinite(since))return unknown("Done timestamps unavailable");
  if(since>=0&&since<=7*day)daily[6-Math.max(0,Math.ceil(since/day)-1)]++;
 }
 result.daily=daily;
 result.completed_24h=daily[6];
 result.completed_7d=daily.reduce((sum,n)=>sum+n,0);
 if(result.completed_7d<5)return unknown("INSUFFICIENT_HISTORY");
 result.velocity_per_hour=Math.max(result.completed_24h/24,result.completed_7d/168);
 result.runway_hours=(result.ready_unblocked+result.dag_queued)/result.velocity_per_hour;
 result.status=result.runway_hours>=48?"GREEN":result.runway_hours>=24?"AMBER":"RED";
 return result;
}

function element(tag,text,cls){
 const el=document.createElement(tag);
 el.textContent=text;
 if(cls)el.className=cls;
 return el;
}

export function mountTickets(root,view){
 const model=sequence(view);
 const header=element("div","","ticket-head");
 const stamp=element("span","");
 const note=element("p","","ticket-note");
 note.setAttribute("role","status");
 header.append(element("h3","Ticket sequence"),stamp);
 const runway=element("section","","runway");
 runway.setAttribute("aria-label","48-hour ticket runway");
 root.replaceChildren(runway,header,note);
 let previousRunway;
 let failed=false;
 if(model.source){
  try{
   const xml=new DOMParser().parseFromString(flow(model.source),"image/svg+xml");
   const svg=xml.documentElement;
   if(svg.localName!=="svg"||svg.querySelectorAll(".pele-node").length!==model.rows.length)throw Error();
   // Use the dashboard stylesheet under the existing no-inline-style CSP.
   for(const el of [svg,...svg.querySelectorAll("*")]){
    if(!["svg","g","path","rect","text","tspan"].includes(el.localName))throw Error();
    el.removeAttribute("style");
    for(const attr of el.attributes)if(/^on|href/i.test(attr.name))throw Error();
   }
   for(const row of model.rows){
    const node=svg.querySelector('[data-id="n'+row.id.slice(6)+'"]');
    if(node)node.setAttribute("data-state",row.state);
   }
   const graph=element("div","","ticket-graph");
   graph.tabIndex=0;
   graph.setAttribute("aria-label","Blocker to dependent, left to right");
   graph.append(document.importNode(svg,true));
   root.append(graph);
  }catch{failed=true}
 }
 const list=element("div","","ticket-list");
 for(const state of ["Unblocked","Owner gate","Waiting"]){
  for(const row of model.rows.filter(t=>t.state===state)){
   const line=element("div","","ticket-line");
   const label=element("strong",state,"ticket-state");
   label.dataset.state=state;
   const deps=row.blockers.length?" · after "+row.blockers.join(", "):"";
   line.append(label,element("span",row.id+" · "+row.title+" ("+row.status+")"+deps));
   list.append(line);
  }
 }
 root.append(list);
 const copy=element("button","Copy next batch for Herbert");
 copy.type="button";
 const feedback=element("span","");
 feedback.setAttribute("role","status");
 const actions=element("div","","ticket-actions");
 actions.append(copy,feedback);root.append(actions);
 function update(){
  const now=Date.now(),current=sequence(view,now);
  const metrics=RunwayMetrics(view,now,current);
  const key=JSON.stringify(metrics);
  if(key!==previousRunway){
   renderRunway(runway,metrics,view);
   previousRunway=key;
  }
  const warning=[current.warning,failed?"Diagram unavailable":""].filter(Boolean).join(" · ");
  stamp.textContent="Linear · "+current.ageText;
  root.classList.toggle("degraded",!!warning);
  note.textContent=warning?warning+" · Reference only. Batch unavailable.":current.rows.length?
   current.rows.filter(t=>t.state==="Unblocked").length+" unblocked · "+current.batch.length+" Ready for Dev in batch · Arrows point to waiting tickets. Verify in Linear before dispatch.":"No open FLEET tickets.";
  actions.hidden=!!warning||!current.batch.length;
  copy.disabled=actions.hidden;
  return actions.hidden?[]:current.batch;
 }
 copy.onclick=async()=>{
  const ids=update();
  if(!ids.length||!copy.isConnected)return;
  try{
   await navigator.clipboard.writeText("Herbert — verify blockers and owner approval in Linear before dispatch. Snapshot candidates: "+ids.join(", "));
   feedback.textContent="Copied "+ids.length+(ids.length===1?" ticket ID":" ticket IDs");
  }catch{feedback.textContent="Copy unavailable"}
 };
 update();
 const timer=setInterval(update,5000);
 return ()=>{clearInterval(timer);root.replaceChildren()};
}
