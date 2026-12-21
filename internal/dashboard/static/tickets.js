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
 root.replaceChildren(header,note);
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
  const current=sequence(view);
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
