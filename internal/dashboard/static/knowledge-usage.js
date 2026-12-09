"use strict";
(function(root){
 const MODES=["lexical","semantic","hybrid","other"],STALE_MS=24*60*60*1000;
 const REVIEW_FIELDS=["unique_decision_groups","supported","partial","unsupported","reviewed_misses","reused_decision_groups"];
 const count=n=>Number.isSafeInteger(n)&&n>=0&&n<=1_000_000_000?n:null;
 const latency=n=>Number.isFinite(n)&&n>=0&&n<=600000?n:null;
 function sumSearches(searches){
  const values=MODES.map(mode=>count(searches?.[mode]));
  return values.every(v=>v!==null)?values.reduce((sum,n)=>sum+n,0):null;
 }
 function aggregateSearches(providers){
  return MODES.map(mode=>{
   const numbers=providers.map(p=>count(p?.searches?.[mode])),known=numbers.filter(n=>n!==null);
   return {mode,count:providers.length>0&&known.length===providers.length?known.reduce((sum,n)=>sum+n,0):null,known:known.length,total:providers.length};
  });
 }
 function reviewCounts(reviewed){
  return Object.fromEntries(REVIEW_FIELDS.map(key=>[key,count(reviewed?.[key])]));
 }
 function freshness(view,elapsed){
  const read=Date.parse(view?.read_at),end=Date.parse(view?.snapshot?.window?.end),generated=Date.parse(view?.snapshot?.generated_at);
  if(view?.state!=="ready"||!Number.isFinite(read)||!Number.isFinite(end)||!Number.isFinite(generated)||!Number.isFinite(elapsed)||elapsed<0||view.freshness==="unknown"||generated>read||end>read)return "unknown";
  if(view.freshness==="stale"||read+elapsed-end>STALE_MS)return "stale";
  return view.freshness==="fresh"?"fresh":"unknown";
 }
 function providerFreshness(provider,view,elapsed){
  const age=freshness(view,elapsed),observed=Date.parse(provider?.observed_at),read=Date.parse(view?.read_at);
  if(age==="stale")return "stale";
  if(age!=="fresh"||!Number.isFinite(observed)||observed>read)return "unknown";
  return read+elapsed-observed>STALE_MS?"stale":"fresh";
 }
 function provider(p){
  return {slot:p.slot,observed_at:p.observed_at,searches:Object.fromEntries(MODES.map(mode=>[mode,count(p.searches?.[mode])])),
   searchTotal:sumSearches(p.searches),reviewed:reviewCounts(p.reviewed),latency:latency(p.latency_p95_ms),latencySamples:count(p.latency_samples)};
 }
 const api={MODES,REVIEW_FIELDS,sumSearches,aggregateSearches,reviewCounts,freshness,providerFreshness,provider,STALE_MS};
 if(typeof module==="object"&&module.exports)module.exports=api;else root.MissionKnowledgeUsage=api;
})(globalThis);
