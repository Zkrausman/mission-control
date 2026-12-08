"use strict";
(function(root){
 const PAGE_SIZE=5,MILESTONES_PER_PROJECT=3;
 const observed=(value)=>Number.isFinite(Date.parse(value))?Date.parse(value):Number.NEGATIVE_INFINITY;
 function latestEvidence(items){
  return [...items].sort((a,b)=>observed(b.observed_at)-observed(a.observed_at)||a.id.localeCompare(b.id));
 }
 function build(snapshot,revision,page=0){
  const projects=snapshot.projects||[],milestones=snapshot.milestones||[],evidence=snapshot.evidence||[];
  const pages=Math.max(1,Math.ceil(projects.length/PAGE_SIZE));
  page=Math.max(0,Math.min(pages-1,Number.isInteger(page)?page:0));
  const visible=projects.slice(page*PAGE_SIZE,(page+1)*PAGE_SIZE);
  const lanes=visible.map(project=>{
   const allMilestones=milestones.filter(m=>m.project_id===project.id);
   const events=latestEvidence(evidence.filter(e=>e.project_id===project.id));
   const latest=events[0];
   return{project,milestones:allMilestones.slice(0,MILESTONES_PER_PROJECT),milestoneTotal:allMilestones.length,
    evidence:latest||null,evidenceTotal:events.length,undatedEvidence:events.filter(e=>!Number.isFinite(observed(e.observed_at))).length,evidenceLabel:latest?(Number.isFinite(observed(latest.observed_at))?"LATEST DATED CI / TEST":"UNDATED CI / TEST"):"",currentStatus:latest?(revision[latest.id]?.current_status||"unknown"):"unknown"};
  });
  const visibleMilestones=new Set(lanes.flatMap(l=>l.milestones.map(m=>m.id)));
  const edges=[];
  let declaredEdges=0;
  for(const milestone of milestones){
   for(const prerequisite of milestone.depends_on||[]){
    declaredEdges++;
    if(visibleMilestones.has(prerequisite)&&visibleMilestones.has(milestone.id))edges.push({from:prerequisite,to:milestone.id});
   }
  }
  return {page,pages,lanes,edges,declaredEdges,projectTotal:projects.length};
 }
 const api={build,latestEvidence,PAGE_SIZE,MILESTONES_PER_PROJECT};
 if(typeof module==="object"&&module.exports)module.exports=api;else root.MissionMap=api;
})(globalThis);
