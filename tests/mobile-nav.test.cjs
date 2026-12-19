"use strict";
const test=require("node:test"),assert=require("node:assert/strict"),fs=require("node:fs");
const base="internal/dashboard/static/";
const html=fs.readFileSync(base+"index.html","utf8");
const css=fs.readFileSync(base+"fleet-dashboard.css","utf8");
const nav=fs.readFileSync(base+"fleet-dashboard.js","utf8");
test("the dashboard exposes exactly four linked, accessible tabs",()=>{
 const tabs=[...html.matchAll(/<button id="tab-([^"]+)"[^>]*role="tab"[^>]*aria-controls="([^"]+)"/g)];
 assert.deepEqual(tabs.map(m=>[m[1],m[2]]),[["overview","overview"],["inbox","inbox"],["activity","activity"],["system","system"]]);
 for(const [,id] of tabs)assert.match(html,new RegExp('id="'+id+'"[^>]*role="tabpanel"[^>]*aria-labelledby="tab-'+id+'"'));
 assert.match(nav,/ArrowRight/);assert.match(nav,/ArrowLeft/);assert.match(nav,/Home/);assert.match(nav,/End/);
 assert.match(nav,/popstate/);assert.match(nav,/hashchange/);
});
test("mobile layout retains touch targets, safe areas and visible focus",()=>{
 assert.match(css,/@media \(max-width: 760px\)/);
 assert.match(css,/env\(safe-area-inset-top\)/);
 assert.match(css,/\.refresh-button \{ min-height: 44px/);
 assert.match(css,/\.dashboard-tabs button \{ flex: 1; min-width: 0; min-height: 48px/);
 assert.match(css,/focus-visible/);
 assert.doesNotMatch(css,/overflow-x\s*:\s*hidden/);
});
test("source keeps private availability and read-only controls",()=>{
 assert.match(html,/id="availability-screen"/);
 assert.match(html,/<details id="friction-history"/);
 assert.match(html,/<script src="\/fleet-dashboard\.js" defer>/);
 assert.doesNotMatch(html,/friction-(?:save|submit|mutate)/);
});
