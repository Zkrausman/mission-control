import {parseView,type View} from "./model.ts";
const MAX_VIEW_BYTES=7*1024*1024;

async function readBounded(response:Response,signal:AbortSignal,max=MAX_VIEW_BYTES):Promise<string>{
 if(!response.body)throw Error("View unavailable");
 const reader=response.body.getReader(),decoder=new TextDecoder("utf-8",{fatal:true});
 let total=0,text="";
 try{
  while(true){
   const {done,value}=await reader.read();
   if(signal.aborted)throw Error("View unavailable");
   if(done)break;
   total+=value.byteLength;
   if(total>max){await reader.cancel();throw Error("View exceeds bound")}
   text+=decoder.decode(value,{stream:true});
  }
  return text+decoder.decode();
 }finally{reader.releaseLock()}
}

// Only the existing same-origin, read-only view is used. Demo mode is a
// separate build/dev mode and never contacts the production endpoint.
export async function readView(refresh:boolean,signal:AbortSignal):Promise<View>{
 if(import.meta.env.MODE==="demo"){
  const demo=await import("../fixtures/synthetic-view.json");
  if(signal.aborted)throw new DOMException("Cancelled","AbortError");
  return parseView(demo.default);
 }
 const response=await fetch("/api/view"+(refresh?"?refresh=1":""),{
  method:"GET",headers:{Accept:"application/json"},cache:"no-store",redirect:"error",signal
 });
 if(!response.ok)throw Error("View unavailable");
 const body=await readBounded(response,signal);
 if(signal.aborted)throw Error("View unavailable");
 return parseView(JSON.parse(body));
}

export type ExtraPath="/api/coordination"|"/api/knowledge-usage"|"/api/system-metrics"|"/api/delivery-evidence"|"/api/gelt-health"|"/api/queue-view";
export async function readExtra(path:ExtraPath,signal:AbortSignal):Promise<unknown>{
 if(import.meta.env.MODE==="demo"){
  const demo=await import("../fixtures/synthetic-extras.json");
  if(signal.aborted)throw new DOMException("Cancelled","AbortError");
  return demo.default[path];
 }
 const response=await fetch(path,{method:"GET",headers:{Accept:"application/json"},cache:"no-store",redirect:"error",signal});
 if(!response.ok)throw Error("Observation unavailable");
 return JSON.parse(await readBounded(response,signal,{"/api/coordination":512*1024,"/api/knowledge-usage":128*1024,"/api/system-metrics":64*1024,"/api/delivery-evidence":32*1024,"/api/gelt-health":32*1024,"/api/queue-view":4*1024*1024}[path]));
}
export async function readHealth(signal:AbortSignal):Promise<boolean>{
 if(import.meta.env.MODE==="demo")return true;
 const response=await fetch("/api/health",{method:"GET",headers:{Accept:"application/json"},cache:"no-store",redirect:"error",signal});
 if(!response.ok)return false;
 const raw=JSON.parse(await readBounded(response,signal,1024));
 return raw?.status==="available";
}
