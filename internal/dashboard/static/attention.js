"use strict";
(function(root){
  const AGE=24*60*60*1000;
  const LIMIT=500;
  function derive(snapshot, revision, now){
    const queue=[];
    const heads=new Map((snapshot.projects||[]).map(p=>[p.id,p.head_sha||""]));
    const append=(type,item,reason,status,at)=>{
      const project=type==="project"?item.id:item.project_id;
      const key=JSON.stringify([!!snapshot.synthetic,type,project,item.id,reason,status,at||"",item.head_sha||"",heads.get(project)||"",item.provenance?.source||"",item.provenance?.reference||""]);
      queue.push({key,project,title:item.title||item.name||"Observation",reason,status,at:at||"",provenance:item.provenance});
    };
    const stale=(type,item,at)=>{
      const parsed=Date.parse(at);
      if(Number.isFinite(parsed)&&now-parsed>AGE)append(type,item,"stale","stale",at);
    };
    for(const p of snapshot.projects||[])stale("project",p,p.observed_at);
    for(const r of snapshot.evidence||[]){
      if(revision[r.id]?.current_status==="failed")append("evidence",r,"failed","failed",r.observed_at);
      stale("evidence",r,r.observed_at);
    }
    for(const r of snapshot.reviews||[]){
      if(r.status==="changes_requested")append("review",r,"review",r.status,r.observed_at);
      stale("review",r,r.observed_at);
    }
    for(const [type,items] of [["task",snapshot.tasks||[]],["milestone",snapshot.milestones||[]]]){
      for(const r of items){
        const at=r.updated_at||r.observed_at;
        if(r.status==="awaiting_owner")append(type,r,"owner",r.status,at);
        if(r.status==="stalled")append(type,r,"blocked",r.status,at);
        stale(type,r,at);
      }
    }
    const priority={failed:0,owner:1,blocked:2,review:3,stale:4};
    queue.sort((a,b)=>priority[a.reason]-priority[b.reason]||(Date.parse(b.at)||0)-(Date.parse(a.at)||0)||a.key.localeCompare(b.key));
    return queue;
  }
  function normalise(value){
    if(!Array.isArray(value))return [];
    return [...new Set(value.filter(v=>typeof v==="string"&&v.length<=2500))].slice(-LIMIT);
  }
  function acknowledge(keys,key){
    return normalise([...keys.filter(v=>v!==key),key]);
  }
  function restore(keys,key){return keys.filter(v=>v!==key)}
  function reconcile(keys,queue){const live=new Set(queue.map(item=>item.key));return normalise(keys.filter(key=>live.has(key)))}
  function normaliseFingerprints(value){
    return Array.isArray(value)?[...new Set(value.filter(v=>typeof v==="string"&&/^[0-9a-f]{64}$/.test(v)))].slice(-LIMIT):[];
  }
  async function fingerprint(key){
    const bytes=await globalThis.crypto.subtle.digest("SHA-256",new TextEncoder().encode(key));
    return [...new Uint8Array(bytes)].map(n=>n.toString(16).padStart(2,"0")).join("");
  }
  function storeFingerprints(storage,key,values){
    const hashes=normaliseFingerprints(values);
    if(hashes.length)storage.setItem(key,JSON.stringify(hashes));
    else storage.removeItem(key);
    return hashes;
  }
  const api={derive,normalise,acknowledge,restore,reconcile,normaliseFingerprints,fingerprint,storeFingerprints,LIMIT};
  if(typeof module==="object"&&module.exports)module.exports=api;
  else root.MissionAttention=api;
})(globalThis);
