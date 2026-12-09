"use strict";
(function(root){
 const MAX=10;
 const panels=["mission-map","delivery-analytics","fleet-timeline","system-pressure","pressure-trends","portfolio","recent-observations","milestones"];
 const clampString=(value,n)=>typeof value==="string"?value.slice(0,n):"";
 function settings(value){
  const v=value&&typeof value==="object"?value:{};
  const hidden=Array.isArray(v.hidden)?[...new Set(v.hidden.filter(x=>panels.includes(x)))]:[];
  return{density:v.density==="compact"?"compact":"comfortable",hidden};
 }
 function filters(value){
  const v=value&&typeof value==="object"?value:{};
  return{query:clampString(v.query,120),project:clampString(v.project,64),status:clampString(v.status,32),attentionReason:clampString(v.attentionReason,32),attentionProject:clampString(v.attentionProject,64),showAck:v.showAck===true};
 }
 function normalise(value){
  const list=Array.isArray(value)?value:[];
  const result=[];
  for(const raw of list.slice(0,MAX)){
   if(!raw||typeof raw!=="object")continue;
   const name=clampString(raw.name,40).trim();
   if(!name||result.some(v=>v.name===name))continue;
   result.push({name,layout:settings(raw.layout),filters:filters(raw.filters)});
  }
  return result;
 }
 function save(list,name,layout,filter){
  const clean=clampString(name,40).trim();
  if(!clean)return{ok:false,views:normalise(list)};
  const views=normalise(list),index=views.findIndex(v=>v.name===clean);
  if(index<0&&views.length>=MAX)return{ok:false,views};
  const value={name:clean,layout:settings(layout),filters:filters(filter)};
  if(index<0)views.push(value);else views[index]=value;
  return{ok:true,views};
 }
 // Consume previous raw preferences once; never leave their deletion
 // dependent on a successful snapshot or valid JSON parse.
 function consumeLegacy(storage,key,normalizer){
  let value=[],available=true,cleared=false;
  try{
   const raw=storage.getItem(key);
   try{value=normalizer(JSON.parse(raw||"[]"))}catch{} // malformed legacy data is discarded
  }catch{available=false}
  try{storage.removeItem(key);cleared=true}catch{available=false}
  return {value,available,cleared};
 }
 function clearKnown(storage,keys){
  let cleared=true;
  for(const key of keys){try{storage.removeItem(key)}catch{cleared=false}}
  return cleared;
 }
 const api={MAX,panels,settings,filters,normalise,save,consumeLegacy,clearKnown};
 if(typeof module==="object"&&module.exports)module.exports=api;else root.MissionViews=api;
})(globalThis);
