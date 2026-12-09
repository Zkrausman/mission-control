"use strict";
(function(root){
 // No observation is fetched by the foreground liveness check.
 const INTERVAL_MS=15000,DEADLINE_MS=5000;
 function create({fetcher=globalThis.fetch, schedule=setTimeout, cancel=clearTimeout,
  interval=INTERVAL_MS,deadline=DEADLINE_MS}={}){
  const reads=new Set();
  let timer=null,generation=0,running=false;
  async function readJSON(path,options={}){
   const controller=new AbortController();
   reads.add(controller);
   const timeout=schedule(()=>controller.abort(),deadline);
   try {
    const response=await fetcher(path,{...options,cache:"no-store",redirect:"error",signal:controller.signal});
    if(!response.ok)throw Error("Private server response unavailable");
    const data=await response.json();
    if(controller.signal.aborted)throw new DOMException("Private server request cancelled","AbortError");
    return data;
   }finally{
    cancel(timeout);reads.delete(controller);
   }
  }
  function start(isVisible,onUnavailable){
   if(running)return;
   running=true;
   const token=++generation;
   const next=()=>{if(running&&token===generation)timer=schedule(check,interval)};
   async function check(){
    timer=null;
    if(!running||token!==generation)return;
    if(!isVisible()){stop();return}
    try{
     const health=await readJSON("/api/health");
     if(!running||token!==generation)return;
     if(health?.status!=="available")throw Error("Private server unavailable");
     if(!isVisible()){stop();return}
     next();
    }catch{
     if(!running||token!==generation)return;
     stop();onUnavailable();
    }
   }
   next();
  }
  function stop(){
   running=false;generation++;
   if(timer!==null){cancel(timer);timer=null}
   for(const controller of reads)controller.abort();
   reads.clear();
  }
  return {readJSON,start,stop};
 }
 const api={create,INTERVAL_MS,DEADLINE_MS};
 if(typeof module==="object"&&module.exports)module.exports=api;else root.MissionConnectivity=api;
})(globalThis);
