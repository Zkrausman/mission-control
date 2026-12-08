"use strict";
(function(root){
 const BLOCKED=new Set(["stalled","awaiting_owner"]);
 const time=value=>value&&Number.isFinite(Date.parse(value))?Date.parse(value):null;
 const day=value=>new Date(value).toISOString().slice(0,10);
 function duration(start,end){
  const a=time(start),b=time(end);return a!==null&&b!==null&&b>=a?b-a:null;
 }
 function median(values){
  const data=values.filter(v=>v!==null).sort((a,b)=>a-b);
  const n=data.length;
  return {count:n,value:n?(data[(n-1)>>1]+data[n>>1])/2:null};
 }
 function episodes(history){
  let previous=null,count=0;
  for(const e of history||[]){
   if(e.status==="unknown")continue;
   if(BLOCKED.has(e.status)&&!BLOCKED.has(previous))count++;
   previous=e.status;
  }
  return count;
 }
 function build(snapshot,project=""){
  const scope=items=>(items||[]).filter(item=>!project||item.project_id===project);
  const prs=scope(snapshot.pull_requests),evidence=scope(snapshot.evidence),ci=evidence.filter(e=>e.kind==="ci"),work=[...scope(snapshot.tasks),...scope(snapshot.milestones)];
  const merged=prs.filter(p=>p.status==="merged"),dates=new Map();
  let undatedMerged=0;
  for(const p of merged){const t=time(p.merged_at);if(t===null){undatedMerged++;continue}const d=day(t);dates.set(d,(dates.get(d)||0)+1)}
  const reported=new Map();let undatedEvidence=0;
  for(const e of evidence){const t=time(e.observed_at);if(t===null){undatedEvidence++;continue}const d=day(t),counts=reported.get(d)||{};counts[e.status]=(counts[e.status]||0)+1;reported.set(d,counts)}
  const histories=work.filter(w=>w.history?.length);
  return {
   prCount:prs.length,mergedCount:merged.length-undatedMerged,undatedMerged,
   throughput:[...dates].sort(([a],[b])=>a.localeCompare(b)).map(([date,count])=>({date,count})),
   review:median(prs.map(p=>duration(p.review_requested_at,p.reviewed_at))),
   ci:median(ci.map(e=>duration(e.queued_at,e.started_at))),ciCount:ci.length,
   blockers:histories.map(w=>({id:w.id,title:w.title,project_id:w.project_id,count:episodes(w.history)})).filter(w=>w.count>=2).sort((a,b)=>b.count-a.count||a.id.localeCompare(b.id)),
   historyCount:histories.length,workCount:work.length, undatedEvidence,evidenceCount:evidence.length,
   quality:[...reported].sort(([a],[b])=>a.localeCompare(b)).map(([date,counts])=>({date,counts}))
  };
 }
 const api={build,duration,median,episodes};
 if(typeof module==="object"&&module.exports)module.exports=api;else root.MissionAnalytics=api;
})(globalThis);
