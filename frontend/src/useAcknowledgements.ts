import {useEffect,useMemo,useState} from "react";
import {fingerprint,normalizeFingerprints} from "./domain.ts";
import {ACK_KEY,readPreference,writeAck} from "./preferences.ts";
export function useAcknowledgements(keys:string[],reconcile:boolean){
 const signature=JSON.stringify(keys),[hashes,setHashes]=useState(()=>readPreference(ACK_KEY,normalizeFingerprints));
 const [mapping,setMapping]=useState<{signature:string;ids:Map<string,string>;persistent:boolean}|null>(null);
 const [session,setSession]=useState<string[]>([]);
 const [storageOK,setStorageOK]=useState(true);
 useEffect(()=>{
  let alive=true;
  const raw=JSON.parse(signature) as string[];
  (async()=>{
   try{const digests=await Promise.all(raw.map(fingerprint));if(alive)setMapping({signature,ids:new Map(raw.map((k,i)=>[k,digests[i]])),persistent:true})}
   catch{if(alive)setMapping({signature,ids:new Map(raw.map(k=>[k,k])),persistent:false})}
  })();
  return()=>{alive=false};
 },[signature]);
 const current=mapping?.signature===signature?mapping:null;
 useEffect(()=>{
  if(!current||!reconcile)return;
  const live=new Set(current.ids.values());
  if(current.persistent)setHashes(old=>{const next=old.filter(k=>live.has(k));return next.length===old.length?old:next});
  else setSession(old=>{const next=old.filter(k=>live.has(k));return next.length===old.length?old:next});
 },[current,reconcile]);
 useEffect(()=>{if(current?.persistent)setStorageOK(writeAck(hashes))},[hashes,current?.persistent]);
 const acknowledged=useMemo(()=>new Set(current?.persistent?hashes:session),[current,hashes,session]);
 function toggle(key:string){
  const id=current?.ids.get(key);if(id===undefined||!current)return;
  const update=(old:string[])=>old.includes(id)?old.filter(k=>k!==id):[...old,id].slice(-500);
  if(current.persistent)setHashes(update);else setSession(update);
 }
 function clear(){setHashes([]);setSession([]);setStorageOK(writeAck([]))}
 return {isAcknowledged:(key:string)=>{const id=current?.ids.get(key);return id!==undefined&&acknowledged.has(id)},toggle,clear,ready:!!current,persistent:!!current?.persistent&&storageOK,count:acknowledged.size};
}
