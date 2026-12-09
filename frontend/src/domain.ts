import type {View,Provenance,Observation,HistoryEvent,Work,Status} from "./model.ts";

export type AttentionReason="failed"|"owner"|"blocked"|"review"|"stale";
export type Attention={key:string;projectID:string;title:string;reason:AttentionReason;status:string;at?:string;provenance:Provenance};
const rank:Record<AttentionReason,number>={failed:0,owner:1,blocked:2,review:3,stale:4};
const epoch=(v?:string)=>v&&Number.isFinite(Date.parse(v))?Date.parse(v):null;
export function attention(view:View,now:number):Attention[]{
 const rows:Attention[]=[],heads=new Map(view.projects.map(p=>[p.id,p.headSHA||""]));
 function add(type:string,id:string,projectID:string,name:string,reason:AttentionReason,status:string,at:string|undefined,source:Provenance,head=""){
  const key=JSON.stringify([view.synthetic,type,projectID,id,reason,status,at||"",head,heads.get(projectID)||"",source.source==="Unknown source"?"":source.source,source.reference||""]);
  rows.push({key,projectID,title:name,reason,status,at,provenance:source});
 }
 const stale=(at?:string)=>{const t=epoch(at);return t!==null&&now-t>86400000};
 for(const p of view.projects)if(stale(p.observedAt))add("project",p.id,p.id,p.name,"stale","stale",p.observedAt,p.provenance);
 for(const e of view.evidence){
  if(e.current==="failed")add("evidence",e.id,e.projectID,e.name,"failed","failed",e.observedAt,e.provenance,e.headSHA);
  if(stale(e.observedAt))add("evidence",e.id,e.projectID,e.name,"stale","stale",e.observedAt,e.provenance,e.headSHA);
 }
 for(const r of view.reviews){
  if(r.status==="changes_requested")add("review",r.id,r.projectID,r.title,"review",r.status,r.observedAt,r.provenance);
  if(stale(r.observedAt))add("review",r.id,r.projectID,r.title,"stale","stale",r.observedAt,r.provenance);
 }
 for(const d of view.decisions)if(d.status==="pending")add("decision",d.id,d.projectID,d.title,"owner",d.status,d.observedAt,d.provenance);
 for(const [type,items] of [["task",view.tasks],["milestone",view.milestones]] as const)for(const r of items){
  if(r.status==="awaiting_owner")add(type,r.id,r.projectID,r.title,"owner",r.status,r.observedAt,r.provenance);
  if(r.status==="stalled")add(type,r.id,r.projectID,r.title,"blocked",r.status,r.observedAt,r.provenance);
  if(stale(r.observedAt))add(type,r.id,r.projectID,r.title,"stale","stale",r.observedAt,r.provenance);
 }
 return rows.sort((a,b)=>rank[a.reason]-rank[b.reason]||(epoch(b.at)||0)-(epoch(a.at)||0)||a.key.localeCompare(b.key));
}
export function normalizeFingerprints(value:unknown):string[]{return Array.isArray(value)?[...new Set(value.filter((v):v is string=>typeof v==="string"&&/^[0-9a-f]{64}$/.test(v)))].slice(-500):[]}
export async function fingerprint(key:string):Promise<string>{
 const bytes=await globalThis.crypto.subtle.digest("SHA-256",new TextEncoder().encode(key));
 return [...new Uint8Array(bytes)].map(n=>n.toString(16).padStart(2,"0")).join("");
}

export function missionMap(view:View,page:number){
 const size=5,pages=Math.max(1,Math.ceil(view.projects.length/size)),p=Math.max(0,Math.min(pages-1,page));
 const projects=view.projects.slice(p*size,(p+1)*size);
 const lanes=projects.map(project=>{
  const milestones=view.milestones.filter(m=>m.projectID===project.id),evidence=view.evidence.filter(e=>e.projectID===project.id).sort((a,b)=>(epoch(b.observedAt)??-Infinity)-(epoch(a.observedAt)??-Infinity)||a.id.localeCompare(b.id));
  return {project,milestones:milestones.slice(0,3),milestoneTotal:milestones.length,evidence:evidence[0],evidenceTotal:evidence.length};
 });
 const visible=new Set(lanes.flatMap(l=>l.milestones.map(m=>m.id))),edges:{from:string;to:string}[]=[];let total=0;
 for(const m of view.milestones)for(const from of m.dependsOn){total++;if(visible.has(from)&&visible.has(m.id))edges.push({from,to:m.id})}
 return {page:p,pages,lanes,edges,total,milestoneCount:view.milestones.length};
}

