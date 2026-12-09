"use strict";
(function(root){
 const bytes=n=>Number.isSafeInteger(n)&&n>=0;
 const percent=n=>Number.isFinite(n)&&n>=0&&n<=100;
 function byteLabel(n){
  if(!bytes(n))return "Unknown";
  if(n===0)return "0 B";
  for(const [unit,size] of [["TiB",2**40],["GiB",2**30],["MiB",2**20],["KiB",2**10]]){
   if(n>=size)return (n/size).toFixed(n/size>=10?1:2)+" "+unit;
  }
  return n+" B";
 }
 function capacity(kind,reading){
  const title={ram:"RAM available",swap:"Swap occupied",tmp:"RAM-backed /tmp"}[kind];
  const fallback={title,value:"Unknown",detail:reading?.reason||"Capacity measurement unavailable",source:reading?.source||"Unknown source",percent:null,meterLabel:""};
  if(kind==="swap"&&reading?.state==="not_configured"&&reading.total_bytes===0&&reading.occupied_bytes===0){
   return {...fallback,value:"Not configured",detail:"0 B configured swap"};
  }
  if(kind==="tmp"&&reading?.state==="not_ram_backed")return {...fallback,value:"Not RAM-backed"};
  if(kind==="tmp"&&reading?.state==="unbounded")return {...fallback,value:"No bounded quota"};
  if(reading?.state!=="available")return fallback;
  const {total_bytes:t,available_bytes:a,occupied_bytes:o}=reading;
  if(!bytes(t)||t===0||!bytes(a)||a>t)return fallback;
  if(kind==="ram")return {...fallback,value:byteLabel(a),detail:byteLabel(t)+" total · "+(a/t*100).toFixed(1)+"% available",percent:a/t*100,meterLabel:"RAM available percentage"};
  if(!bytes(o)||o>t-a)return fallback;
  return {...fallback,value:byteLabel(o),detail:byteLabel(t)+" total · "+byteLabel(a)+" available · "+(o/t*100).toFixed(1)+"% occupied",percent:o/t*100,meterLabel:title+" percentage"};
 }
 function memoryPressure(reading){
  const some=reading?.some?.avg10,full=reading?.full?.avg10;
  return {title:"Memory stalls · 10s",value:percent(some)?some.toFixed(2)+"% some":"Some unknown",detail:percent(full)?full.toFixed(2)+"% full":"Full unknown",source:reading?.source||"Unknown source",percent:null,meterLabel:"",
   note:(!percent(some)||!percent(full))?(reading?.reason||"Incomplete PSI observations"):"Share of wall-clock time stalled; not RAM use"};
 }
 function advisory(sample,age){
  if(age!=="fresh")return {state:"unknown",label:age==="stale"?"Stale · resample":"Unknown · no fresh capacity evidence",reasons:[age==="disabled"?"Local metrics disabled":"Obtain a fresh local sample before interpreting headroom."]};
  const a=sample?.resources?.headroom;
  const states={critical:"Critical · limited headroom",caution:"Caution · resource warning",observed_headroom:"Measured headroom · no warning threshold crossed",unknown:"Unknown · incomplete observations"};
  const state=a&&Object.hasOwn(states,a.state)?a.state:"unknown";
  return {state,label:states[state],reasons:Array.isArray(a?.reasons)&&a.reasons.length?a.reasons:["Applicable resource observations unavailable"]};
 }
 const api={byteLabel,capacity,memoryPressure,advisory};
 if(typeof module==="object"&&module.exports)module.exports=api;else root.MissionResources=api;
})(globalThis);
