// Presentation adapter for the independently reviewed delivery-evidence/v1
// contract. No collection, execution, identity, or inferred totals.
type Count=number|null;
type Pair={samples:Count;total:Count};
export type DeliveryView={state:"ready"|"disabled"|"unavailable";synthetic:boolean;readAt?:string;generatedAt?:string;start?:string;end?:string;freshness:"fresh"|"stale"|"unknown";
 work:{observed:Count;completed:Count;stalled:Count;elapsed:Pair};
 milestones:{observed:Count;completed:Count};
 verification:{observed:Count;completed:Count;eligible:Count;repeat:Count;duration:Pair};
 responses:{observed:Count;assessed:Count;receipt:Count};
 tokens:{observed:Count;input:Pair;output:Pair;total:Pair}};
type Obj=Record<string,unknown>;
const obj=(v:unknown):Obj=>{if(v===null||v===undefined)return {};if(typeof v!=="object"||Array.isArray(v))throw Error("Invalid delivery aggregate");return v as Obj};
const exact=(v:unknown,keys:string[])=>{const o=obj(v);if(Object.keys(o).some(k=>!keys.includes(k)))throw Error("Unknown delivery aggregate field");return o};
const num=(v:unknown,max=1_000_000):Count=>{if(v===undefined||v===null)return null;if(typeof v!=="number"||!Number.isSafeInteger(v)||v<0||v>max)throw Error("Invalid aggregate count");return v};
const date=(v:unknown):string|undefined=>typeof v==="string"&&/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2})$/.test(v)&&Number.isFinite(Date.parse(v))?v:undefined;
const epoch=(v?:string)=>Date.parse(v||"");
const instant=(v:string)=>BigInt(epoch(v))*1000000n+BigInt((v.match(/T\d{2}:\d{2}:\d{2}\.(\d+)/)?.[1]||"").padEnd(9,"0").slice(3,9)||"0");
function bounded(child:Count,...parents:Count[]){if(child!==null&&parents.some(p=>p!==null&&child>p))throw Error("Inconsistent aggregate coverage")}
function pair(raw:unknown,key:"total_ms"|"total_tokens",parents:Count[],windowMS?:number):Pair{
 const p=exact(raw,["samples",key]),samples=num(p.samples),total=num(p[key],Number.MAX_SAFE_INTEGER);bounded(samples,...parents);
 if(total!==null&&(samples===null||samples===0||windowMS!==undefined&&total>samples*windowMS))throw Error("Inconsistent measured aggregate");
 return {samples,total};
}
export function parseDelivery(raw:unknown):DeliveryView{
 const v=exact(raw,["state","read_at","freshness","snapshot","reason"]),state=v.state==="ready"||v.state==="disabled"?v.state:"unavailable",s=state==="ready"?exact(v.snapshot,["schema","synthetic","generated_at","window","work","milestones","verification","responses","token_usage"]):{};
 const w=exact(s.window,["start","end"]),readAt=date(v.read_at),generatedAt=date(s.generated_at),start=date(w.start),end=date(w.end),windowNS=start&&end?instant(end)-instant(start):0n,windowMS=Number(windowNS/1000000n);
 if(state==="ready"&&(s.schema!=="delivery-evidence/v1"||!readAt||!generatedAt||!start||!end||windowNS<=0n||windowNS>31n*86400000000000n||instant(end)>instant(generatedAt)||instant(generatedAt)>instant(readAt)+300000000000n||s.synthetic!==undefined&&typeof s.synthetic!=="boolean"))throw Error("Invalid delivery reporting window");
 const work=exact(s.work,["observed_items","completed_items","stalled_items","elapsed"]),m=exact(s.milestones,["observed","completed"]),ver=exact(s.verification,["observed_checks","completed_checks","repeat_eligible_checks","unchanged_head_repeat_checks","duration"]),r=exact(s.responses,["observed_responses","assessed_responses","receipt_only_responses"]),t=exact(s.token_usage,["observed_invocations","input","output","total"]);
 const wo=num(work.observed_items),wc=num(work.completed_items),ws=num(work.stalled_items),mo=num(m.observed),mc=num(m.completed),vo=num(ver.observed_checks),vc=num(ver.completed_checks),ve=num(ver.repeat_eligible_checks),vr=num(ver.unchanged_head_repeat_checks),ro=num(r.observed_responses),ra=num(r.assessed_responses),rr=num(r.receipt_only_responses),to=num(t.observed_invocations);
 bounded(wc,wo);bounded(ws,wo);bounded(mc,mo);bounded(vc,vo);bounded(ve,vo);bounded(vr,ve,vo);bounded(ra,ro);bounded(rr,ra,ro);
 return {state,synthetic:s.synthetic===true,readAt,generatedAt,start,end,freshness:v.freshness==="fresh"||v.freshness==="stale"?v.freshness:"unknown",
  work:{observed:wo,completed:wc,stalled:ws,elapsed:pair(work.elapsed,"total_ms",[wc,wo],windowMS)},
  milestones:{observed:mo,completed:mc},verification:{observed:vo,completed:vc,eligible:ve,repeat:vr,duration:pair(ver.duration,"total_ms",[vc,vo],windowMS)},
  responses:{observed:ro,assessed:ra,receipt:rr},tokens:{observed:to,input:pair(t.input,"total_tokens",[to]),output:pair(t.output,"total_tokens",[to]),total:pair(t.total,"total_tokens",[to])}};
}
export function deliveryFreshness(v:DeliveryView,elapsed:number):"fresh"|"stale"|"unknown"{
 const read=epoch(v.readAt),end=epoch(v.end),generated=epoch(v.generatedAt);
 if(v.state!=="ready"||v.freshness==="unknown"||!Number.isFinite(elapsed)||elapsed<0||!Number.isFinite(read)||!Number.isFinite(end)||!Number.isFinite(generated)||generated>read||end>read)return "unknown";
 return v.freshness==="stale"||read+elapsed-end>86400000?"stale":"fresh";
}
export function coverage(n:Count,denominator:Count){return {numerator:n,denominator,percentage:n!==null&&denominator!==null&&denominator>0?100*n/denominator:null}}
export function sampleMean(p:Pair){return p.samples!==null&&p.samples>0&&p.total!==null?p.total/p.samples:null}
