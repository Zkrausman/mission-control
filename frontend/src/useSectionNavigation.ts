import {useCallback,useEffect,useLayoutEffect,useRef,useState,type Dispatch,type SetStateAction} from "react";
import {SECTION_IDS,chooseActiveSection,isSectionID,readingLine,sectionFromHash,sectionScrollTop,railAdjustment,type SectionID} from "./navigation.ts";
import {PANELS,type Layout} from "./preferences.ts";
type HistoryMode="push"|"none";
const visible=(element:HTMLElement|null):element is HTMLElement=>!!element&&!element.closest("[hidden]")&&element.getClientRects().length>0;

// Viewport-driven active state, not a selected tab model. All panels remain
// mounted (until the existing privacy lock), so filters and preferences are
// not reset just because the user scrolls or navigates.
export function useSectionNavigation(enabled:boolean,layout:Layout,setLayout:Dispatch<SetStateAction<Layout>>){
 const [active,setActive]=useState<SectionID>("overview"),navRef=useRef<HTMLElement>(null);
 const frame=useRef<number|null>(null),pending=useRef<SectionID|null>(null);
 const sync=useCallback(()=>{
  if(!enabled||frame.current!==null)return;
  frame.current=window.requestAnimationFrame(()=>{
   frame.current=null;
   const line=readingLine(document.querySelector("header.relay-header")?.getBoundingClientRect().bottom||0,window.innerHeight);
   const requested=pending.current;
   if(requested){
    const target=document.getElementById(requested);
    // A requested hidden panel is revealed through React layout state.
    // Its layout effect schedules another frame after the reveal.
    if(target&&!visible(target))return;
    pending.current=null;
    if(target){
     const top=sectionScrollTop(window.scrollY,target.getBoundingClientRect().top,line);
     window.scrollTo({top,behavior:"auto"});
     document.getElementById(requested+"-heading")?.focus({preventScroll:true});
    }
   }
   const sections=SECTION_IDS.map(id=>{
    const el=document.getElementById(id);
    const shown=visible(el),r=shown?el.getBoundingClientRect():null;
    return {id,visible:shown,top:r?.top??NaN,bottom:r?.bottom??NaN};
   });
   const height=document.documentElement.scrollHeight,atBottom=height>window.innerHeight+3&&window.scrollY+window.innerHeight>=height-3;
   const next=chooseActiveSection(sections,line,atBottom);
   if(!next)return;
   setActive(prev=>prev===next?prev:next);
   // Passive scrolling updates only a known, generic section fragment;
   // it never adds a history entry or overwrites a non-navigation anchor
   // such as the skip link.
   if((!location.hash||sectionFromHash(location.hash))&&location.hash!=="#"+next){
    history.replaceState(history.state,"","#"+next);
   }
  });
 },[enabled]);
 const navigate=useCallback((value:string,mode:HistoryMode="push")=>{
  if(!enabled||!isSectionID(value))return;
  pending.current=value;
  if(PANELS.some(p=>p===value))setLayout(l=>l.hidden.some(p=>p===value)?{...l,hidden:l.hidden.filter(p=>p!==value)}:l);
  if(mode==="push"&&location.hash!=="#"+value)history.pushState(history.state,"","#"+value);
  sync();
 },[enabled,setLayout,sync]);
 useLayoutEffect(()=>{sync()},[layout.hidden,layout.dense,sync]);
 // Capture the initial fragment before the first animation frame can replace
 // it with viewport state, including when the target panel starts hidden.
 useLayoutEffect(()=>{
  if(!enabled){pending.current=null;setActive("overview");return}
  const hashChanged=()=>{const section=sectionFromHash(location.hash);if(section)navigate(section,"none");else sync()};
  const initial=sectionFromHash(location.hash);
  if(initial)navigate(initial,"none");else sync();
  window.addEventListener("scroll",sync,{passive:true});window.addEventListener("resize",sync);
  window.addEventListener("hashchange",hashChanged);window.addEventListener("popstate",hashChanged);
  const observer=typeof ResizeObserver!=="undefined"?new ResizeObserver(sync):undefined;
  const main=document.getElementById("preview-main"),header=document.querySelector("header.relay-header");
  if(main)observer?.observe(main);if(header)observer?.observe(header);
  // Observe each bounded section too: two panels can resize in opposite
  // directions without changing the total main height.
  for(const id of SECTION_IDS){const element=document.getElementById(id);if(element)observer?.observe(element)}
  return()=>{
   observer?.disconnect();window.removeEventListener("scroll",sync);window.removeEventListener("resize",sync);
   window.removeEventListener("hashchange",hashChanged);window.removeEventListener("popstate",hashChanged);
   if(frame.current!==null)window.cancelAnimationFrame(frame.current);frame.current=null;pending.current=null;
  };
 },[enabled,navigate,sync]);
 useEffect(()=>{
  const nav=navRef.current,link=nav?.querySelector<HTMLElement>('[aria-current="location"]');
  if(!nav||!link)return;
  const outer=nav.getBoundingClientRect(),inner=link.getBoundingClientRect();
  // Keep the active link visible within the rail/phone strip, but never
  // scroll the surrounding page just to reveal navigation.
  nav.scrollLeft+=railAdjustment(inner.left,inner.right,outer.left,outer.right);
  nav.scrollTop+=railAdjustment(inner.top,inner.bottom,outer.top,outer.bottom);
 },[active,enabled]);
 return {active,navigate,navRef};
}
