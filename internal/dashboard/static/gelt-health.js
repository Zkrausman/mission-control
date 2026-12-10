"use strict";
(function(root){
 const fields={view:["state","read_at","freshness","snapshot","reason"],snapshot:["schema","synthetic","generated_at","provenance","control","journal"],provenance:["control_source","journal_source"],control:["state","observed_at","initialized","breaker","lockout","reconciliation","consistent"],journal:["state","observed_at","entries","observations","risk_within_limits","risk_limit_exceeded","risk_unavailable","breaker_clear","breaker_halted","breaker_unavailable"]};
 const obj=(value,allowed,label)=>{
  if(!value||typeof value!=="object"||Array.isArray(value))throw Error("Invalid Gelt health "+label);
  if(Object.keys(value).some(key=>!allowed.includes(key)))throw Error("Unsupported Gelt health "+label);
  return value;
 };
 const time=value=>typeof value==="string"&&/^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d+)?(?:Z|[+-]\d\d:\d\d)$/.test(value)&&Number.isFinite(Date.parse(value))?value:undefined;
 const requiredTime=value=>time(value)||(()=>{throw Error("Invalid Gelt health time")})();
 const optionalTime=value=>value===undefined||value===null?undefined:requiredTime(value);
 const bool=value=>value===undefined||value===null?null:typeof value==="boolean"?value:(()=>{throw Error("Invalid Gelt health boolean")})();
 const count=value=>value===undefined||value===null?null:Number.isSafeInteger(value)&&value>=0&&value<=1000000?value:(()=>{throw Error("Invalid Gelt health count")})();
 const oneOf=(value,choices,label)=>typeof value==="string"&&choices.includes(value)?value:(()=>{throw Error("Invalid Gelt health "+label)})();
 const partition=(total,parts)=>{
  if(total===null)return true;
  const known=parts.filter(value=>value!==null),sum=known.reduce((a,b)=>a+b,0);
  return sum<=total&&(known.length!==parts.length||sum===total);
 };
 function parse(raw){
  const view=obj(raw,fields.view,"view"),state=oneOf(view.state,["ready","disabled","unavailable"],"availability");
  if(state!=="ready"){
   if(view.snapshot!==undefined&&view.snapshot!==null)throw Error("Unexpected Gelt health snapshot");
   if(view.reason!==undefined&&(typeof view.reason!=="string"||view.reason.length>160))throw Error("Invalid Gelt health reason");
   return {state,freshness:"unknown",synthetic:false};
  }
  if(view.reason!==undefined)throw Error("Unexpected Gelt health reason");
  const readAt=requiredTime(view.read_at),freshness=oneOf(view.freshness,["fresh","stale","unknown"],"freshness"),snapshot=obj(view.snapshot,fields.snapshot,"snapshot");
  if(snapshot.schema!=="gelt-health/v1"||snapshot.synthetic!==undefined&&typeof snapshot.synthetic!=="boolean")throw Error("Invalid Gelt health schema");
  const generatedAt=requiredTime(snapshot.generated_at);
  if(Date.parse(generatedAt)>Date.parse(readAt)+5*60*1000)throw Error("Gelt health export exceeds allowed clock skew");
  const provenance=obj(snapshot.provenance,fields.provenance,"provenance");
  if(provenance.control_source!=="caller_supplied_recorded_local_control"||provenance.journal_source!=="caller_supplied_analytical_aggregates")throw Error("Unsupported Gelt health provenance");
  const c=obj(snapshot.control,fields.control,"control status"),controlState=oneOf(c.state,["available","unavailable"],"control state");
  const controlAt=optionalTime(c.observed_at),initialized=bool(c.initialized),consistent=bool(c.consistent),breaker=oneOf(c.breaker,["clear","halted","unknown"],"breaker"),lockout=oneOf(c.lockout,["clear","active","unknown"],"lockout"),reconciliation=oneOf(c.reconciliation,["clear","pending","unknown"],"reconciliation");
  if(controlState==="available"?(!controlAt||Date.parse(controlAt)>Date.parse(generatedAt)):controlAt!==undefined||initialized!==null||consistent!==null||breaker!=="unknown"||lockout!=="unknown"||reconciliation!=="unknown")throw Error("Inconsistent Gelt control status");
  const j=obj(snapshot.journal,fields.journal,"journal summary"),journalState=oneOf(j.state,["available","missing","invalid","unavailable"],"journal state");
  const journalAt=optionalTime(j.observed_at),entries=count(j.entries),observations=count(j.observations),riskWithinLimits=count(j.risk_within_limits),riskLimitExceeded=count(j.risk_limit_exceeded),riskUnavailable=count(j.risk_unavailable),breakerClear=count(j.breaker_clear),breakerHalted=count(j.breaker_halted),breakerUnavailable=count(j.breaker_unavailable);
  const values=[entries,observations,riskWithinLimits,riskLimitExceeded,riskUnavailable,breakerClear,breakerHalted,breakerUnavailable];
  if(journalState==="available"?(!journalAt||Date.parse(journalAt)>Date.parse(generatedAt)):journalAt!==undefined||values.some(value=>value!==null))throw Error("Inconsistent Gelt journal status");
  if(journalState==="available"&&(!partition(observations,[riskWithinLimits,riskLimitExceeded,riskUnavailable])||!partition(observations,[breakerClear,breakerHalted,breakerUnavailable])))throw Error("Inconsistent Gelt aggregate counts");
  return {state,readAt,freshness,synthetic:snapshot.synthetic===true,generatedAt,control:{state:controlState,observedAt:controlAt,initialized,breaker,lockout,reconciliation,consistent},journal:{state:journalState,observedAt:journalAt,entries,observations,riskWithinLimits,riskLimitExceeded,riskUnavailable,breakerClear,breakerHalted,breakerUnavailable}};
 }
 function freshness(view,elapsed){
  const read=Date.parse(view?.readAt||""),generated=Date.parse(view?.generatedAt||"");
  if(view?.state!=="ready"||view.freshness==="unknown"||!Number.isFinite(read)||!Number.isFinite(generated)||generated>read||!Number.isFinite(elapsed)||elapsed<0)return "unknown";
  const times=[generated,...[view.control?.observedAt,view.journal?.observedAt].filter(value=>value!==undefined).map(value=>Date.parse(value))];
  if(times.some(value=>!Number.isFinite(value)||value>read))return "unknown";
  return view.freshness==="stale"||times.some(value=>read+elapsed-value>86400000)?"stale":"fresh";
 }
 const api={parse,freshness};
 if(typeof module==="object"&&module.exports)module.exports=api;else root.MissionGeltHealth=api;
})(globalThis);
