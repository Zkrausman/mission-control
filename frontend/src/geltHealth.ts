export type GeltAvailability="disabled"|"unavailable"|"ready";
type Obj=Record<string,unknown>;
const allowed=(raw:unknown,keys:readonly string[],label:string):Obj=>{
 if(!raw||typeof raw!=="object"||Array.isArray(raw))throw Error("Invalid Gelt health "+label);
 const value=raw as Obj;
 if(Object.keys(value).some(key=>!keys.includes(key)))throw Error("Unsupported Gelt health "+label);
 return value;
};
const timestamp=(raw:unknown):string|undefined=>typeof raw==="string"&&/^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d+)?(?:Z|[+-]\d\d:\d\d)$/.test(raw)&&Number.isFinite(Date.parse(raw))?raw:undefined;
const requiredTime=(raw:unknown):string=>timestamp(raw)||(()=>{throw Error("Invalid Gelt health time")})();
const optionalTime=(raw:unknown):string|undefined=>raw===undefined||raw===null?undefined:requiredTime(raw);
const optionalBool=(raw:unknown):boolean|null=>raw===undefined||raw===null?null:typeof raw==="boolean"?raw:(()=>{throw Error("Invalid Gelt health boolean")})();
const count=(raw:unknown):number|null=>raw===undefined||raw===null?null:typeof raw==="number"&&Number.isSafeInteger(raw)&&raw>=0&&raw<=1_000_000?raw:(()=>{throw Error("Invalid Gelt health count")})();
const status=(raw:unknown,values:readonly string[],label:string):string=>typeof raw==="string"&&values.includes(raw)?raw:(()=>{throw Error("Invalid Gelt health "+label)})();

export type GeltControl={state:"available"|"unavailable";observedAt?:string;initialized:boolean|null;breaker:"clear"|"halted"|"unknown";lockout:"clear"|"active"|"unknown";reconciliation:"clear"|"pending"|"unknown";consistent:boolean|null};
export type GeltJournal={state:"available"|"missing"|"invalid"|"unavailable";observedAt?:string;entries:number|null;observations:number|null;riskWithinLimits:number|null;riskLimitExceeded:number|null;riskUnavailable:number|null;breakerClear:number|null;breakerHalted:number|null;breakerUnavailable:number|null};
export type GeltHealthView={state:GeltAvailability;readAt?:string;freshness:"fresh"|"stale"|"unknown";synthetic:boolean;generatedAt?:string;control?:GeltControl;journal?:GeltJournal};

function partition(total:number|null,parts:(number|null)[]):boolean{
 if(total===null)return true;
 const known=parts.filter((n):n is number=>n!==null),sum=known.reduce((a,b)=>a+b,0);
 return sum<=total&&(known.length!==parts.length||sum===total);
}