const day=(n:number)=>new Date(n).toISOString().slice(0,10);
export function duration(start?:string,end?:string):number|null{const a=epoch(start),b=epoch(end);return a!==null&&b!==null&&b>=a?b-a:null}
export function median(values:(number|null)[]){const v=values.filter((x):x is number=>x!==null).sort((a,b)=>a-b),n=v.length;return {count:n,value:n?(v[Math.floor((n-1)/2)]+v[Math.floor(n/2)])/2:null}}
function episodes(h:HistoryEvent[]){
 let previous="",n=0;const blocked=(s:string)=>s==="stalled"||s==="awaiting_owner";
 for(const e of h){if(e.status==="unknown")continue;if(blocked(e.status)&&!blocked(previous))n++;previous=e.status}return n;
}
export function analytics(view:View,project=""){
 const scope=<T extends {projectID:string}>(v:T[])=>v.filter(r=>!project||r.projectID===project);
 const prs=scope(view.pullRequests),evidence=scope(view.evidence),ci=evidence.filter(e=>e.kind==="ci"),work=[...scope(view.tasks),...scope(view.milestones)];
 const merges=new Map<string,number>(),quality=new Map<string,Partial<Record<Status,number>>>();
 let undatedMerged=0,undatedEvidence=0,datedMerged=0;
 for(const r of prs.filter(r=>r.status==="merged")){const t=epoch(r.mergedAt);if(t===null){undatedMerged++;continue}datedMerged++;const key=day(t);merges.set(key,(merges.get(key)||0)+1)}
 for(const e of evidence){const t=epoch(e.observedAt);if(t===null){undatedEvidence++;continue}const key=day(t),c=quality.get(key)||{};c[e.reported]=(c[e.reported]||0)+1;quality.set(key,c)}
 const histories=work.filter(w=>w.history.length);
 return {prCount:prs.length,datedMerged,undatedMerged,workCount:work.length,historyCount:histories.length,evidenceCount:evidence.length,undatedEvidence,ciCount:ci.length,
  review:median(prs.map(r=>duration(r.reviewRequestedAt,r.reviewedAt))),ci:median(ci.map(e=>duration(e.queuedAt,e.startedAt))),
  blockers:histories.map(w=>({...w,count:episodes(w.history)})).filter(w=>w.count>=2).sort((a,b)=>b.count-a.count||a.id.localeCompare(b.id)),
  throughput:[...merges].sort(([a],[b])=>a.localeCompare(b)),quality:[...quality].sort(([a],[b])=>a.localeCompare(b))};
}
export type TimelineEvent={key:string;projectID:string;type:string;title:string;status:string;at?:string;note?:string;provenance:Provenance;relation?:string;approvalURL?:string};
const nanos=(value?:string)=>Number((String(value||"").match(/T\d{2}:\d{2}:\d{2}\.(\d+)/)?.[1]||"").padEnd(9,"0").slice(0,9));
export function timeline(view:View):TimelineEvent[]{
 const rows:TimelineEvent[]=[];
 const add=(r:Observation,type:string,at:string|undefined,status=r.status,source=r.provenance,note?:string,index=0,extra:Partial<TimelineEvent>={})=>rows.push({key:type+":"+r.id+":"+index,projectID:r.projectID,type,title:r.title,status,at,provenance:source,note,...extra});
 for(const [type,items] of [["task",view.tasks],["milestone",view.milestones]] as const)for(const r of items){
  if(r.history.length)r.history.forEach((h,i)=>add(r,type,h.at,h.status,h.provenance,h.note,i));else add(r,type,r.observedAt);
 }
 for(const e of view.evidence)if(e.reported==="failed")add({id:e.id,projectID:e.projectID,title:e.name,status:e.reported,observedAt:e.observedAt,provenance:e.provenance},"failure",e.observedAt,e.reported,e.provenance,"Reported "+e.kind+" failure",0,{relation:e.relation});
 for(const d of view.decisions)add(d,"decision",d.observedAt,d.status,d.provenance,d.rationale,0,{approvalURL:d.approvalURL});
 for(const p of view.pullRequests)if(p.status==="merged")add(p,"merge",p.mergedAt);
 return rows.sort((a,b)=>(epoch(b.at)??-Infinity)-(epoch(a.at)??-Infinity)||nanos(b.at)-nanos(a.at)||a.key.localeCompare(b.key));
}


// Group an already sorted visible page by UTC day; undated evidence is never
// silently assigned to the present day.
export function groupTimeline(events:TimelineEvent[]){
 const groups:{day:string;events:TimelineEvent[]}[]=[];
 for(const e of events){const t=epoch(e.at),day=t===null?"unknown":new Date(t).toISOString().slice(0,10);let g=groups.at(-1);if(!g||g.day!==day){g={day,events:[]};groups.push(g)}g.events.push(e)}
 return groups;
}
