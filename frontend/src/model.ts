// The preview reads only the existing v1 view contract. No data source or
// mutation is introduced, and fields not required by the slice are discarded.
export const STATUS = ["passed","failed","running","pending","skipped","neutral","cancelled","unknown"] as const;
export type Status = typeof STATUS[number];
export type Relation = "current" | "historical" | "unknown";
export type Freshness = "fresh" | "stale" | "unknown";
export type Project = {id:string;name:string;headSHA?:string;observedAt?:string};
export type Provenance = {source:string;reference?:string};
export type Evidence = {id:string;projectID:string;name:string;kind:"ci"|"test";headSHA?:string;reported:Status;relation:Relation;current:Status;observedAt?:string;provenance:Provenance};
export type View = {
 synthetic:boolean; generatedAt?:string; lastGoodAt?:string; refreshState:"ready"|"refreshing"|"failed"|"unknown"; stale:boolean;
 projects:Project[]; evidence:Evidence[]; reviewCount:number; taskCount:number; decisionCount:number; milestoneCount:number;
};
export type Filters = {project:string;status:Status|"";query:string};
export const EMPTY_FILTERS:Filters={project:"",status:"",query:""};

const ID=/^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$/;
const SHA=/^[0-9a-f]{40}$/;
const DATE=/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2})$/;
type Obj=Record<string,unknown>;
function object(value:unknown):Obj{
 if(!value||typeof value!=="object"||Array.isArray(value))throw Error("Invalid view object");
 return value as Obj;
}
function list(value:unknown,max:number):unknown[]{
 if(value===null||value===undefined)return [];
 if(!Array.isArray(value)||value.length>max)throw Error("View records outside bound");
 return value;
}
function text(value:unknown,max:number):string{
 if(typeof value!=="string"||value.length===0||value.length>max)throw Error("Invalid view text");
 return value;
}
function identifier(value:unknown):string{
 const id=text(value,64);if(!ID.test(id))throw Error("Invalid record identity");return id;
}
function optionalSHA(value:unknown):string|undefined{return typeof value==="string"&&SHA.test(value)?value:undefined}
function optionalDate(value:unknown):string|undefined{return typeof value==="string"&&DATE.test(value)&&Number.isFinite(Date.parse(value))?value:undefined}
function status(value:unknown):Status{return typeof value==="string"&&(STATUS as readonly string[]).includes(value)?value as Status:"unknown"}
function provenance(value:unknown):Provenance{
 if(!value||typeof value!=="object"||Array.isArray(value))return {source:"Unknown source"};
 const p=value as Obj;
 return {source:typeof p.source==="string"&&p.source.length<=80&&p.source.length?p.source:"Unknown source",
  reference:typeof p.reference==="string"&&p.reference.length<=240&&p.reference.length?p.reference:undefined};
}
function relation(project:Project,e:Obj,revision:unknown):{relation:Relation,current:Status}{
 const head=optionalSHA(e.head_sha),reported=status(e.status);
 if(!head||!project.headSHA)return {relation:"unknown",current:"unknown"};
 if(head!==project.headSHA)return {relation:"historical",current:"unknown"};
 if(!revision||typeof revision!=="object"||Array.isArray(revision))return {relation:"unknown",current:"unknown"};
 const r=revision as Obj;
 // The exact SHA and supplied revision interpretation must agree.
 if(r.relation!=="current"||r.current_status!==reported)return {relation:"unknown",current:"unknown"};
 return {relation:"current",current:reported};
}
export function parseView(raw:unknown):View{
 const v=object(raw),s=object(v.snapshot);
 if(v.version!=="1"||s.version!=="1")throw Error("Unsupported view version");
 const projects:Project[]=list(s.projects,50).map(rawProject=>{
  const p=object(rawProject);return{id:identifier(p.id),name:text(p.name,140),headSHA:optionalSHA(p.head_sha),observedAt:optionalDate(p.observed_at)};
 });
 const byProject=new Map(projects.map(p=>[p.id,p]));
 if(byProject.size!==projects.length)throw Error("Duplicate project");
 const revision=v.revision_evidence&&typeof v.revision_evidence==="object"&&!Array.isArray(v.revision_evidence)?v.revision_evidence as Obj:{};
 const ids=new Set<string>();
 const evidence:Evidence[]=list(s.evidence,250).map(rawEvidence=>{
  const e=object(rawEvidence),id=identifier(e.id),projectID=identifier(e.project_id),p=byProject.get(projectID);
  if(ids.has(id)||!p)throw Error("Invalid evidence project or duplicate id");ids.add(id);
  if(e.kind!=="ci"&&e.kind!=="test")throw Error("Unknown evidence kind");
  return {id,projectID,name:text(e.name,240),kind:e.kind,headSHA:optionalSHA(e.head_sha),reported:status(e.status),
   ...relation(p,e,Object.hasOwn(revision,id)?revision[id]:undefined),observedAt:optionalDate(e.observed_at),provenance:provenance(e.provenance)};
 });
 const refreshState=v.refresh_state==="ready"||v.refresh_state==="refreshing"||v.refresh_state==="failed"?v.refresh_state:"unknown";
 return {synthetic:s.synthetic===true,generatedAt:optionalDate(s.generated_at),lastGoodAt:optionalDate(v.last_good_at),
  refreshState,stale:v.stale===true,projects,evidence,reviewCount:list(s.reviews,250).length,taskCount:list(s.tasks,250).length,
  decisionCount:list(s.decisions,100).length,milestoneCount:list(s.milestones,100).length};
}
export function freshness(view:View,now=Date.now()):Freshness{
 const generated=view.generatedAt?Date.parse(view.generatedAt):NaN;
 if(!Number.isFinite(generated)||generated>now)return "unknown";
 return view.stale||view.refreshState!=="ready"||now-generated>24*60*60*1000?"stale":"fresh";
}
export function observationFreshness(timestamp:string|undefined,now=Date.now()):Freshness{
 const at=timestamp?Date.parse(timestamp):NaN;
 if(!Number.isFinite(at)||at>now)return "unknown";
 return now-at>24*60*60*1000?"stale":"fresh";
}
export function counts(records:Evidence[]):Record<Status,number>{
 const result=Object.fromEntries(STATUS.map(s=>[s,0])) as Record<Status,number>;
 for(const record of records)result[record.current]++;return result;
}
export function filterEvidence(view:View,filters:Filters):Evidence[]{
 const projectNames=new Map(view.projects.map(p=>[p.id,p.name]));
 const q=filters.query.trim().toLowerCase();
 return view.evidence.filter(e=>(!filters.project||e.projectID===filters.project)&&(!filters.status||e.current===filters.status)&&
   (!q||[e.name,projectNames.get(e.projectID),e.provenance.source,e.provenance.reference,e.headSHA].some(v=>v?.toLowerCase().includes(q))));
}
export function sourceLink(value:string|undefined):string|undefined{
 if(!value)return undefined;
 try{
  const u=new URL(value);
  if(u.protocol==="https:"&&u.hostname==="github.com"&&!u.username&&!u.password&&!u.port&&!u.search&&!u.hash&&
     /^\/[^/]+\/[^/]+\/(actions\/runs|pull)\/\d+$/.test(u.pathname))return u.href;
 }catch{}
 return undefined;
}
