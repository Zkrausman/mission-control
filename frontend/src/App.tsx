import {useEffect,useMemo,useRef,useState,type Dispatch,type SetStateAction} from "react";
import {
 Alert, Box, Button, Chip, CircularProgress, Container, CssBaseline, Link,
 Paper, Stack, Table, TableBody, TableCell, TableContainer, TableHead, TableRow,
 TextField, Typography
} from "@mui/material";
import {ThemeProvider} from "@mui/material/styles";
import {animate} from "animejs";
import {missionTheme,type Mode} from "./theme.ts";
import {usePrivateView} from "./usePrivateView.ts";
import {STATUS,EMPTY_FILTERS,counts,filterEvidence,freshness,observationFreshness,sourceLink,type Evidence,type Filters,type Status,type View} from "./model.ts";
import {Operations,Knowledge} from "./Operations.tsx";
import {AttentionPanel,ProjectDetail,MissionMap,Analytics,FleetTimeline,OwnerDecisions,RecentChanges,FleetRecords} from "./Portfolio.tsx";
import {PreviewInstall} from "./PreviewInstall.tsx";
import {LAYOUT_KEY,PANELS,normalizeLayout,readPreference,writeLayout,reconcileFilters,reconcileAttention,EMPTY_ATTENTION,saveView,type Layout,type AttentionFilters,type SessionView} from "./preferences.ts";
import "./preview.css";

const title=(value:string)=>value.replaceAll("_"," ").replace(/^./,c=>c.toUpperCase());
const number=(value:number)=>value.toLocaleString();
const formatDate=(value:string|undefined)=>value?new Date(value).toLocaleString():"Unknown";
const dateCaption=(value:string|undefined,now:number)=>title(observationFreshness(value,now))+" · "+formatDate(value);
const statusColor=(value:Status):"success"|"error"|"warning"|"info"|"default"=>
 value==="passed"?"success":value==="failed"?"error":value==="pending"?"warning":value==="running"?"info":"default";
const refreshLabel={ready:"Last successful load",refreshing:"Refresh in progress · last-good input",failed:"Refresh failed · last-good input",unknown:"Refresh state unknown"};

