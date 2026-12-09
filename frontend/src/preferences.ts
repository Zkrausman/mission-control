import {normalizeFingerprints} from "./domain.ts";
export const ACK_KEY="mission-control.react-preview.ack.v1";
export const LAYOUT_KEY="mission-control.react-preview.layout.v1";
export const PANELS=["map","analytics","timeline","operations","knowledge","recent"] as const;
export type Panel=typeof PANELS[number];
export type Layout={dense:boolean;hidden:Panel[]};
export function normalizeLayout(value:unknown):Layout{
 const v=value&&typeof value==="object"?value as Record<string,unknown>:{};
 return {dense:v.dense===true,hidden:Array.isArray(v.hidden)?PANELS.filter(p=>(v.hidden as unknown[]).includes(p)):[]};
}
export function readPreference<T>(key:string,normalize:(v:unknown)=>T):T{
 try{return normalize(JSON.parse(localStorage.getItem(key)||"null"))}catch{return normalize(null)}
}
export function writeAck(values:unknown):boolean{
 try{const clean=normalizeFingerprints(values);if(clean.length)localStorage.setItem(ACK_KEY,JSON.stringify(clean));else localStorage.removeItem(ACK_KEY);return true}catch{return false}
}
export function writeLayout(value:Layout):boolean{
 try{localStorage.setItem(LAYOUT_KEY,JSON.stringify(normalizeLayout(value)));return true}catch{return false}
}
