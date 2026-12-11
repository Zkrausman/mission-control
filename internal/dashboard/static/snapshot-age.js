"use strict";
(function(root){
 const STALE_AFTER_MS=24*60*60*1000;

 function freshness(timestamp,now=Date.now()){
  if(!timestamp)return {label:"Unknown",className:"unknown"};
  const age=now-Date.parse(timestamp);
  if(!Number.isFinite(age)||age<0)return {label:"Unknown",className:"unknown"};
  if(age>STALE_AFTER_MS)return {label:"Stale",className:"stale"};
  return {label:"Fresh",className:"fresh"};
 }

 // A last-good snapshot is stale when refresh failed, is still running, or its data aged out.
 function snapshotAge(view,now=Date.now()){
  const age=freshness(view?.snapshot?.generated_at,now);
  const status=age.className==="fresh"&&(view.stale||view.refresh_state!=="ready")
   ? {label:"Stale",className:"stale"}:age;
  const text=status.className==="unknown"?"Snapshot age unknown":status.label+" snapshot";
  return {
   ...status,
   text,
   badge:status.className==="unknown"?"SNAPSHOT AGE UNKNOWN":text.toUpperCase(),
   mapText:status.className==="unknown"&&view.refresh_state!=="ready"
    ? "Last-good snapshot · age unknown":text
  };
 }

 const api={freshness,snapshotAge};
 if(typeof module==="object"&&module.exports)module.exports=api;
 else root.MissionSnapshotAge=api;
})(globalThis);
