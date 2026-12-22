function node(tag,text,cls){
 const el=document.createElement(tag);
 el.textContent=text;
 if(cls)el.className=cls;
 return el;
}

function bars(counts){
 const svg=tag=>document.createElementNS("http://www.w3.org/2000/svg",tag);
 const chart=svg("svg"),peak=Math.max(1,...counts);
 chart.setAttribute("viewBox","0 0 168 48");
 chart.setAttribute("role","img");
 chart.setAttribute("aria-label","Done per rolling 24 hours, oldest first: "+counts.join(", "));
 counts.forEach((count,i)=>{
  const rect=svg("rect"),title=svg("title");
  title.textContent=(i===6?"Last 24h":(6-i)*24+"–"+(7-i)*24+"h ago")+" · "+count+" done";
  const height=count?Math.max(3,46*count/peak):1;
  for(const [k,v] of Object.entries({x:i*24+2,y:47-height,width:20,height,rx:2}))
   rect.setAttribute(k,String(v));
  rect.setAttribute("opacity",count?(i===6?"1":"0.65"):"0.35");
  rect.append(title);
  chart.append(rect);
 });
 return chart;
}

export function renderRunway(root,m,view){
 root.dataset.status=m.status;
 const head=node("div","","runway-head");
 head.append(node("h3","Ticket runway"),node("span",m.status,"runway-status"));
 const body=node("div","","runway-body");
 const gauge=node("div","","runway-gauge");
 const value=node("strong",m.runway_hours===null?"—":m.runway_hours.toFixed(1)+" h");
 const meter=node("meter","");
 meter.min=0;meter.max=48;
 meter.setAttribute("aria-label","Runway toward 48-hour target");
 if(m.runway_hours!==null)meter.value=Math.min(48,m.runway_hours);
 else meter.hidden=true;
 gauge.append(value,node("span","48 h target"),meter);
 const stats=node("dl","");
 for(const [label,n] of [["Ready",m.ready_unblocked],["DAG queued",m.dag_queued],["In flight",m.in_flight],
  ["Done · 24h",m.completed_24h],["Done · 7d",m.completed_7d],["Burn rate",m.velocity_per_hour===null?null:m.velocity_per_hour.toFixed(3)+"/h"]]){
  const pair=node("div","");
  pair.append(node("dt",label),node("dd",n??"—"));
  stats.append(pair);
 }
 body.append(gauge,stats);
 if(m.daily){
  const graph=node("div","","runway-chart");
  graph.append(node("span","7 days · Done per 24h"),bars(m.daily));
  body.append(graph);
 }
 const note=node("p","","runway-note");
 const reason=m.reason==="INSUFFICIENT_HISTORY"?"Insufficient history · Need 5 done in 7 days":m.reason;
 const stamp=v=>typeof v==="string"&&Number.isFinite(Date.parse(v))?new Date(v).toISOString().replace(".000Z","Z"):"unknown";
 const observed=stamp(view.linear?.observed_at),generated=stamp(view.generatedAt);
 note.textContent=[reason,"Linear · "+observed,generated!==observed?"Snapshot · "+generated:""].filter(Boolean).join(" · ");
 root.replaceChildren(head,body,note);
}
