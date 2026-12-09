"use strict";
(function(root){
 const FRESH_MS=30000;
 const validPercent=n=>Number.isFinite(n)&&n>=0&&n<=100;
 function viewAge(view,elapsed){
  const read=Date.parse(view?.read_at),updated=Date.parse(view?.updated_at);
  if(!view||view.state!=="ready"||!Number.isFinite(read)||!Number.isFinite(updated)||updated>read||!Number.isFinite(elapsed)||elapsed<0)return "unknown";
  return elapsed>FRESH_MS?"stale":"fresh";
 }
 function reservationStatus(view,elapsed){
  const job=view?.active,age=viewAge(view,elapsed);
  if(!job)return age==="fresh"?"No active reservation recorded":age==="stale"?"No active reservation in last read":"Active reservation unknown";
  const lease=Date.parse(job.lease_until),read=Date.parse(view.read_at);
  if(job.lease_stale===true||(Number.isFinite(lease)&&Number.isFinite(read)&&Number.isFinite(elapsed)&&elapsed>=0&&lease<=read+elapsed))return age==="fresh"?"Expired lease · owner confirmation required":"Last observed lease expired · refresh and owner confirmation required";
  if(age!=="fresh"||!Number.isFinite(lease))return "Last observed "+(job.state||"active")+" · unverified";
  return "Recorded "+job.state+" · advisory lease";
 }
 function memoryWarning(sample,age){
  if(age!=="fresh")return {state:"unknown",label:age==="stale"?"Stale memory sample":"Memory pressure unavailable",some:"Unknown",full:"Unknown",reasons:["Fresh local metrics are required; no reservation decision is inferred."]};
  const p=sample?.pressure?.memory,some=p?.some?.avg10,full=p?.full?.avg10;
  const reasons=[];let severity=0;const missing=!validPercent(some)||!validPercent(full);
  function check(value,warn,critical,name){
   if(!validPercent(value))return;
   if(value>=critical){severity=Math.max(severity,2);reasons.push(name+" is at least "+critical+"%")}
   else if(value>=warn){severity=Math.max(severity,1);reasons.push(name+" is at least "+warn+"%")}
  }
  check(some,5,20,"Memory PSI some avg10");check(full,1,5,"Memory PSI full avg10");
  const paging=sample?.pressure?.paging;
  const comparable=Number.isFinite(paging?.interval_seconds)&&paging.interval_seconds>0&&paging.interval_seconds<=60;
  const pages=n=>Number.isSafeInteger(n)&&n>=0;
  if(comparable&&((pages(paging.swap_in_pages)&&paging.swap_in_pages>0)||(pages(paging.swap_out_pages)&&paging.swap_out_pages>0))){
   severity=Math.max(severity,1);reasons.push("Swap paging observed in comparable sample interval");
  }
  if(missing)reasons.push("One or more memory PSI windows are unavailable");
  if(!comparable||!pages(paging?.swap_in_pages)||!pages(paging?.swap_out_pages))reasons.push("Comparable swap paging unavailable");
  const state=severity===2?"critical":severity===1?"caution":missing?"unknown":"low_observed";
  const label={critical:"Critical · measured memory stalls",caution:"Caution · observed memory pressure",unknown:"Unknown · incomplete memory PSI",low_observed:"Measured memory stalls below warning thresholds"}[state];
  if(!reasons.length)reasons.push("Observed memory stalls and paging did not cross advisory thresholds; capacity is not guaranteed");
  return {state,label,some:validPercent(some)?some.toFixed(2)+"%":"Unknown",full:validPercent(full)?full.toFixed(2)+"%":"Unknown",reasons};
 }
 const api={viewAge,reservationStatus,memoryWarning,FRESH_MS};
 if(typeof module==="object"&&module.exports)module.exports=api;else root.MissionCoordination=api;
})(globalThis);
