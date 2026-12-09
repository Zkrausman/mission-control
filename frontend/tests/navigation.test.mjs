import test from "node:test";
import assert from "node:assert/strict";
import {chooseActiveSection,readingLine,sectionFromHash,isSectionID,sectionScrollTop,railAdjustment,SECTION_IDS} from "../src/navigation.ts";
const section=(id,top,bottom,visible=true)=>({id,top,bottom,visible});
test("manual viewport scrolling supersedes any previous section selection",()=>{
 const initial=[section("overview",150,300),section("attention",600,1000),section("operations",1200,1900)];
 assert.equal(chooseActiveSection(initial,104,false),"overview");
 const shifted=dy=>initial.map(s=>({...s,top:s.top-dy,bottom:s.bottom-dy}));
 assert.equal(chooseActiveSection(shifted(620),104,false),"attention");
 assert.equal(chooseActiveSection(shifted(1250),104,false),"operations");
 assert.equal(chooseActiveSection(shifted(200),104,false),"overview");
});
test("hidden, missing or zero-height sections never retain the active selection",()=>{
 const s=[section("overview",-400,-200),section("attention",-180,-20,false),section("knowledge",NaN,NaN),section("map",20,20),section("projects",55,800)];
 assert.equal(chooseActiveSection(s,100,false),"projects");
 assert.equal(chooseActiveSection(s.map(x=>({...x,visible:false})),100,false),undefined);
});
test("actual layout positions win; final visible section selected at document bottom",()=>{
 const s=[section("workspace",480,750),section("evidence",-200,400),section("recent",-900,-350),section("timeline",200,300,false)];
 assert.equal(chooseActiveSection(s,100,false),"evidence");
 assert.equal(chooseActiveSection(s,100,true),"workspace");
});
test("sticky header reading line and explicit navigation agree on desktop and phone",()=>{
 for(const [header,height] of [[76,900],[60,390],[120,300]]){
  const line=readingLine(header,height),scroll=sectionScrollTop(170,500,line);
  const nextTop=170+500-scroll;
  assert.ok(nextTop<line);assert.ok(nextTop>=header);
  assert.equal(chooseActiveSection([section("overview",-400,-10),section("attention",nextTop,nextTop+500)],line,false),"attention");
 }
 assert.equal(sectionScrollTop(0,-500,100),0);
});
test("deep links and keyboard navigation use only known generic section fragments",()=>{
 assert.equal(sectionFromHash("#projects"),"projects");assert.equal(sectionFromHash("#workspace"),"workspace");
 assert.equal(sectionFromHash("#preview-main"),undefined);assert.equal(sectionFromHash("#private-project-id"),undefined);
 assert.equal(isSectionID("operations"),true);assert.equal(new Set(SECTION_IDS).size,SECTION_IDS.length);
});
test("nav auto-reveals within rail or phone strip without computing a page offset",()=>{
 assert.equal(railAdjustment(10,50,0,100),0);assert.equal(railAdjustment(-20,20,0,100),-20);
 assert.equal(railAdjustment(85,140,0,100),40);assert.equal(railAdjustment(500,540,100,480),60);
});