function StatusChip({status}:{status:Status}){
 return <Chip size="small" variant={status==="unknown"?"outlined":"filled"} color={statusColor(status)} label={title(status)}/>;
}
function useReducedMotion(){
 const [reduced,setReduced]=useState(()=>window.matchMedia("(prefers-reduced-motion: reduce)").matches);
 useEffect(()=>{
  const media=window.matchMedia("(prefers-reduced-motion: reduce)");
  const changed=(event:MediaQueryListEvent)=>setReduced(event.matches);
  media.addEventListener("change",changed);return()=>media.removeEventListener("change",changed);
 },[]);
 return reduced;
}
function SummaryCard({label,value,note,tone="primary"}:{label:string;value:number;note:string;tone?:"primary"|"error"|"warning"|"success"}){
 return <Paper className="preview-stat" variant="outlined" sx={{p:2.25,borderTop:3,borderTopColor:tone+".main",minWidth:0}}>
  <Typography variant="overline" color="text.secondary" sx={{fontSize:".7rem",letterSpacing:".1em",lineHeight:1.2}}>{label}</Typography>
  <Typography component="p" sx={{fontSize:{xs:"1.8rem",sm:"2.4rem"},fontWeight:760,letterSpacing:"-.045em",my:.5}}>{number(value)}</Typography>
  <Typography variant="body2" color="text.secondary">{note}</Typography>
 </Paper>;
}
function Source({e}:{e:Evidence}){
 const href=sourceLink(e.provenance.reference);
 return <Box sx={{minWidth:0}}>
  <Typography variant="body2">{e.provenance.source}</Typography>
  {href?<Link href={href} target="_blank" rel="noopener noreferrer" variant="caption" sx={{overflowWrap:"anywhere"}}>{e.provenance.reference}</Link>:
   <Typography variant="caption" color="text.secondary" sx={{overflowWrap:"anywhere"}}>{e.provenance.reference||"No reference supplied"}</Typography>}
 </Box>;
}
function HealthMatrix({view,age,select}:{view:View;age:"fresh"|"stale"|"unknown";select:(id:string)=>void}){
 return <Paper component="section" variant="outlined" aria-labelledby="matrix-heading" sx={{p:{xs:2,sm:3},minWidth:0}}>
  <Typography id="matrix-heading" component="h2" variant="h2">Project health matrix</Typography>
  <Typography color="text.secondary" variant="body2" sx={{mt:.5,mb:2}}>Counts describe supplied observations for the exact head. No evidence means unknown readiness, not a passing project.</Typography>
  {view.projects.length===0?<Alert severity="info">No projects supplied.</Alert>:
   <TableContainer role="region" aria-label="Scrollable project health matrix" tabIndex={0}>
    <Table size="small" sx={{minWidth:880}} aria-label="Project health matrix">
     <TableHead><TableRow>
      <TableCell>Project / head</TableCell>
      {STATUS.map(s=><TableCell key={s} align="right">{title(s)}</TableCell>)}
     </TableRow></TableHead>
     <TableBody>{view.projects.map(p=>{
      const items=view.evidence.filter(e=>e.projectID===p.id),c=counts(items);
      return <TableRow key={p.id}>
       <TableCell component="th" scope="row"><Button size="small" sx={{textAlign:"left",p:0}} onClick={()=>select(p.id)}>{p.name}</Button><Typography component="div" variant="caption" color="text.secondary">{p.headSHA?.slice(0,12)||"Head unknown"}{items.length===0?" · no evidence supplied":""}</Typography></TableCell>
       {STATUS.map(s=><TableCell key={s} align="right" sx={{color:age==="fresh"&&items.length&&c[s]>0&&["passed","failed","pending"].includes(s)?statusColor(s)+".main":"text.secondary",fontWeight:items.length&&c[s]>0?700:400}}>{items.length?number(c[s]):"—"}</TableCell>)}
      </TableRow>
     })}</TableBody>
    </Table>
   </TableContainer>}
 </Paper>;
}
function EvidenceTable({view,now,filters,setFilters}:{view:View;now:number;filters:Filters;setFilters:Dispatch<SetStateAction<Filters>>}){
 const items=useMemo(()=>filterEvidence(view,filters),[view,filters]),[page,setPage]=useState(0),pages=Math.max(1,Math.ceil(items.length/25)),p=Math.min(page,pages-1);
 useEffect(()=>setPage(0),[filters.project,filters.status,filters.query]);
 const projectNames=useMemo(()=>new Map(view.projects.map(p=>[p.id,p.name])),[view.projects]);
 return <Paper component="section" id="evidence" aria-labelledby="evidence-heading" variant="outlined" sx={{p:{xs:2,sm:3},minWidth:0,scrollMarginTop:"120px"}}>
  <Stack direction={{xs:"column",sm:"row"}} sx={{justifyContent:"space-between",alignItems:{xs:"flex-start",sm:"center"},gap:1}}>
   <Box><Typography id="evidence-heading" component="h2" tabIndex={-1} variant="h2">CI &amp; test evidence</Typography><Typography color="text.secondary" variant="body2">Reported results and supplied exact-head interpretation remain separate.</Typography></Box>
   <Chip label={items.length+" / "+view.evidence.length+" supplied records"} variant="outlined" />
  </Stack>
  <Box className="preview-filter-grid" sx={{my:2}}>
   <TextField id="preview-search" size="small" type="search" label="Search evidence" value={filters.query} onChange={e=>setFilters(f=>({...f,query:e.target.value.slice(0,120)}))} slotProps={{htmlInput:{maxLength:120}}}/>
   <label className="preview-select-label">Project<select aria-label="Filter by project" className="preview-select" value={filters.project} onChange={e=>setFilters(f=>({...f,project:e.target.value}))}>
    <option value="">All projects</option>{view.projects.map(p=><option value={p.id} key={p.id}>{p.name}</option>)}</select></label>
   <label className="preview-select-label">Exact-head status<select aria-label="Filter by exact-head status" className="preview-select" value={filters.status} onChange={e=>setFilters(f=>({...f,status:e.target.value as Filters["status"]}))}>
    <option value="">All statuses</option>{STATUS.map(s=><option key={s} value={s}>{title(s)}</option>)}</select></label>
   <Button variant="outlined" onClick={()=>setFilters(EMPTY_FILTERS)}>Clear filters</Button>
  </Box>
  {items.length===0?<Alert severity="info">No matching supplied observations.</Alert>:
   <TableContainer role="region" aria-label="Scrollable CI and test evidence" tabIndex={0}>
    <Table size="small" sx={{minWidth:980}} aria-label="CI and test evidence"><TableHead><TableRow>
     {["Project / check","Kind","Reported","Exact-head status","Revision","Observed","Source"].map(label=><TableCell key={label}>{label}</TableCell>)}
    </TableRow></TableHead><TableBody>{items.slice(p*25,(p+1)*25).map(e=><TableRow key={e.id}>
     <TableCell component="th" scope="row"><Typography variant="caption" color="text.secondary">{projectNames.get(e.projectID)||"Unknown project"}</Typography><Typography variant="body2" sx={{fontWeight:650}}>{e.name}</Typography></TableCell>
     <TableCell>{title(e.kind)}</TableCell><TableCell><StatusChip status={e.reported}/></TableCell><TableCell><StatusChip status={e.current}/></TableCell>
     <TableCell><Typography variant="body2">{e.relation==="current"?"Exact head":e.relation==="historical"?"Historical":"Unverified"}</Typography><Typography variant="caption" color="text.secondary">{e.headSHA?.slice(0,12)||"Unknown"}</Typography></TableCell>
     <TableCell><Typography variant="caption" color="text.secondary">{dateCaption(e.observedAt,now)}</Typography></TableCell>
     <TableCell><Source e={e}/></TableCell>
    </TableRow>)}</TableBody></Table>
   </TableContainer>}
  {items.length>0&&<div className="ops-heading"><Button size="small" disabled={p===0} onClick={()=>setPage(p-1)}>Previous evidence</Button><Typography variant="caption">Page {p+1}/{pages}</Typography><Button size="small" disabled={p===pages-1} onClick={()=>setPage(p+1)}>Next evidence</Button></div>}
 </Paper>;
}
function ReadyDashboard({view,refresh}:{view:View;refresh:()=>void}){
 const [now,setNow]=useState(Date.now()),reduced=useReducedMotion(),statsRoot=useRef<HTMLDivElement>(null);
 const [filters,setFilters]=useState<Filters>(EMPTY_FILTERS),[project,setProject]=useState(""),[layout,setLayout]=useState<Layout>(()=>readPreference(LAYOUT_KEY,normalizeLayout)),[saved,setSaved]=useState<SessionView[]>([]),[name,setName]=useState(""),[attentionFilters,setAttentionFilters]=useState<AttentionFilters>(EMPTY_ATTENTION);
 useEffect(()=>{setFilters(f=>reconcileFilters(f,view));setAttentionFilters(f=>reconcileAttention(f,view))},[view]);
 useEffect(()=>{writeLayout(layout)},[layout]);
 useEffect(()=>{
  const reveal=()=>{const id=location.hash.slice(1);if(!PANELS.some(p=>p===id))return;setLayout(l=>l.hidden.includes(id as Layout["hidden"][number])?{...l,hidden:l.hidden.filter(p=>p!==id)}:l);requestAnimationFrame(()=>document.getElementById(id)?.scrollIntoView({block:"start"}))};
  window.addEventListener("hashchange",reveal);return()=>window.removeEventListener("hashchange",reveal);
 },[]);
 const navigate=(id:string)=>{
  if(PANELS.some(p=>p===id))setLayout(l=>l.hidden.some(p=>p===id)?{...l,hidden:l.hidden.filter(p=>p!==id)}:l);
  requestAnimationFrame(()=>{document.getElementById(id)?.scrollIntoView({block:"start"});document.getElementById(id+"-heading")?.focus({preventScroll:true})});
 };
 const select=(id:string)=>{setProject(id);navigate("projects")},showEvidence=(id:string)=>{setFilters({...EMPTY_FILTERS,project:id});navigate("evidence")};
 const c=useMemo(()=>counts(view.evidence),[view.evidence]);
 const age=freshness(view,now);
 useEffect(()=>{const timer=window.setInterval(()=>setNow(Date.now()),5000);return()=>window.clearInterval(timer)},[]);
 useEffect(()=>{
  if(reduced||!statsRoot.current)return;
  const cards=Array.from(statsRoot.current.querySelectorAll<HTMLElement>(".preview-stat"));
  if(!cards.length)return;
  const animation=animate(cards,{opacity:[.72,1],translateY:[4,0],duration:220,ease:"outQuad"});
  return()=>{animation.cancel();for(const card of cards){card.style.removeProperty("opacity");card.style.removeProperty("transform")}};
 },[view,reduced]);
 useEffect(()=>{
  const onKey=(event:KeyboardEvent)=>{
   if(event.defaultPrevented||event.repeat||event.ctrlKey||event.metaKey||event.target instanceof Element&&event.target.matches("input,textarea,select,button,[contenteditable]"))return;
   if(event.key==="/"&&!event.altKey){event.preventDefault();document.getElementById("preview-search")?.focus()}
   if(event.altKey&&event.shiftKey){
    const target=({Digit1:"overview",Digit2:"attention",Digit3:"evidence",Digit4:"reviews",Digit5:"tasks",Digit6:"milestones",Digit7:"operations",Digit8:"workspace",Digit9:"decisions"} as Record<string,string>)[event.code];
    if(target){event.preventDefault();if(location.hash==="#"+target)window.dispatchEvent(new HashChangeEvent("hashchange"));else location.hash=target;requestAnimationFrame(()=>document.getElementById(target+"-heading")?.focus())}
   }
  };
  document.addEventListener("keydown",onKey);return()=>document.removeEventListener("keydown",onKey);
 },[]);
 return <Stack spacing={layout.dense?1:2.5} className={layout.dense?"compact-preview":""}>
  <Box id="overview" component="section" aria-labelledby="overview-heading" sx={{scrollMarginTop:"120px"}}>
   <Stack direction={{xs:"column",sm:"row"}} sx={{justifyContent:"space-between",gap:2,alignItems:{xs:"flex-start",sm:"center"}}}>
    <Box>
     <Typography variant="overline" color="primary.main" sx={{letterSpacing:".15em",fontWeight:800}}>OPERATIONS / DELIVERY INTELLIGENCE</Typography>
     <Typography id="overview-heading" tabIndex={-1} component="h1" variant="h1">Mission Control<Box component="span" color="primary.main">.</Box></Typography>
     <Typography color="text.secondary" sx={{mt:1}}>A private, read-only overview of explicitly supplied engineering observations.</Typography>
    </Box>
    <Stack sx={{gap:1,alignItems:{xs:"flex-start",sm:"flex-end"}}}>
     <Stack direction="row" sx={{gap:1,flexWrap:"wrap"}}>
      <Chip label={view.synthetic?"SYNTHETIC DEMO":"SUPPLIED SNAPSHOT"} color={view.synthetic?"warning":"default"} variant="outlined"/>
      <Chip label={age==="unknown"?"Age unknown":title(age)+" snapshot"} color={age==="stale"?"warning":age==="fresh"?"success":"default"} variant="outlined"/>
     </Stack>
     <Typography variant="caption" color="text.secondary">Generated · {formatDate(view.generatedAt)}</Typography>
     <Button variant="contained" onClick={refresh}>Refresh snapshot</Button>
    </Stack>
   </Stack>
   <Paper variant="outlined" sx={{p:1.5,mt:2}}>
    <Typography variant="body2" color="text.secondary">{refreshLabel[view.refreshState]} · {formatDate(view.lastGoodAt)}</Typography>
   </Paper>
  </Box>
  <Box className="preview-stats" ref={statsRoot}>
   <SummaryCard label="Supplied projects" value={view.projects.length} note="Explicit project records"/>
   <SummaryCard label="Evidence records" value={view.evidence.length} note="Current and historical observations"/>
   <SummaryCard label="Exact-head passes" value={c.passed} note="Current evidence only; not readiness" tone={age==="fresh"&&c.passed>0?"success":"primary"}/>
   <SummaryCard label="Exact-head failures" value={c.failed} note="Current reported failures" tone={age==="fresh"&&c.failed>0?"error":"primary"}/>
  </Box>
  {age!=="fresh"&&<Alert severity="warning" variant="outlined">Last supplied observations only. Snapshot age or refresh state does not establish current readiness.</Alert>}
  <HealthMatrix view={view} age={age} select={select}/>
  <AttentionPanel view={view} now={now} select={select} filters={attentionFilters} setFilters={setAttentionFilters}/>
  <OwnerDecisions view={view} now={now} select={select}/>
  <div id="panel-recent" hidden={layout.hidden.includes("recent")}><RecentChanges view={view} now={now} select={select}/></div>
  <div id="panel-operations" hidden={layout.hidden.includes("operations")}>{<Operations now={now}/>}</div>
  <div id="panel-knowledge" hidden={layout.hidden.includes("knowledge")}>{<Knowledge/>}</div>
  <div id="panel-map" hidden={layout.hidden.includes("map")}>{<MissionMap view={view} now={now} select={select}/>}</div>
  <FleetRecords view={view} now={now} select={select} filters={filters} kind="reviews"/>
  <FleetRecords view={view} now={now} select={select} filters={filters} kind="tasks"/>
  <div id="panel-milestones" hidden={layout.hidden.includes("milestones")}><FleetRecords view={view} now={now} select={select} filters={filters} kind="milestones"/></div>
  <div id="panel-projects" hidden={layout.hidden.includes("projects")}><ProjectDetail view={view} now={now} id={project} select={select} showEvidence={showEvidence}/></div>
  <div id="panel-analytics" hidden={layout.hidden.includes("analytics")}>{<Analytics view={view} now={now} select={select}/>}</div>
  <div id="panel-timeline" hidden={layout.hidden.includes("timeline")}>{<FleetTimeline view={view} now={now} select={select}/>}</div>
  <Paper id="workspace" className="ops-section" variant="outlined" sx={{p:2}}><Typography id="workspace-heading" tabIndex={-1} component="h2" variant="h3">Workspace views</Typography><Typography color="text.secondary" variant="caption">Only layout settings persist. Named filter views are session-only; hiding or disconnecting discards them.</Typography><div className="ops-filter"><label><input type="checkbox" checked={layout.dense} onChange={e=>setLayout(l=>({...l,dense:e.target.checked}))}/> Compact layout</label><TextField size="small" label="Session view name" value={name} onChange={e=>setName(e.target.value.slice(0,40))}/><Button disabled={!name.trim()||saved.length>=10&&!saved.some(s=>s.name===name.trim())} onClick={()=>{setSaved(old=>saveView(old,{name,filters,attention:attentionFilters,layout}));setName("")}}>Save current filters</Button><Button onClick={()=>{setSaved([]);setName("")}}>Clear saved views</Button><Button onClick={()=>setLayout(normalizeLayout(null))}>Reset layout</Button></div><div className="ops-filter">{PANELS.map(panel=><label key={panel}><input type="checkbox" checked={!layout.hidden.includes(panel)} onChange={e=>setLayout(l=>({...l,hidden:e.target.checked?l.hidden.filter(p=>p!==panel):[...l.hidden,panel]}))}/> Show {panel}</label>)}</div>{saved.map((s,i)=><Button key={i} onClick={()=>{setFilters(reconcileFilters(s.filters,view));setAttentionFilters(reconcileAttention(s.attention,view));setLayout(s.layout);navigate("evidence")}}>{s.name}</Button>)}</Paper>
  <EvidenceTable view={view} now={now} filters={filters} setFilters={setFilters}/>
  <Typography variant="caption" color="text.secondary">Only supplied observations · Alt+Shift+1–9 navigate · / search</Typography>
 </Stack>;
}

