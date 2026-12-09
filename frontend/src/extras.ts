export type Availability="ready"|"disabled"|"unavailable";
type Obj=Record<string,unknown>;
const obj=(v:unknown):Obj=>v&&typeof v==="object"&&!Array.isArray(v)?v as Obj:{};
const str=(v:unknown,max=240):string|undefined=>typeof v==="string"&&v.length<=max&&v.length>0?v:undefined;
const date=(v:unknown):string|undefined=>typeof v==="string"&&Number.isFinite(Date.parse(v))?v:undefined;
const count=(v:unknown,max=1_000_000_000):number|null=>typeof v==="number"&&Number.isSafeInteger(v)&&v>=0&&v<=max?v:null;
const percent=(v:unknown):number|null=>typeof v==="number"&&Number.isFinite(v)&&v>=0&&v<=100?v:null;
const array=(v:unknown,max:number):unknown[]=>{if(v===null||v===undefined)return [];if(!Array.isArray(v)||v.length>max)throw Error("Observation bound");return v};
const avail=(v:unknown):Availability=>v==="ready"||v==="disabled"||v==="unavailable"?v:"unavailable";
const label=(v:unknown)=>str(v,160)||"Unknown";
export type JobEvent={at?:string;state:string;leaseUntil?:string};
export type Job={id:string;label:string;state:string;requestedMiB:number|null;leaseUntil?:string;leaseStale:boolean;events:JobEvent[]};
export type CoordinationView={state:Availability;readAt?:string;updatedAt?:string;active?:Job;queue:Job[];history:Job[]};
const jobStates=["queued","reserved","running","completed","failed","cancelled"];
function job(raw:unknown):Job{
 const j=obj(raw),id=str(j.id,64),name=str(j.label,80),state=str(j.state,20);
 if(!id||!name||!state||!jobStates.includes(state))throw Error("Invalid job observation");
 return {id,label:name,state,requestedMiB:count(j.requested_mib,1024*1024)||null,leaseUntil:date(j.lease_until),leaseStale:j.lease_stale===true,
  events:array(j.events,16).map(rawEvent=>{const e=obj(rawEvent);return {at:date(e.at),state:jobStates.includes(String(e.state))?String(e.state):"unknown",leaseUntil:date(e.lease_until)}})};
}
export function parseCoordination(raw:unknown):CoordinationView{
 const v=obj(raw),state=avail(v.state);
 if(state!=="ready")return {state,queue:[],history:[]};
 const active=v.active?job(v.active):undefined,queue=array(v.queue,100).map(job),history=array(v.history,100).map(job);
 if((active?1:0)+queue.length+history.length>100||active&&!(active.state==="reserved"||active.state==="running")||queue.some(j=>j.state!=="queued")||history.some(j=>!["completed","failed","cancelled"].includes(j.state)))throw Error("Invalid coordination view");
 const ids=[...queue,...history,...(active?[active]:[])].map(j=>j.id);
 if(new Set(ids).size!==ids.length)throw Error("Duplicate coordination job");
 return {state,readAt:date(v.read_at),updatedAt:date(v.updated_at),active,queue,history};
}
// Observation-only lifecycle timing. Missing, reversed or inconsistent
// endpoints stay unknown; elapsed work is not inferred from lease length.
export function jobTiming(job:Job){
 const queued=job.events.find(e=>e.state==="queued")?.at,reserved=job.events.find(e=>e.state==="reserved")?.at,running=job.events.find(e=>e.state==="running")?.at,terminal=job.events.find(e=>["completed","failed","cancelled"].includes(e.state))?.at;
 const delta=(a?:string,b?:string)=>{const x=Date.parse(a||""),y=Date.parse(b||"");return Number.isFinite(x)&&Number.isFinite(y)&&y>=x?y-x:null};
 return {queued,reserved,running,terminal,queueWait:delta(queued,reserved),observedRun:delta(running,terminal),observedLifecycle:delta(queued,terminal)};
}
export function coordinationFreshness(v:CoordinationView,elapsed:number):"fresh"|"stale"|"unknown"{
 const read=Date.parse(v.readAt||""),updated=Date.parse(v.updatedAt||"");
 return v.state!=="ready"||!Number.isFinite(read)||!Number.isFinite(updated)||updated>read||!Number.isFinite(elapsed)||elapsed<0?"unknown":elapsed>30_000?"stale":"fresh";
}
export function leaseStatus(v:CoordinationView,elapsed:number):string{
 const age=coordinationFreshness(v,elapsed),job=v.active;
 if(!job)return age==="fresh"?"No reservation recorded":age==="stale"?"No reservation in last read":"Reservation unknown";
 const until=Date.parse(job.leaseUntil||""),read=Date.parse(v.readAt||"");
 if(job.leaseStale||Number.isFinite(until)&&Number.isFinite(read)&&elapsed>=0&&until<=read+elapsed)return (age==="fresh"?"Expired lease":"Last observed lease expired")+" · manual confirmation required";
 return age==="fresh"&&Number.isFinite(until)?"Recorded "+job.state+" · advisory lease":"Last observed "+job.state+" · unverified";
}

