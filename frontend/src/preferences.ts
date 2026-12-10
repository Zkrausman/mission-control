import {normalizeFingerprints} from "./domain.ts";
export const ACK_KEY="mission-control.react-preview.ack.v1";
export const LAYOUT_KEY="mission-control.react-preview.layout.v1";
export const PANELS=["map","analytics","timeline","operations","knowledge","recent","milestones","projects"] as const;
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

import {EMPTY_FILTERS,STATUS,type Filters,type View} from "./model.ts";
import type {AttentionReason} from "./domain.ts";
export type AttentionFilters={project:string;reason:AttentionReason|"";include:boolean};
export const EMPTY_ATTENTION:AttentionFilters={project:"",reason:"",include:false};
export type SessionView={name:string;layout:Layout;filters:Filters;attention:AttentionFilters};
export const reconcileProjectFilter=(id:unknown,view:View)=>typeof id==="string"&&view.projects.some(p=>p.id===id)?id:"";
export function reconcileFilters(filters:Filters,view:View):Filters{
 return {project:reconcileProjectFilter(filters.project,view),status:STATUS.includes(filters.status as typeof STATUS[number])?filters.status:"",query:typeof filters.query==="string"?filters.query.slice(0,120):EMPTY_FILTERS.query};
}
export function reconcileAttention(filters:AttentionFilters,view:View):AttentionFilters{
 return {project:reconcileProjectFilter(filters.project,view),reason:["failed","owner","blocked","review","stale"].includes(filters.reason)?filters.reason:"",include:filters.include===true};
}
export function saveView(views:SessionView[],value:SessionView):SessionView[]{
 const name=value.name.trim().slice(0,40);
 if(!name)return views;
 const next={name,layout:normalizeLayout(value.layout),filters:{...value.filters},attention:{...value.attention}};
 if(views.some(v=>v.name===name))return views.map(v=>v.name===name?next:v);
 return views.length<10?[...views,next]:views;
}
