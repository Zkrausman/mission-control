"use strict";
// Entirely synthetic observations for the dashboard browser acceptance fixture.
function fixture(now=Date.now()){
  const at=minutes=>new Date(now-minutes*60000).toISOString();
  const names=["Gelt","Brain","Mission Control","PaperDesk","Archive Service"];
  const projects=names.map((name,i)=>({id:"service-"+i,name,description:[
    "Delivery checks and release observations.",
    "Knowledge and evidence observations.",
    "Fleet reporting and owner review.",
    "Sanitized paper trading status.",
    "Previously observed service."
  ][i],head_sha:String(i+1).repeat(40),observed_at:at(4+i),provenance:{source:"Synthetic fixture"}}));
  const evidence=projects.slice(0,4).map((p,i)=>({id:"ci-"+i,project_id:p.id,kind:"ci",name:"Build checks",
    head_sha:p.head_sha,status:i===1?"running":"passed",observed_at:at(3+i),provenance:{source:"Synthetic CI"}}));
  const revision_evidence=Object.fromEntries(evidence.map(e=>[e.id,{relation:"current",current_status:e.status}]));
  const pull_requests=[];
  for(const [i,p] of projects.slice(0,4).entries()){
    for(let j=0;j<2;j++)pull_requests.push({id:"pr-"+i+"-"+j,project_id:p.id,title:[
      ["Review report layout","Improve test coverage"],
      ["Update source index","Review search results"],
      ["Simplify owner inbox","Improve activity filters"],
      ["Refresh status summary","Review display labels"]
    ][i][j],status:"open",opened_at:at(20+i*4+j),provenance:{source:"Synthetic PR"}});
  }
  for(let i=0;i<6;i++)pull_requests.push({id:"merged-"+i,project_id:projects[i%4].id,
    title:"Synthetic change "+(i+1),status:"merged",opened_at:at(180+i),merged_at:at(15+i),provenance:{source:"Synthetic PR"}});
  const tasks=projects.slice(0,4).map((p,i)=>({id:"task-"+i,project_id:p.id,title:"Synthetic task "+(i+1),
    status:i===2?"awaiting_owner":"in_progress",updated_at:at(8+i),provenance:{source:"Synthetic task"}}));
  const milestones=[{id:"milestone-1",project_id:projects[0].id,title:"Synthetic milestone",status:"open",observed_at:at(25),provenance:{source:"Synthetic milestone"}}];
  const decisions=[{id:"decision-1",project_id:projects[2].id,title:"Review the synthetic layout",status:"pending",
    rationale:"A layout decision is needed.",scope:"Synthetic fixture only.",observed_at:at(12),provenance:{source:"Synthetic decision"}}];
  const snapshot={synthetic:true,version:"1",generated_at:at(1),projects,evidence,reviews:[],tasks,milestones,decisions,pull_requests};
  return {version:"1",snapshot,revision_evidence,last_good_at:at(1),last_attempt_at:at(1),refresh_state:"ready",stale:false};
}
function report(i=1){
  return {id:"fr-"+i.toString(16).padStart(8,"0"),created_at:new Date().toISOString(),status:"open",
    service:"Mission Control",title:"Synthetic report "+i,intent:"Review the sample workflow.",
    details:"Synthetic report evidence for the owner queue.",workaround:"Refresh the sample view."};
}
function friction(mode="ready",view="triage"){
  let reports=mode==="empty"||mode==="partial"||mode==="unavailable"?[]:mode==="paged"?Array.from({length:100},(_,i)=>report(i+1)):[report(1),report(2)];
  const state=mode==="unavailable"?"unavailable":mode==="partial"?"partial":reports.length?"ready":"empty";
  return {state,view,count:reports.length,skipped:mode==="partial"?1:0,omitted:0,
    dispositions_state:"empty",has_more:mode==="paged",...(mode==="paged"?{next_cursor:"sample_cursor"}:{}),reports};
}
function metrics(now=Date.now()){
  const win={avg10:1,avg60:1,avg300:1};
  const pressure={source:"Synthetic pressure",some:win,full:win};
  const capacity={state:"available",total_bytes:10000000000,available_bytes:7000000000,occupied_bytes:3000000000,source:"Synthetic capacity"};
  return {enabled:true,observed_at:new Date(now).toISOString(),cpu:{percent:20,source:"Synthetic CPU"},
    gpu:{percent:null,source:"Synthetic GPU",reason:"Unavailable"},disk:{percent:30,source:"Synthetic disk"},
    pressure:{cpu:pressure,memory:pressure,io:pressure,history:[],paging:{source:"Synthetic paging"},advisory:{state:"low_observed_pressure",reasons:[]}},
    resources:{ram:capacity,swap:{state:"not_configured",source:"Synthetic swap",total_bytes:0,occupied_bytes:0},
      tmp_ram:{state:"not_ram_backed",source:"Synthetic temporary storage"},
      headroom:{state:"observed_headroom",reasons:["Synthetic measurements"]}}};
}
module.exports={fixture,friction,metrics};