export const MODES=["lexical","semantic","hybrid","other"] as const;
export const REVIEWS=["unique_decision_groups","supported","partial","unsupported","reviewed_misses","reused_decision_groups"] as const;
export type SearchCounts=Record<typeof MODES[number],number|null>;
export type ReviewCounts=Record<typeof REVIEWS[number],number|null>;
export type Provider={slot:number;observedAt?:string;searches:SearchCounts;reviewed:ReviewCounts;p95:number|null;samples:number|null};
export type KnowledgeView={state:Availability;readAt?:string;freshness:"fresh"|"stale"|"unknown";synthetic:boolean;generatedAt?:string;start?:string;end?:string;providers:Provider[];cross?:ReviewCounts};
function review(raw:unknown):ReviewCounts{const v=obj(raw);return Object.fromEntries(REVIEWS.map(k=>[k,count(v[k])])) as ReviewCounts}
export function parseKnowledge(raw:unknown):KnowledgeView{
 const v=obj(raw),state=avail(v.state),empty:KnowledgeView={state,freshness:"unknown",synthetic:false,providers:[]};
 if(state!=="ready")return empty;
 const s=obj(v.snapshot),w=obj(s.window);
 if(s.schema!=="knowledge-usage/v1")throw Error("Unknown knowledge schema");
 const providers=array(s.providers,16).map(rawProvider=>{
  const p=obj(rawProvider),slot=count(p.slot,16);
  if(slot===null||slot===0)throw Error("Invalid provider slot");
  const searches=obj(p.searches);
  return {slot,observedAt:date(p.observed_at),searches:Object.fromEntries(MODES.map(k=>[k,count(searches[k])])) as SearchCounts,reviewed:review(p.reviewed),
   p95:typeof p.latency_p95_ms==="number"&&Number.isFinite(p.latency_p95_ms)&&p.latency_p95_ms>=0&&p.latency_p95_ms<=600000?p.latency_p95_ms:null,samples:count(p.latency_samples)};
 });
 if(!providers.length||new Set(providers.map(p=>p.slot)).size!==providers.length)throw Error("Invalid provider slots");
 const readAt=date(v.read_at),generatedAt=date(s.generated_at),start=date(w.start),end=date(w.end);
 if(!readAt||!generatedAt||!start||!end||Date.parse(start)>=Date.parse(end)||Date.parse(end)>Date.parse(generatedAt))throw Error("Invalid knowledge window");
 return {state,readAt,generatedAt,start,end,synthetic:s.synthetic===true,freshness:v.freshness==="fresh"||v.freshness==="stale"?v.freshness:"unknown",providers,cross:s.reviewed_across_providers?review(s.reviewed_across_providers):undefined};
}
export function knowledgeFreshness(v:KnowledgeView,elapsed:number):"fresh"|"stale"|"unknown"{
 const read=Date.parse(v.readAt||""),end=Date.parse(v.end||""),generated=Date.parse(v.generatedAt||"");
 if(v.state!=="ready"||v.freshness==="unknown"||!Number.isFinite(read)||!Number.isFinite(end)||!Number.isFinite(generated)||generated>read||end>read||!Number.isFinite(elapsed)||elapsed<0)return "unknown";
 return v.freshness==="stale"||read+elapsed-end>86400000?"stale":"fresh";
}
export function providerFreshness(v:KnowledgeView,p:Provider,elapsed:number):"fresh"|"stale"|"unknown"{
 const read=Date.parse(v.readAt||""),at=Date.parse(p.observedAt||""),end=Date.parse(v.end||""),generated=Date.parse(v.generatedAt||"");
 if(v.state!=="ready"||!Number.isFinite(read)||!Number.isFinite(at)||!Number.isFinite(end)||!Number.isFinite(generated)||at<end||at>generated||at>read||!Number.isFinite(elapsed)||elapsed<0)return "unknown";
 return read+elapsed-at>86400000?"stale":"fresh";
}
export function aggregateSearches(providers:Provider[]){
 return MODES.map(mode=>{const values=providers.map(p=>p.searches[mode]),known=values.filter((v):v is number=>v!==null);return {mode,known:known.length,total:values.length,count:values.length&&known.length===values.length?known.reduce((sum,n)=>sum+n,0):null}});
}
export type Reading={percent:number|null;source:string;reason?:string};
export type StallWindow={avg10:number|null;avg60:number|null;avg300:number|null};
export type Stall={some?:StallWindow;full?:StallWindow;source:string;reason?:string};
export type Capacity={state:string;total:number|null;available:number|null;occupied:number|null;source:string;reason?:string};
export type Advice={state:string;reasons:string[]};
export type Metrics={enabled:boolean;observedAt?:string;cpu:Reading;ram:Reading;gpu:Reading;disk:Reading;pressure:{cpu:Stall;memory:Stall;io:Stall;history:{at?:string;cpu:number|null;memory:number|null;io:number|null}[];paging:{in:number|null;out:number|null;major:number|null;seconds:number|null};advisory:Advice};resources?:{ram:Capacity;swap:Capacity;tmp:Capacity;headroom:Advice}};
function reading(raw:unknown):Reading{const v=obj(raw);return {percent:percent(v.percent),source:label(v.source),reason:str(v.reason)}}
function stall(raw:unknown):Stall{const v=obj(raw),window=(x:unknown)=>{if(!x)return undefined;const w=obj(x);return {avg10:percent(w.avg10),avg60:percent(w.avg60),avg300:percent(w.avg300)}};return {some:window(v.some),full:window(v.full),source:label(v.source),reason:str(v.reason)}}
function advice(raw:unknown):Advice{const v=obj(raw);return {state:str(v.state,60)||"unknown",reasons:array(v.reasons,20).map(x=>str(x,240)).filter((x):x is string=>x!==undefined)}}
function capacity(raw:unknown):Capacity{const v=obj(raw),bytes=(n:unknown)=>count(n,Number.MAX_SAFE_INTEGER);return {state:str(v.state,30)||"unavailable",total:bytes(v.total_bytes),available:bytes(v.available_bytes),occupied:bytes(v.occupied_bytes),source:label(v.source),reason:str(v.reason)}}
export function parseMetrics(raw:unknown):Metrics{
 const v=obj(raw),p=obj(v.pressure),paging=obj(p.paging),r=obj(v.resources);
 if(typeof v.enabled!=="boolean")throw Error("Invalid metric availability");
 return {enabled:v.enabled===true,observedAt:date(v.observed_at),cpu:reading(v.cpu),ram:reading(v.ram),gpu:reading(v.gpu),disk:reading(v.disk),
  pressure:{cpu:stall(p.cpu),memory:stall(p.memory),io:stall(p.io),history:array(p.history,30).map(rawPoint=>{const point=obj(rawPoint);return {at:date(point.observed_at),cpu:percent(point.cpu_some_avg10),memory:percent(point.memory_some_avg10),io:percent(point.io_some_avg10)}}),
   paging:{in:count(paging.swap_in_pages,Number.MAX_SAFE_INTEGER),out:count(paging.swap_out_pages,Number.MAX_SAFE_INTEGER),major:count(paging.major_faults,Number.MAX_SAFE_INTEGER),seconds:typeof paging.interval_seconds==="number"&&paging.interval_seconds>0&&paging.interval_seconds<=60?paging.interval_seconds:null},advisory:advice(p.advisory)},
  resources:v.resources?{ram:capacity(r.ram),swap:capacity(r.swap),tmp:capacity(r.tmp_ram),headroom:advice(r.headroom)}:undefined};
}
export function metricFreshness(m:Metrics|undefined,now:number):"fresh"|"stale"|"unknown"|"disabled"{
 if(!m)return "unknown";if(!m.enabled)return "disabled";
 const at=Date.parse(m.observedAt||"");return !Number.isFinite(at)||at>now+5000?"unknown":now-at>15000?"stale":"fresh";
}
export function measuredMemoryWarning(m:Metrics|undefined,now:number):{label:string;severity:"warning"|"error"|"info";reasons:string[]}{
 if(!m||metricFreshness(m,now)!=="fresh")return {label:"Memory pressure unknown or stale",severity:"info",reasons:["Fresh local metrics required; no reservation decision inferred."]};
 const s=m.pressure.memory.some?.avg10??null,f=m.pressure.memory.full?.avg10??null,p=m.pressure.paging,reasons:string[]=[];
 let level=0;
 for(const [n,w,c,name] of [[s,5,20,"Memory PSI some"],[f,1,5,"Memory PSI full"]] as const){
  if(n===null){reasons.push(name+" unavailable");continue}
  if(n>=c){level=Math.max(level,2);reasons.push(name+" ≥ "+c+"%")}
  else if(n>=w){level=Math.max(level,1);reasons.push(name+" ≥ "+w+"%")}
 }
 if(p.seconds!==null&&((p.in??0)>0||(p.out??0)>0)){level=Math.max(level,1);reasons.push("Comparable swap paging observed")}
 if(p.seconds===null||p.in===null||p.out===null)reasons.push("Comparable swap paging unavailable");
 return {label:level===2?"Critical · measured memory pressure":level===1?"Caution · observed pressure":s===null||f===null?"Memory pressure incomplete":"Observed memory stalls below warning thresholds",severity:level===2?"error":level===1?"warning":"info",reasons};
}
