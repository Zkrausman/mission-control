"use strict";

// Only this generic fallback document and its presentation assets are cached.
// Never intercept API requests, arbitrary navigation or dashboard resources.
const CACHE = "mission-control-offline-v1";
const OFFLINE = "/offline.html";
const ASSETS = [OFFLINE, "/offline.css", "/icons/icon-192.png"];
const NAVIGATION = new Set(["/", "/index.html", OFFLINE]);
self.addEventListener("install", event => {
  event.waitUntil((async () => {
    const cache = await caches.open(CACHE);
    await cache.addAll(ASSETS.map(path => new Request(path, {cache:"reload", redirect:"error"})));
    await self.skipWaiting();
  })());
});
self.addEventListener("activate", event => {
  event.waitUntil((async () => {
    for (const key of await caches.keys()) {
      if (key.startsWith("mission-control-offline-") && key !== CACHE) await caches.delete(key);
    }
    await self.clients.claim();
  })());
});
self.addEventListener("fetch", event => {
  const request = event.request;
  const url = new URL(request.url);
  if (request.method !== "GET" || url.origin !== self.location.origin) return;
  if (request.mode === "navigate" && NAVIGATION.has(url.pathname)) {
    event.respondWith((async () => {
      try {
        const response = await fetch(request, {cache:"no-store"});
        if (response.ok) return response;
      } catch {}
      // The fallback is a static, data-free document, not a stale app shell.
      return (await caches.open(CACHE)).match(OFFLINE).then(response => response || Response.error());
    })());
  } else if (request.mode !== "navigate" && !url.search && ASSETS.includes(url.pathname)) {
    event.respondWith((async () => (await caches.open(CACHE)).match(url.pathname).then(response => response || fetch(request)))());
  }
});
