import {useCallback,useEffect,useRef,useState} from "react";
import {readExtra,type ExtraPath} from "./api.ts";
export type ObservationState<T>={kind:"loading"|"unavailable"}|{kind:"ready";value:T;readStart:number};
export function useObservation<T>(path:ExtraPath,parse:(raw:unknown)=>T){
 const [state,setState]=useState<ObservationState<T>>({kind:"loading"});
 const generation=useRef(0),pending=useRef<AbortController|null>(null);
 const read=useCallback(async()=>{
  const token=++generation.current;pending.current?.abort();const c=new AbortController();pending.current=c;
  const start=performance.now(),timeout=window.setTimeout(()=>c.abort(),5000);
  setState({kind:"loading"});
  try{
   const result=parse(await readExtra(path,c.signal));
   if(token!==generation.current)return;
   setState(c.signal.aborted?{kind:"unavailable"}:{kind:"ready",value:result,readStart:start});
  }catch{if(token===generation.current)setState({kind:"unavailable"})}
  finally{window.clearTimeout(timeout);if(pending.current===c)pending.current=null}
 },[path,parse]);
 useEffect(()=>{void read();return()=>{generation.current++;pending.current?.abort();pending.current=null}},[read]);
 return {state,read};
}