export function parseGeltHealth(raw:unknown):GeltHealthView{
 const view=allowed(raw,["state","read_at","freshness","snapshot","reason"],"view"),state=status(view.state,["ready","disabled","unavailable"],"availability") as GeltAvailability;
 if(state!=="ready"){
  if(view.snapshot!==undefined&&view.snapshot!==null)throw Error("Unexpected Gelt health snapshot");
  if(view.reason!==undefined&&(typeof view.reason!=="string"||view.reason.length>160))throw Error("Invalid Gelt health reason");
  return {state,freshness:"unknown",synthetic:false};
 }
 if(view.reason!==undefined)throw Error("Unexpected Gelt health reason");
 const readAt=requiredTime(view.read_at),freshness=status(view.freshness,["fresh","stale","unknown"],"freshness") as GeltHealthView["freshness"];
 const snapshot=allowed(view.snapshot,["schema","synthetic","generated_at","provenance","control","journal"],"snapshot");
 if(snapshot.schema!=="gelt-health/v1")throw Error("Unknown Gelt health schema");
 if(snapshot.synthetic!==undefined&&typeof snapshot.synthetic!=="boolean")throw Error("Invalid Gelt health synthetic marker");
 const generatedAt=requiredTime(snapshot.generated_at),generated=Date.parse(generatedAt),read=Date.parse(readAt);
 if(generated>read+5*60*1000)throw Error("Gelt health export exceeds allowed clock skew");
 const provenance=allowed(snapshot.provenance,["control_source","journal_source"],"provenance");
 if(provenance.control_source!=="caller_supplied_recorded_local_control"||provenance.journal_source!=="caller_supplied_analytical_aggregates")throw Error("Unsupported Gelt health provenance");
 const rawControl=allowed(snapshot.control,["state","observed_at","initialized","breaker","lockout","reconciliation","consistent"],"control status");
 const controlState=status(rawControl.state,["available","unavailable"],"control state") as GeltControl["state"];
 const observedAt=optionalTime(rawControl.observed_at),initialized=optionalBool(rawControl.initialized),consistent=optionalBool(rawControl.consistent);
 const breaker=status(rawControl.breaker,["clear","halted","unknown"],"breaker"),lockout=status(rawControl.lockout,["clear","active","unknown"],"lockout"),reconciliation=status(rawControl.reconciliation,["clear","pending","unknown"],"reconciliation");
 if(controlState==="available"?(!observedAt||Date.parse(observedAt)>generated):observedAt!==undefined||initialized!==null||consistent!==null||breaker!=="unknown"||lockout!=="unknown"||reconciliation!=="unknown")throw Error("Inconsistent Gelt control status");
 const control:GeltControl={state:controlState,observedAt,initialized,breaker:breaker as GeltControl["breaker"],lockout:lockout as GeltControl["lockout"],reconciliation:reconciliation as GeltControl["reconciliation"],consistent};
 const rawJournal=allowed(snapshot.journal,["state","observed_at","entries","observations","risk_within_limits","risk_limit_exceeded","risk_unavailable","breaker_clear","breaker_halted","breaker_unavailable"],"journal summary");
 const journalState=status(rawJournal.state,["available","missing","invalid","unavailable"],"journal state") as GeltJournal["state"];
 const journalAt=optionalTime(rawJournal.observed_at),entries=count(rawJournal.entries),observations=count(rawJournal.observations),riskWithinLimits=count(rawJournal.risk_within_limits),riskLimitExceeded=count(rawJournal.risk_limit_exceeded),riskUnavailable=count(rawJournal.risk_unavailable),breakerClear=count(rawJournal.breaker_clear),breakerHalted=count(rawJournal.breaker_halted),breakerUnavailable=count(rawJournal.breaker_unavailable);
 if(journalState==="available"?(!journalAt||Date.parse(journalAt)>generated):journalAt!==undefined||[entries,observations,riskWithinLimits,riskLimitExceeded,riskUnavailable,breakerClear,breakerHalted,breakerUnavailable].some(n=>n!==null))throw Error("Inconsistent Gelt journal status");
 if(journalState==="available"&&(!partition(observations,[riskWithinLimits,riskLimitExceeded,riskUnavailable])||!partition(observations,[breakerClear,breakerHalted,breakerUnavailable])))throw Error("Inconsistent Gelt aggregate counts");
 const journal:GeltJournal={state:journalState,observedAt:journalAt,entries,observations,riskWithinLimits,riskLimitExceeded,riskUnavailable,breakerClear,breakerHalted,breakerUnavailable};
 return {state,readAt,freshness,synthetic:snapshot.synthetic===true,generatedAt,control,journal};
}

export function geltHealthFreshness(view:GeltHealthView,elapsed:number):"fresh"|"stale"|"unknown"{
 const read=Date.parse(view.readAt||""),generated=Date.parse(view.generatedAt||"");
 if(view.state!=="ready"||view.freshness==="unknown"||!Number.isFinite(read)||!Number.isFinite(generated)||generated>read||!Number.isFinite(elapsed)||elapsed<0)return "unknown";
 const times=[generated,...[view.control?.observedAt,view.journal?.observedAt].filter((value):value is string=>value!==undefined).map(Date.parse)];
 if(times.some(at=>!Number.isFinite(at)||at>read))return "unknown";
 return view.freshness==="stale"||times.some(at=>read+elapsed-at>24*60*60*1000)?"stale":"fresh";
}
