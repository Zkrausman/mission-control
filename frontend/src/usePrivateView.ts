import {useCallback,useEffect,useRef,useState} from "react";
import {flushSync} from "react-dom";
import {readView} from "./api.ts";
import type {View} from "./model.ts";

export type PrivateState={kind:"connecting"|"unavailable"}|{kind:"ready";view:View};
const DEADLINE_MS=5000;
const visible=()=>document.visibilityState==="visible"&&navigator.onLine!==false;

export function usePrivateView(){
 const [state,setState]=useState<PrivateState>({kind:"connecting"});
 const generation=useRef(0),pending=useRef<AbortController|null>(null);
 const invalidate=useCallback(()=>{
  generation.current++;pending.current?.abort();pending.current=null;
 },[]);
 const lock=useCallback(()=>{
  invalidate();
  // Visibility/offline events discard the rendered private view immediately.
  flushSync(()=>setState({kind:"unavailable"}));
 },[invalidate]);
 const refresh=useCallback(async (explicit=false)=>{
  invalidate();
  if(!visible()){setState({kind:"unavailable"});return}
  const token=generation.current,controller=new AbortController();pending.current=controller;
  const timer=window.setTimeout(()=>controller.abort(),DEADLINE_MS);
  setState({kind:"connecting"});
  try{
   const view=await readView(explicit,controller.signal);
   if(token!==generation.current)return;
   if(controller.signal.aborted||!visible()){setState({kind:"unavailable"});return}
   setState({kind:"ready",view});
  }catch{
   if(token===generation.current)setState({kind:"unavailable"});
  }finally{
   window.clearTimeout(timer);if(pending.current===controller)pending.current=null;
  }
 },[invalidate]);
 useEffect(()=>{
  const onVisible=()=>{if(visible())void refresh();else lock()};
  const restored=(e:PageTransitionEvent)=>{if(e.persisted)onVisible()};
  window.addEventListener("offline",lock);window.addEventListener("online",onVisible);
  window.addEventListener("pagehide",lock);window.addEventListener("pageshow",restored);
  document.addEventListener("visibilitychange",onVisible);
  void refresh();
  return()=>{
   invalidate();
   window.removeEventListener("offline",lock);window.removeEventListener("online",onVisible);
   window.removeEventListener("pagehide",lock);window.removeEventListener("pageshow",restored);
   document.removeEventListener("visibilitychange",onVisible);
  };
 },[invalidate,lock,refresh]);
 return {state,refresh};
}