function PreviewContent({mode,toggle}:{mode:Mode;toggle:()=>void}){
 const {state,refresh}=usePrivateView();
 return <>
  <a className="preview-skip" href="#preview-main">Skip to dashboard</a>
  <Paper component="header" square elevation={0} sx={{position:"sticky",top:0,zIndex:5,borderBottom:1,borderColor:"divider"}}>
   <Container maxWidth="xl"><Box className="preview-toolbar">
    <Stack direction="row" sx={{gap:1.25,alignItems:"center"}}><Box className="preview-mark" aria-hidden="true"><i/><i/><i/><i/></Box><Box><Typography sx={{fontWeight:750}}>mission control</Typography><Typography variant="caption" color="text.secondary">REACT MIGRATION PREVIEW</Typography></Box></Stack>
    {state.kind==="ready"&&<Box component="nav" aria-label="Preview navigation" className="preview-nav">{[["overview","Overview"],["attention","Attention"],["decisions","Decisions"],["operations","Resources"],["knowledge","Knowledge"],["map","Map"],["projects","Projects"],["reviews","Reviews"],["tasks","Tasks"],["milestones","Milestones"],["analytics","Analytics"],["timeline","Timeline"],["recent","Recent"],["evidence","Evidence"]].map(([id,label])=><Button key={id} href={"#"+id} onClick={()=>{if(location.hash==="#"+id)window.dispatchEvent(new HashChangeEvent("hashchange"))}} size="small">{label}</Button>)}</Box>}
    <Button variant="outlined" onClick={toggle} aria-label={mode==="dark"?"Switch to light theme":"Switch to dark theme"}>{mode==="dark"?"Light theme":"Dark theme"}</Button>
   </Box></Container>
  </Paper>
  <Container id="preview-main" component="main" tabIndex={-1} maxWidth="xl" sx={{py:{xs:2,sm:4},color:"text.primary"}}>
   <PreviewInstall/>
   <Alert severity="info" variant="outlined" sx={{mb:2.5}}>Migration preview · supplied-data portfolio and operations panels. The installed dashboard and root PWA remain unchanged; cutover requires parity and acceptance.</Alert>
   {state.kind==="ready"?<ReadyDashboard view={state.view} refresh={()=>{void refresh(true)}}/>:
    <Paper variant="outlined" sx={{mx:"auto",my:6,p:3,maxWidth:510}} role="status">
     <Typography component="h1" variant="h2">{state.kind==="connecting"?"Connecting to private dashboard":"Dashboard unavailable"}</Typography>
     <Typography color="text.secondary" sx={{my:2}}>No private observations are stored for offline use. A live same-origin server is required for the supplied-data preview.</Typography>
     {state.kind==="connecting"?<CircularProgress size={26} aria-label="Connecting"/>:<Button variant="contained" onClick={()=>{void refresh()}}>Try again</Button>}
    </Paper>}
  </Container>
 </>;
}
export default function App(){
 const [mode,setMode]=useState<Mode>("dark");
 const theme=useMemo(()=>missionTheme(mode),[mode]);
 return <ThemeProvider theme={theme}><CssBaseline enableColorScheme/><PreviewContent mode={mode} toggle={()=>setMode(m=>m==="dark"?"light":"dark")}/></ThemeProvider>;
}
