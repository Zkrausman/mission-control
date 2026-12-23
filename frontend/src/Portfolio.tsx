import {useEffect,useMemo,useState,type ReactNode, type Dispatch, type SetStateAction} from "react";
import {Alert,Box,Button,Chip,Link,Paper,TextField,Typography} from "@mui/material";
import {useAcknowledgements} from "./useAcknowledgements.ts";
import {attention,analytics,missionMap,timeline,groupTimeline,type AttentionReason} from "./domain.ts";
import {sourceLink,observationFreshness,type View,type Provenance,type Observation,type Work,type Decision,type PullRequest,type HistoryEvent,type Filters} from "./model.ts";

import {reconcileProjectFilter,type AttentionFilters} from "./preferences.ts";
const title=(v:string)=>v.replaceAll("_"," ").replace(/^./,c=>c.toUpperCase());
const time=(v?:string)=>v?new Date(v).toLocaleString():"Unknown time";
const reasons:AttentionReason[]=["failed","owner","blocked","review","stale"];
const reasonLabels:Record<AttentionReason,string>={failed:"Exact-head failure",owner:"Owner attention",blocked:"Stalled work",review:"Review changes",stale:"Stale observation"};
type Props={view:View;now:number;select:(id:string)=>void};
function Section({id,eyebrow,heading,children}:{id:string;eyebrow:string;heading:string;children:ReactNode}){
 return <Paper component="section" id={id} aria-labelledby={id+"-heading"} className="ops-section" variant="outlined" sx={{p:{xs:2,sm:3},minWidth:0}}><Typography variant="overline" color="primary.main" sx={{fontWeight:750,letterSpacing:".1em"}}>{eyebrow}</Typography><Typography id={id+"-heading"} component="h2" tabIndex={-1} variant="h2" sx={{mb:1}}>{heading}</Typography>{children}</Paper>
}
function ProjectSelect({view,value,change}:{view:View;value:string;change:(v:string)=>void}){
 return <label className="preview-select-label">Project<select className="preview-select" value={value} onChange={e=>change(e.target.value)}><option value="">All projects</option>{view.projects.map(p=><option key={p.id} value={p.id}>{p.name}</option>)}</select></label>;
}
// A refreshed snapshot can remove a selected project. Derive the valid
// scope before rendering both the selector and its rows, then clear the
// obsolete session choice (and old page) so it cannot silently reappear.
function useProjectFilter(view:View,setPage:Dispatch<SetStateAction<number>>){
 const [choice,setChoice]=useState(""),project=reconcileProjectFilter(choice,view);
 useEffect(()=>{if(choice!==project){setChoice(project);setPage(0)}},[choice,project,setPage]);
 const change=(v:string)=>{setChoice(reconcileProjectFilter(v,view));setPage(0)};
 return [project,change] as const;
}
function Page({page,pages,set}:{page:number;pages:number;set:(n:number)=>void}){
 return <div className="ops-heading"><Button size="small" disabled={page===0} onClick={()=>set(page-1)}>Previous</Button><Typography variant="caption">Page {page+1} / {pages}</Typography><Button size="small" disabled={page>=pages-1} onClick={()=>set(page+1)}>Next</Button></div>
}
function Source({p}:{p:Provenance}){
 const url=sourceLink(p.reference);return <Typography variant="caption" color="text.secondary" sx={{overflowWrap:"anywhere"}}>{p.source}{p.reference?" · ":""}{url?<Link href={url} target="_blank" rel="noopener noreferrer">{p.reference}</Link>:p.reference}</Typography>
}
function ProjectLink({view,id,select}:{view:View;id:string;select:(id:string)=>void}){
 return <Button size="small" onClick={()=>select(id)} sx={{textAlign:"left",justifyContent:"flex-start",overflowWrap:"anywhere",p:.5}}>{view.projects.find(p=>p.id===id)?.name||"Unknown project"}</Button>
}
export function AttentionPanel({view,now,select,filters,setFilters}:{view:View;now:number;select:(id:string)=>void;filters:AttentionFilters;setFilters:Dispatch<SetStateAction<AttentionFilters>>}){
 const rows=useMemo(()=>attention(view,now),[view,now]),{reason,project,include}=filters,[page,setPage]=useState(0);
 useEffect(()=>setPage(0),[reason,project,include]);
 const ack=useAcknowledgements(rows.map(r=>r.key),view.refreshState==="ready");
 const filtered=rows.filter(r=>(!reason||r.reason===reason)&&(!project||r.projectID===project)&&(include||!ack.isAcknowledged(r.key))),pages=Math.max(1,Math.ceil(filtered.length/15)),p=Math.min(page,pages-1);
 return <Section id="attention" eyebrow="EXCEPTIONS / OWNER ATTENTION" heading="Attention inbox">
  <Typography color="text.secondary" variant="body2">Read-only observations, not live alerts or approval actions. Acknowledgements {ack.persistent?"persist only as bounded opaque fingerprints in this browser":"are session-only"} and do not change supplied records.</Typography>
  <div className="ops-filter"><ProjectSelect view={view} value={project} change={v=>setFilters(f=>({...f,project:v}))}/><label className="preview-select-label">Reason<select className="preview-select" value={reason} onChange={e=>setFilters(f=>({...f,reason:e.target.value as AttentionFilters["reason"]}))}><option value="">All reasons</option>{reasons.map(r=><option key={r} value={r}>{reasonLabels[r]}</option>)}</select></label><label><input type="checkbox" checked={include} onChange={e=>setFilters(f=>({...f,include:e.target.checked}))}/> Include acknowledged</label><Button onClick={ack.clear} disabled={!ack.count}>Clear acknowledgements</Button></div>
  <Typography variant="caption" color="text.secondary">{filtered.length} shown by filters · {rows.length} supplied attention items</Typography>
  {filtered.length?<><ul className="ops-jobs">{filtered.slice(p*15,(p+1)*15).map(r=><li key={r.key} className="ops-job"><div className="ops-heading"><Chip size="small" color={r.reason==="failed"?"error":r.reason==="stale"?"default":"warning"} variant="outlined" label={reasonLabels[r.reason]}/><ProjectLink view={view} id={r.projectID} select={select}/></div><Typography sx={{fontWeight:700,overflowWrap:"anywhere"}}>{r.title}</Typography><Typography variant="caption" color="text.secondary">{title(r.status)} · {time(r.at)}</Typography><div><Source p={r.provenance}/></div><Button size="small" disabled={!ack.ready} onClick={()=>ack.toggle(r.key)}>{ack.isAcknowledged(r.key)?"Undo local acknowledgement":"Acknowledge locally"}</Button></li>)}</ul><Page page={p} pages={pages} set={setPage}/></>:<Alert severity="info" sx={{mt:1}}>No matching supplied attention observations. This does not establish readiness.</Alert>}
 </Section>
}
function WorkHistory({history}:{history:HistoryEvent[]}){
 const [open,setOpen]=useState(false);
 return <details className="ops-details" onToggle={e=>setOpen(e.currentTarget.open)}><summary>{history.length} history observations</summary>{open&&<ol>{history.map((h,i)=><li key={i}><b>{title(h.status)}</b> · {time(h.at)} {h.note&&<p>{h.note}</p>}<div><Source p={h.provenance}/></div></li>)}</ol>}</details>
}
function RecordRows({items,view,now,select}:{items:Observation[];view:View;now:number;select?:(id:string)=>void}){
 const [page,setPage]=useState(0),pages=Math.max(1,Math.ceil(items.length/8)),p=Math.min(page,pages-1);
 return !items.length?<Typography variant="body2" color="text.secondary">No matching observations supplied.</Typography>:<><ul className="ops-jobs">{items.slice(p*8,(p+1)*8).map(r=>{
  const work=r as Partial<Work>,decision=r as Partial<Decision>,pr=r as Partial<PullRequest>;
  return <li className="ops-job" key={r.id}><div className="ops-heading"><Typography sx={{fontWeight:700,overflowWrap:"anywhere"}}>{r.title}</Typography><Chip size="small" variant="outlined" label={title(r.status)}/></div>{select&&<ProjectLink view={view} id={r.projectID} select={select}/>}<Typography variant="caption" color="text.secondary">{title(observationFreshness(r.observedAt,now))} · {time(r.observedAt)}</Typography><div><Source p={r.provenance}/></div>
  {work.stalledSince&&<Typography variant="body2">Stalled since {time(work.stalledSince)}</Typography>}{work.dueAt&&<Typography variant="body2">Supplied due date {time(work.dueAt)}</Typography>}
  {!!work.dependsOn?.length&&<Typography variant="body2">Declared prerequisites: {work.dependsOn.map(id=>view.milestones.find(m=>m.id===id)?.title||"Unknown milestone").join(", ")}</Typography>}
  {!!work.history?.length&&<WorkHistory history={work.history}/>}
  {decision.rationale&&<Typography variant="body2">Rationale: {decision.rationale}</Typography>}{decision.scope&&<Typography variant="body2">Scope: {decision.scope}</Typography>}{decision.approvalURL&&<Link href={decision.approvalURL} target="_blank" rel="noopener noreferrer">Open supplied official page (read-only link)</Link>}
  {(pr.openedAt||pr.mergedAt||pr.reviewRequestedAt||pr.reviewedAt)&&<Typography variant="caption" component="p">Opened {time(pr.openedAt)} · merged {time(pr.mergedAt)} · review requested {time(pr.reviewRequestedAt)} · reviewed {time(pr.reviewedAt)}</Typography>}
  </li>
 })}</ul><Page page={p} pages={pages} set={setPage}/></>
}
function RecordList({label,items,view,now}:{label:string;items:Observation[];view:View;now:number}){
 const [open,setOpen]=useState(false);
 return <details className="ops-details" onToggle={e=>setOpen(e.currentTarget.open)}><summary>{label} · {items.length} supplied</summary>{open&&<RecordRows items={items} view={view} now={now}/>}</details>
}
export function FleetRecords({view,now,select,filters,kind}:Props&{filters:Filters;kind:"reviews"|"tasks"|"milestones"}){
 const [state,setState]=useState(""),items=view[kind],q=filters.query.trim().toLowerCase(),names=new Map(view.projects.map(p=>[p.id,p.name])),states=kind==="reviews"?["approved","changes_requested","pending","unknown"]:["open","in_progress","stalled","awaiting_owner","done","unknown"];
 const rows=items.filter(r=>(!filters.project||r.projectID===filters.project)&&(!state||r.status===state)&&(!q||[r.title,names.get(r.projectID),r.provenance.source,r.provenance.reference].some(v=>v?.toLowerCase().includes(q))));
 if(kind==="milestones"){const due=(r:Observation)=>{const t=Date.parse((r as Work).dueAt||"");return Number.isFinite(t)?t:Infinity};rows.sort((a,b)=>due(a)-due(b)||a.title.localeCompare(b.title))}
 return <Section id={kind} eyebrow="FLEET / SUPPLIED RECORDS" heading={title(kind)}>
  <Typography variant="body2" color="text.secondary">{rows.length} matching of {items.length} supplied · uses workspace project and text filters. State is observation-specific, not exact-head CI status.</Typography>
  <div className="ops-filter"><label className="preview-select-label">Observed state<select className="preview-select" value={state} onChange={e=>setState(e.target.value)}><option value="">All states</option>{states.map(s=><option key={s} value={s}>{title(s)}</option>)}</select></label><Button href="#evidence">Edit workspace filters</Button></div>
  <RecordRows key={JSON.stringify([filters.project,filters.query,state])} items={rows} view={view} now={now} select={select}/>
 </Section>
}
export function ProjectDetail({view,now,id,evidenceID,select,choose,showEvidence}:Props&{id:string;evidenceID:string;choose:(id:string)=>void;showEvidence:(id:string)=>void}){
 const project=view.projects.find(p=>p.id===id)||view.projects[0],selected=view.evidence.find(e=>e.id===evidenceID&&e.projectID===project?.id);
 return <Section id="projects" eyebrow="NIGHT RELAY / SOURCE EVIDENCE" heading="Project workspace">{!project?<Alert severity="info">No projects supplied.</Alert>:<>
  <div className="relay-split"><div className="relay-project-list" aria-label="Select a supplied project">{view.projects.map(p=><button key={p.id} type="button" aria-pressed={p.id===project.id} onClick={()=>choose(p.id)}><span>{p.name}</span><small>{p.headSHA?.slice(0,12)||"Head unknown"}</small></button>)}</div>
   <div className="relay-inspector" aria-label="Selected project and evidence">
    <Typography variant="h3" component="h3">{project.name}</Typography><Typography color="text.secondary" variant="body2">{project.description||"No description supplied"}</Typography><Typography className="relay-meta" variant="body2" sx={{overflowWrap:"anywhere",mt:1}}>Head · {project.headSHA||"Unknown"}</Typography><Typography variant="caption" className="relay-meta">{title(observationFreshness(project.observedAt,now))} · {time(project.observedAt)}</Typography><div><Source p={project.provenance}/></div><Button onClick={()=>showEvidence(project.id)}>Inspect {view.evidence.filter(e=>e.projectID===project.id).length} CI/test observations</Button>
    {selected&&<Box sx={{p:2,my:2,border:1,borderColor:"primary.main",borderRadius:1}}><Typography variant="overline" color="primary.main">SELECTED EVIDENCE</Typography><Typography variant="h3">{selected.name}</Typography><Typography variant="body2">{title(selected.kind)} · reported {title(selected.reported)} · exact-head {title(selected.current)}</Typography><Typography variant="caption" className="relay-meta">{title(selected.relation)} · {selected.headSHA||"Unknown revision"} · {time(selected.observedAt)}</Typography><div><Source p={selected.provenance}/></div></Box>}
    <div key={project.id}>{([["Reviews",view.reviews],["Tasks",view.tasks],["Milestones",view.milestones],["Owner decisions",view.decisions],["Pull requests",view.pullRequests]] as const).map(([label,items])=><RecordList key={label} label={label} items={items.filter(r=>r.projectID===project.id)} view={view} now={now}/>)}</div>
   </div></div>
 </>}</Section>
}
function DependencyGraph({map,select}:{map:ReturnType<typeof missionMap>;select:(id:string)=>void}){
 const [selected,setSelected]=useState(""),positions=new Map<string,{x:number;y:number}>();
 map.lanes.forEach((l,i)=>l.milestones.forEach((m,j)=>positions.set(m.id,{x:305+j*215,y:65+i*115})));
 const width=1000,height=Math.max(140,map.lanes.length*115+30);
 const selectedMilestone=map.lanes.flatMap(l=>l.milestones).find(m=>m.id===selected);
 return <><div className="mission-scroller" tabIndex={0} role="region" aria-label="Scrollable declared-dependency map">
  <svg className="mission-graph" viewBox={"0 0 "+width+" "+height} role="img" aria-label="Project membership lines and declared prerequisite arrows; equivalent detailed lists follow">
   <defs><marker id="mission-arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path d="M 0 0 L 10 5 L 0 10 z" fill="#ffdc95"/></marker></defs>
   {map.lanes.map((l,i)=><g key={l.project.id}><rect x="12" y={20+i*115} width="976" height="90" rx="8" fill="var(--accent)" opacity=".055"/><rect x="26" y={36+i*115} width="165" height="58" rx="6" fill="none" stroke="var(--accent)"/><text x="40" y={60+i*115} fill="currentColor" fontSize="13">{l.project.name.slice(0,20)}</text><text x="40" y={78+i*115} fill="currentColor" opacity=".65" fontSize="10">{l.project.headSHA?.slice(0,10)||"Unknown head"}</text>{l.milestones.map(m=>{const p=positions.get(m.id)!;return <line key={m.id} x1="191" y1={65+i*115} x2={p.x-74} y2={p.y} stroke="var(--accent)" opacity=".55" strokeDasharray="3 4"/>})}</g>)}
   {map.edges.slice(0,100).map((e,i)=>{const a=positions.get(e.from)!,b=positions.get(e.to)!,gap=Math.abs(a.y-b.y),y=a.y-42,dir=a.x<b.x?1:-1,vertical=a.y<b.y?1:-1;return <path key={i} d={gap===0?`M ${a.x+75*dir} ${a.y-10} C ${a.x+90*dir} ${y}, ${b.x-90*dir} ${y}, ${b.x-76*dir} ${b.y-10}`:`M ${a.x} ${a.y+28*vertical} C ${a.x} ${(a.y+b.y)/2}, ${b.x} ${(a.y+b.y)/2}, ${b.x} ${b.y-28*vertical}`} stroke="#ffdc95" strokeWidth="1.6" fill="none" markerEnd="url(#mission-arrow)"/>})}
   {map.lanes.flatMap(l=>l.milestones.map(m=>{const p=positions.get(m.id)!;return <g key={m.id}><rect x={p.x-75} y={p.y-28} width="150" height="56" rx="6" fill="var(--surface)" stroke={m.status==="stalled"?"#ffdc95":"var(--accent)"}/><text x={p.x-64} y={p.y-4} fill="var(--text)" fontSize="12">{m.title.slice(0,21)}</text><text x={p.x-64} y={p.y+15} fill="var(--muted)" fontSize="10">{title(m.status)}</text></g>}))}
  </svg>
 </div><Typography variant="caption" color="text.secondary">Dotted cyan: membership · amber arrows: declared prerequisite · {Math.min(100,map.edges.length)} of {map.total} declared edges drawn on this page</Typography>
 <div className="ops-filter"><label className="preview-select-label">Inspect map node<select className="preview-select" value={selectedMilestone?.id||""} onChange={e=>setSelected(e.target.value)}><option value="">Select milestone</option>{map.lanes.flatMap(l=>l.milestones.map(m=><option key={m.id} value={m.id}>{m.title}</option>))}</select></label>{selectedMilestone&&<Button onClick={()=>select(selectedMilestone.projectID)}>Open project drilldown</Button>}</div>{selectedMilestone&&<div><Typography variant="body2">{selectedMilestone.title} · {title(selectedMilestone.status)} · {time(selectedMilestone.observedAt)}</Typography><Source p={selectedMilestone.provenance}/></div>}</>;
}
export function MissionMap({view,select}:Props){
 const [page,setPage]=useState(0),map=missionMap(view,page),names=new Map(view.milestones.map(m=>[m.id,m.title]));
 return <Section id="map" eyebrow="DELIVERY / DECLARED DEPENDENCIES" heading="Mission map">
  <Typography variant="body2" color="text.secondary">Project lanes show supplied milestones and their declared prerequisites only. No inferred dependencies. {map.total} declared edges across {map.milestoneCount} milestones.</Typography>
  <DependencyGraph map={map} select={select}/>
  <div className="mission-map">{map.lanes.map(l=><div className="mission-lane" key={l.project.id}><div className="mission-project"><ProjectLink view={view} id={l.project.id} select={select}/><Typography variant="caption" color="text.secondary">{l.project.headSHA?.slice(0,12)||"Unknown head"}</Typography></div><div className="mission-nodes">{l.milestones.map(m=><div key={m.id} className="mission-node"><Typography variant="caption" color="primary.main">{title(m.status)}</Typography><Typography variant="body2" sx={{fontWeight:700}}>{m.title}</Typography>{m.dependsOn.length>0&&<Typography variant="caption" color="text.secondary">← {m.dependsOn.map(id=>names.get(id)||"Unknown prerequisite").join(", ")}</Typography>}</div>)}{!l.milestoneTotal&&<Typography color="text.secondary" variant="caption">No milestones supplied</Typography>}{l.milestoneTotal>3&&<Typography variant="caption">+{l.milestoneTotal-3} in drilldown</Typography>}</div><div className="mission-evidence"><Typography variant="caption">Most recent supplied check</Typography><Typography variant="body2">{l.evidence?.name||"Unknown"}</Typography><Typography variant="caption" color="text.secondary">{l.evidence?title(l.evidence.current)+" exact-head · "+time(l.evidence.observedAt):"No evidence"}</Typography></div></div>)}</div>
  <Page page={map.page} pages={map.pages} set={setPage}/>
 </Section>
}
const elapsed=(ms:number|null)=>ms===null?"Unknown":Math.round(ms/60000).toLocaleString()+" min";
export function Analytics({view,select,now}:Props){
 const [page,setPage]=useState(0),[project,setProject]=useProjectFilter(view,setPage),a=useMemo(()=>analytics(view,project),[view,project]),pages=Math.max(1,Math.ceil(Math.max(a.throughput.length,a.quality.length)/12)),p=Math.min(page,pages-1);
 return <Section id="analytics" eyebrow="DELIVERY / EVIDENCED SAMPLE" heading="Delivery analytics">
  <ProjectSelect view={view} value={project} change={setProject}/>
  <Typography variant="body2" color="text.secondary" sx={{my:1}}>Observed records only; not a complete ledger, performance rating, or forecast. Missing lifecycle dates are excluded from duration samples.</Typography>
  <div className="ops-inline-metrics">{[["Dated merged PRs",a.prCount?String(a.datedMerged):"Unknown",a.undatedMerged+" undated merges"],["Review wait median",elapsed(a.review.value),a.review.count+" comparable pairs"],["CI queue median",elapsed(a.ci.value),a.ci.count+" comparable pairs"],["Recurring blockers",a.historyCount?String(a.blockers.length):"Unknown",a.historyCount+" supplied histories"]].map(([label,value,note])=><div key={label}><Typography variant="caption">{label}</Typography><Typography variant="h3">{value}</Typography><Typography variant="caption" color="text.secondary">{note}</Typography></div>)}</div>
  <div className="ops-board"><div><Typography variant="h3">Dated PR throughput · UTC day</Typography>{a.throughput.length?a.throughput.slice(p*12,(p+1)*12).map(([day,n])=><div key={day} className="analytics-bar"><span>{day}</span><meter min={0} max={Math.max(...a.throughput.map(r=>r[1]),1)} value={n} aria-label={day+" merged PR observations"}/><b>{n}</b></div>):<Typography color="text.secondary" variant="body2">No dated merges supplied.</Typography>}</div><div><Typography variant="h3">Reported quality · UTC day</Typography>{a.quality.length?a.quality.slice(p*12,(p+1)*12).map(([day,c])=><div key={day} className="ops-job"><Typography variant="caption">{day}</Typography><Typography variant="body2">{Object.entries(c).map(([status,n])=>title(status)+" "+n).join(" · ")}</Typography></div>):<Typography color="text.secondary" variant="body2">No dated evidence supplied.</Typography>}<Typography variant="caption">{a.undatedEvidence} undated evidence records omitted from day series.</Typography></div></div>
  <Page page={p} pages={pages} set={setPage}/><Typography variant="h3">Recurring observed blockers</Typography>{a.blockers.length?<ul className="ops-jobs">{a.blockers.slice(0,10).map(w=><li key={w.id} className="ops-job"><ProjectLink view={view} id={w.projectID} select={select}/><Typography variant="body2">{w.title} · {w.count} observed blocker episodes</Typography></li>)}</ul>:<Typography variant="body2" color="text.secondary">No recurring episodes established by supplied histories.</Typography>}
  <RecordList label="Supplied PR lifecycle evidence" items={view.pullRequests.filter(r=>!project||r.projectID===project)} view={view} now={now}/>
 </Section>
}
export function FleetTimeline({view,select}:Props){
 const [type,setType]=useState(""),[query,setQuery]=useState(""),[page,setPage]=useState(0),[project,setProject]=useProjectFilter(view,setPage),events=useMemo(()=>timeline(view),[view]),rows=events.filter(r=>(!project||r.projectID===project)&&(!type||r.type===type)&&(!query.trim()||[r.title,r.note,r.provenance.source,r.provenance.reference].some(v=>v?.toLowerCase().includes(query.trim().toLowerCase())))),pages=Math.max(1,Math.ceil(rows.length/25)),p=Math.min(page,pages-1),groups=groupTimeline(rows.slice(p*25,(p+1)*25));
 return <Section id="timeline" eyebrow="FLEET / CHRONOLOGICAL OBSERVATIONS" heading="Delivery timeline">
  <Typography color="text.secondary" variant="body2">Dated observations newest first; undated records remain unknown. Reported historical failures are not exact-head failures.</Typography><div className="ops-filter"><ProjectSelect view={view} value={project} change={setProject}/><label className="preview-select-label">Event<select className="preview-select" value={type} onChange={e=>{setType(e.target.value);setPage(0)}}><option value="">All events</option>{["task","milestone","failure","decision","merge"].map(k=><option key={k} value={k}>{title(k)}</option>)}</select></label><TextField size="small" type="search" label="Search timeline" value={query} onChange={e=>{setQuery(e.target.value.slice(0,120));setPage(0)}}/></div>
  {groups.map(g=><div key={g.day}><Typography component="h3" variant="h3" sx={{my:1}}>{g.day==="unknown"?"Unknown date":g.day+" UTC"}</Typography><ol className="fleet-timeline">{g.events.map(r=><li key={r.key}><Typography variant="caption" color="text.secondary">{time(r.at)} · {title(r.type)}</Typography><div className="ops-heading"><Typography sx={{fontWeight:700}}>{r.title}</Typography><Chip size="small" variant="outlined" label={title(r.status)}/></div><ProjectLink view={view} id={r.projectID} select={select}/>{r.note&&<Typography variant="body2">{r.note}</Typography>}{r.relation&&<Typography variant="caption">{title(r.relation)} revision · reported result</Typography>}<div><Source p={r.provenance}/></div>{r.approvalURL&&<Link href={r.approvalURL} target="_blank" rel="noopener noreferrer">Supplied official page</Link>}</li>)}</ol></div>)}
  {!rows.length&&<Alert severity="info">No matching events supplied.</Alert>}<Page page={p} pages={pages} set={setPage}/>
 </Section>
}


