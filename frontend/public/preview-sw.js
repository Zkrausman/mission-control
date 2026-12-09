"use strict";
// This worker is strictly for the separate /react-preview/ acceptance scope.
// It is not the installed dashboard's root service worker.
const PREFIX="/react-preview/";
const CACHE="mission-control-react-preview-offline-v4";
const OFFLINE=PREFIX+"preview-offline.html";
const ASSETS=[OFFLINE,PREFIX+"preview-offline.css",PREFIX+"preview-icons/icon-192.png"];
const NAV=new Set([PREFIX,PREFIX+"index.html",OFFLINE]);
const scoped=()=>new URL(self.registration.scope).pathname===PREFIX;
self.addEventListener("install",event=>{
 if(!scoped())return;
 event.waitUntil((async()=>{const c=await caches.open(CACHE);await c.addAll(ASSETS.map(path=>new Request(path,{cache:"reload",redirect:"error"})));await self.skipWaiting()})());
});
self.addEventListener("activate",event=>{
 if(!scoped())return;
 event.waitUntil((async()=>{for(const name of await caches.keys())if(name.startsWith("mission-control-react-preview-offline-")&&name!==CACHE)await caches.delete(name);await self.clients.claim()})());
});
self.addEventListener("fetch",event=>{
 if(!scoped())return;
 const r=event.request,u=new URL(r.url);
 if(r.method!=="GET"||u.origin!==self.location.origin)return;
 if(r.mode==="navigate"&&NAV.has(u.pathname)){
  event.respondWith((async()=>{try{const response=await fetch(r,{cache:"no-store"});if(response.ok)return response}catch{}return (await(await caches.open(CACHE)).match(OFFLINE))||Response.error()})());
 }else if(r.mode!=="navigate"&&!u.search&&ASSETS.includes(u.pathname)){
  event.respondWith((async()=> (await(await caches.open(CACHE)).match(u.pathname))||fetch(r))());
 }
});
