"use strict";
(function(root){
 const PAGE_SIZE=25;
 const approvalLink=value=>typeof value==="string"&&/^https:\/\/github\.com\/[A-Za-z0-9][A-Za-z0-9-]{0,38}\/[A-Za-z0-9][A-Za-z0-9._-]{0,99}\/(pull|actions\/runs)\/[1-9][0-9]{0,18}$/.test(value)?value:"";
 const epoch=value=>value&&Number.isFinite(Date.parse(value))?Date.parse(value):null;
 const nanos=value=>Number((String(value||"").match(/T\d{2}:\d{2}:\d{2}\.(\d+)/)?.[1]||"").padEnd(9,"0").slice(0,9));
 function collect(snapshot,revision){
  const events=[];
  const add=(record,type,at,status,provenance,note="",index=0,relation="")=>{
   events.push({key:type+":"+record.id+":"+index,project_id:record.project_id,type,title:record.title||record.name,status,at,epoch:epoch(at),nanos:nanos(at),provenance,note,relation,approval_url:type==="decision"?approvalLink(record.approval_url):""});
  };
  for(const [type,items] of [["milestone",snapshot.milestones||[]],["task",snapshot.tasks||[]]]){
   for(const r of items){
    if(r.history?.length)r.history.forEach((h,i)=>add(r,type,h.timestamp,h.status,h.provenance,h.note,i));
    else add(r,type,r.observed_at||r.updated_at,r.status,r.provenance);
   }
  }
  for(const r of snapshot.evidence||[])if(r.status==="failed"){
   const relation=revision[r.id]?.relation||"unknown";
   add(r,"failure",r.observed_at,r.status,r.provenance,r.kind==="ci"?"Reported CI failure":"Reported test failure",0,relation);
  }
  for(const r of snapshot.decisions||[])add(r,"decision",r.observed_at,r.status,r.provenance,r.rationale);
  for(const r of snapshot.pull_requests||[])if(r.status==="merged")add(r,"merge",r.merged_at,r.status,r.provenance);
  return events.sort((a,b)=>(b.epoch??-Infinity)-(a.epoch??-Infinity)||b.nanos-a.nanos||a.key.localeCompare(b.key));
 }
 function build(snapshot,revision,{project="",type="",query="",page=0}={}){
  const all=collect(snapshot,revision),names=new Map((snapshot.projects||[]).map(p=>[p.id,p.name]));
  const q=query.trim().toLowerCase();
  const matches=all.filter(e=>(!project||e.project_id===project)&&(!type||e.type===type)&&(!q||[e.title,e.note,e.status,names.get(e.project_id),e.provenance?.source,e.provenance?.reference].some(x=>String(x||"").toLowerCase().includes(q))));
  const pages=Math.max(1,Math.ceil(matches.length/PAGE_SIZE));
  page=Math.max(0,Math.min(pages-1,Number.isInteger(page)?page:0));
  const items=matches.slice(page*PAGE_SIZE,(page+1)*PAGE_SIZE);
  const groups=[];
  for(const e of items){
   const date=e.epoch===null?"Unknown date":new Date(e.epoch).toISOString().slice(0,10);
   if(groups.at(-1)?.date!==date)groups.push({date,items:[]});
   groups.at(-1).items.push(e);
  }
  return {groups,page,pages,total:all.length,matched:matches.length,undated:matches.filter(e=>e.epoch===null).length,visible:items.length};
 }
 const api={build,collect,approvalLink,PAGE_SIZE};
 if(typeof module==="object"&&module.exports)module.exports=api;else root.MissionTimeline=api;
})(globalThis);