export function OwnerDecisions({view,now,select}:Props){
 const [status,setStatus]=useState(""),[page,setPage]=useState(0),[project,setProject]=useProjectFilter(view,setPage);
 const rows=view.decisions.filter(d=>(!project||d.projectID===project)&&(!status||d.status===status)),pages=Math.max(1,Math.ceil(rows.length/10)),p=Math.min(page,pages-1);
 return <Section id="decisions" eyebrow="OWNER / OBSERVED DECISIONS" heading="Owner decision inbox">
  <Typography variant="body2" color="text.secondary">Supplied observations only. No approval is submitted here; the operator may separately open an existing official page.</Typography>
  <div className="ops-filter"><ProjectSelect view={view} value={project} change={setProject}/><label className="preview-select-label">Observed status<select className="preview-select" value={status} onChange={e=>{setStatus(e.target.value);setPage(0)}}><option value="">All states</option>{["pending","approved","declined","completed","unknown"].map(v=><option key={v} value={v}>{title(v)}</option>)}</select></label></div>
  {rows.length?<ul className="ops-jobs">{rows.slice(p*10,(p+1)*10).map(d=><li key={d.id} className="ops-job"><div className="ops-heading"><ProjectLink view={view} id={d.projectID} select={select}/><Chip size="small" color={d.status==="pending"?"warning":"default"} variant="outlined" label={title(d.status)}/></div><Typography sx={{fontWeight:700}}>{d.title}</Typography><Typography variant="body2">Rationale: {d.rationale||"Unknown"}</Typography><Typography variant="body2">Scope: {d.scope||"Unknown"}</Typography><Typography variant="caption" color="text.secondary">{title(observationFreshness(d.observedAt,now))} · {time(d.observedAt)}</Typography><div><Source p={d.provenance}/></div>{d.approvalURL&&<Link href={d.approvalURL} target="_blank" rel="noopener noreferrer">Open supplied official page</Link>}</li>)}</ul>:<Alert severity="info">No matching supplied decision observations.</Alert>}
  <Page page={p} pages={pages} set={setPage}/>
 </Section>
}
export function RecentChanges({view,select}:Props){
 const rows=useMemo(()=>[
  ...view.projects.map(r=>({key:"p:"+r.id,projectID:r.id,title:r.name,status:"Project observation",at:r.observedAt,provenance:r.provenance})),
  ...view.evidence.map(r=>({key:"e:"+r.id,projectID:r.projectID,title:r.name,status:title(r.reported)+" reported · "+title(r.current)+" exact-head",at:r.observedAt,provenance:r.provenance})),
  ...[...view.reviews,...view.tasks,...view.milestones,...view.decisions].map(r=>({key:"r:"+r.id,projectID:r.projectID,title:r.title,status:title(r.status),at:r.observedAt,provenance:r.provenance}))
 ].filter(r=>r.at&&Number.isFinite(Date.parse(r.at))).sort((a,b)=>Date.parse(b.at!)-Date.parse(a.at!)).slice(0,12),[view]);
 return <Section id="recent" eyebrow="FLEET / SUPPLIED TIMESTAMPS" heading="Recent changes">
  <ol className="fleet-timeline">{rows.map(r=><li key={r.key}><Typography variant="caption" color="text.secondary">{time(r.at)}</Typography><div className="ops-heading"><Typography sx={{fontWeight:700}}>{r.title}</Typography><ProjectLink view={view} id={r.projectID} select={select}/></div><Typography variant="body2">{r.status}</Typography><Source p={r.provenance}/></li>)}</ol>
  {!rows.length&&<Alert severity="info">No dated observations supplied.</Alert>}
 </Section>
}
