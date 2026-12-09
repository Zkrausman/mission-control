// The dashboard is one continuous document. These generic section IDs are
// the only values that may enter its navigation hash or section selection.
export const DESTINATIONS=[
 ["overview","Overview","◫"],["attention","Attention","!"],["decisions","Decisions","◇"],
 ["operations","Resources","▤"],["knowledge","Knowledge","◎"],["map","Map","⌘"],
 ["projects","Workspace","⊞"],["reviews","Reviews","✓"],["tasks","Tasks","▦"],
 ["milestones","Milestones","➝"],["analytics","Analytics","▥"],["timeline","Timeline","↺"],
 ["recent","Recent","◷"],["evidence","Evidence","≡"],["workspace","Settings","⚙"]
] as const;
export type SectionID=typeof DESTINATIONS[number][0];
export const SECTION_IDS=DESTINATIONS.map(d=>d[0]);
export function isSectionID(value:string):value is SectionID{return SECTION_IDS.some(id=>id===value)}
export function sectionFromHash(hash:string):SectionID|undefined{
 const value=hash.startsWith("#")?hash.slice(1):hash;return isSectionID(value)?value:undefined;
}
export type SectionPosition={id:SectionID;top:number;bottom:number;visible:boolean};
// Reading line: just below the measured sticky header, clamped to the
// viewport. At the true document bottom the last visible section wins.
export function readingLine(headerBottom:number,height:number):number{
 return Math.min(Math.max(1,height-1),Math.max(24,(Number.isFinite(headerBottom)?Math.max(0,headerBottom):0)+24));
}
export function chooseActiveSection(sections:SectionPosition[],line:number,atBottom:boolean):SectionID|undefined{
 const visible=sections.filter(s=>s.visible&&Number.isFinite(s.top)&&Number.isFinite(s.bottom)&&s.bottom>s.top)
  .sort((a,b)=>a.top-b.top);
 if(!visible.length)return undefined;
 if(atBottom)return visible.at(-1)!.id;
 let active=visible[0].id;
 for(const section of visible){if(section.top>line+1)break;active=section.id}
 return active;
}
export function sectionScrollTop(scrollY:number,sectionTop:number,line:number):number{
 return Math.max(0,scrollY+sectionTop-Math.max(0,line-8));
}
export function railAdjustment(start:number,end:number,railStart:number,railEnd:number):number{
 if(start<railStart)return start-railStart;
 if(end>railEnd)return end-railEnd;
 return 0;
}
