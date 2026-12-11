const {test}=require("node:test"),assert=require("node:assert/strict");
const {readFileSync}=require("node:fs"),{runInNewContext}=require("node:vm");
const {describe}=require("../internal/dashboard/static/project-visibility.js");

const now=Date.parse("2026-12-11T12:00:00Z");

test("visibility requires an explicit state, source, and valid observation time",()=>{
 assert.deepEqual(describe({id:"legacy"},now),{
  label:"Unknown",freshness:{label:"Unknown",className:"unknown"},
  sourceLabel:"No visibility observation supplied",observedAt:"",
 });
 for(const project of [
  {visibility:"public",visibility_source:"github_public_api"},
  {visibility:"private",visibility_source:"owner_supplied",visibility_observed_at:"not-a-date"},
  {visibility:"mystery",visibility_source:"owner_supplied",visibility_observed_at:"2026-12-11T11:00:00Z"},
  {visibility:"private",visibility_source:"github_public_api",visibility_observed_at:"2026-12-11T11:00:00Z"},
  {visibility:"public",visibility_source:"arbitrary private source",visibility_observed_at:"2026-12-11T11:00:00Z"},
  {visibility:"public",visibility_source:"github_public_api",visibility_observed_at:"2026-12-11T12:01:00Z"},
  {visibility:"public",visibility_source:"github_public_api",visibility_observed_at:"2026-12-11T12:10:00Z"},
 ]) assert.equal(describe(project,now).label,"Unknown");
});

test("fresh public and owner-supplied private states identify their source",()=>{
 const publicState=describe({visibility:"public",visibility_source:"github_public_api",visibility_observed_at:"2026-12-11T11:00:00Z"},now);
 assert.deepEqual(publicState,{label:"Observed Public",freshness:{label:"Fresh",className:"fresh"},sourceLabel:"GitHub public API",observedAt:"2026-12-11T11:00:00Z"});
 const privateState=describe({visibility:"private",visibility_source:"owner_supplied",visibility_observed_at:"2026-12-11T11:00:00Z"},now);
 assert.deepEqual(privateState,{label:"Observed Private",freshness:{label:"Fresh",className:"fresh"},sourceLabel:"Owner-supplied metadata",observedAt:"2026-12-11T11:00:00Z"});
});

test("stale visibility is rendered as last observed rather than current",()=>{
 const state=describe({visibility:"private",visibility_source:"owner_supplied",visibility_observed_at:"2026-12-09T12:00:00Z"},now);
 assert.deepEqual(state,{label:"Last observed Private",freshness:{label:"Stale",className:"stale"},sourceLabel:"Owner-supplied metadata",observedAt:"2026-12-09T12:00:00Z"});
});

test("installed project views render the safe visibility label and load its helper",()=>{
 const app=readFileSync(require.resolve("../internal/dashboard/static/app.js"),"utf8");
 const index=readFileSync(require.resolve("../internal/dashboard/static/index.html"),"utf8");
 const helperTag=index.indexOf('<script src="/project-visibility.js" defer></script>');
 const appTag=index.indexOf('<script src="/app.js" defer></script>');
 assert.ok(helperTag>=0&&helperTag<appTag,"visibility helper must load before app.js");
 const start=app.indexOf("function projectVisibility(project) {");
 const end=app.indexOf("\nfunction recordMatches(",start);
 assert.ok(start>=0&&end>start,"project visibility renderer is missing");
 const el=(tag,className,text)=>({tag,className,textContent:text||"",children:[],append(...children){this.children.push(...children)}});
 const context={MissionProjectVisibility:{describe},dateLabel:value=>"DATE "+value,el};
 const result=runInNewContext(app.slice(start,end)+"\nprojectVisibility({visibility:'private',visibility_source:'owner_supplied',visibility_observed_at:'2026-12-09T12:00:00Z'});",context);
 assert.match(result.children[0].textContent,/Repository visibility · Last observed Private · Stale/);
 assert.match(result.children[0].textContent,/as of DATE 2026-12-09T12:00:00Z/);
 assert.equal(result.children[1].textContent,"Visibility source · Owner-supplied metadata");
});

test("shared dashboard freshness marks future observations unknown",()=>{
 const app=readFileSync(require.resolve("../internal/dashboard/static/app.js"),"utf8");
 const start=app.indexOf("function freshness(timestamp) {");
 const end=app.indexOf("\nfunction statusClass(",start);
 assert.ok(start>=0&&end>start,"shared freshness helper is missing");
 const FixedDate=class extends Date{static now(){return now}};
 const result=runInNewContext(app.slice(start,end)+"\nfreshness('2026-12-11T12:01:00Z');",{Date:FixedDate,STALE_AFTER_MS:24*60*60*1000});
 assert.equal(result.label,"Unknown");
 assert.equal(result.className,"unknown");
});
