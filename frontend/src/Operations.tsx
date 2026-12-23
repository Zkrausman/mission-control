import {useEffect,useRef,useState,type ReactNode} from "react";
import {Alert,Box,Button,Chip,Paper,Stack,Table,TableBody,TableCell,TableContainer,TableHead,TableRow,Typography} from "@mui/material";
import {DeliveryEvidence} from "./DeliveryEvidence.tsx";
import {GeltHealth} from "./GeltHealth.tsx";
import {useObservation} from "./useObservation.ts";
import {parseCoordination,parseKnowledge,parseMetrics,coordinationFreshness,leaseStatus,jobTiming,knowledgeFreshness,providerFreshness,aggregateSearches,metricFreshness,measuredMemoryWarning,MODES,REVIEWS,type Job,type Capacity,type Metrics} from "./extras.ts";

const title=(s:string)=>s.replaceAll("_"," ").replace(/^./,x=>x.toUpperCase());
const time=(v:string|undefined)=>v?new Date(v).toLocaleString():"Unknown";
const metric=(n:number|null,unit="")=>n===null?"Unknown":n.toLocaleString()+unit;
const percent=(n:number|null|undefined)=>n===undefined||n===null?"Unknown":n.toFixed(2)+"%";
const labels={unique_decision_groups:"Unique reviewed groups",supported:"Supported",partial:"Partial",unsupported:"Unsupported",reviewed_misses:"Reviewed misses",reused_decision_groups:"Reused groups"};
function Heading({id,eyebrow,title:heading,children}:{id:string;eyebrow:string;title:string;children?:ReactNode}){
 return <Box className="ops-heading"><Box><Typography variant="overline" color="primary.main" sx={{fontWeight:750,letterSpacing:".1em"}}>{eyebrow}</Typography><Typography component="h2" id={id} tabIndex={-1} variant="h2">{heading}</Typography></Box>{children}</Box>;
}
function Values({rows}:{rows:[string,ReactNode][]}){
 return <dl className="ops-values">{rows.map(([name,value])=><div key={name}><dt>{name}</dt><dd>{value}</dd></div>)}</dl>;
}
function JobRow({job,position}:{job:Job;position?:number}){
 const [open,setOpen]=useState(false),t=jobTiming(job),minutes=(n:number|null)=>n===null?"Unknown":(n/60000).toLocaleString(undefined,{maximumFractionDigits:2})+" min";
 return <li className="ops-job"><Box className="ops-heading"><Typography variant="body2" sx={{fontWeight:700}}>{position?position+". ":""}{job.label}</Typography><Chip size="small" variant="outlined" label={title(job.state)}/></Box>
  <Typography variant="caption" color="text.secondary">{job.id} · {job.requestedMiB===null?"Requested RAM unknown":job.requestedMiB.toLocaleString()+" MiB requested estimate"}</Typography>
  <Typography variant="caption" component="p" color="text.secondary">Queued {time(t.queued)} · reservation wait {minutes(t.queueWait)} · observed completed run {minutes(t.observedRun)} · terminal {time(t.terminal)}</Typography>
  <details className="ops-details" onToggle={e=>setOpen(e.currentTarget.open)}><summary>{job.events.length} recorded lifecycle observations</summary>{open&&<ol>{job.events.map((e,i)=><li key={i}>{title(e.state)} · {time(e.at)}{e.leaseUntil?" · lease until "+time(e.leaseUntil):""}</li>)}</ol>}</details>
 </li>;
}
function Bytes(n:number|null){if(n===null)return "Unknown";if(n===0)return "0 B";return n>=2**30?(n/2**30).toFixed(2)+" GiB":n>=2**20?(n/2**20).toFixed(2)+" MiB":n.toLocaleString()+" B"}
function CapacityLine({name,c,ram=false}:{name:string;c:Capacity;ram?:boolean}){
 const label=c.state==="not_configured"?"Not configured":c.state==="not_ram_backed"?"Not RAM-backed":c.state==="unbounded"?"No bounded quota":c.state!=="available"?"Unknown":ram?Bytes(c.available)+" available":Bytes(c.occupied)+" occupied";
 const part=ram?c.available:c.occupied,bar=c.state==="available"&&c.total!==null&&c.total>0&&part!==null&&part<=c.total?100*part/c.total:null;
 return <div className="ops-resource-line"><Typography variant="body2" sx={{fontWeight:650}}>{name}</Typography><Typography variant="body2">{label}</Typography>{bar!==null&&<meter className="ops-meter" min={0} max={100} value={bar} aria-label={name+(ram?" available":" occupied")+" percentage"}/>}<Typography variant="caption" color="text.secondary">{c.total===null?c.reason||"Capacity unknown":Bytes(c.total)+" total · "+c.source}</Typography></div>;
}
function Trend({m,kind}:{m:Metrics;kind:"cpu"|"memory"|"io"}){
 const points=m.pressure.history.filter(p=>p.at&&p[kind]!==null),first=Date.parse(points[0]?.at||""),last=Date.parse(points.at(-1)?.at||"");
 if(!points.length||!Number.isFinite(first)||!Number.isFinite(last))return <Typography color="text.secondary" variant="caption">Comparable observations unavailable</Typography>;
 const max=Math.max(1,...points.map(p=>p[kind]!));
 return <svg viewBox="0 0 280 64" className="ops-trend" role="img" aria-label={kind+" some PSI samples; scale 0 to "+max.toFixed(2)+" percent"}>
  <line x1="4" y1="58" x2="276" y2="58" stroke="currentColor" opacity=".35"/>
  {m.pressure.history.map((p,i,all)=>{
   const t=Date.parse(p.at||""),v=p[kind];if(!Number.isFinite(t)||v===null)return null;
   const x=last===first?140:4+272*(t-first)/(last-first),y=58-52*v/max,prev=all[i-1],pt=Date.parse(prev?.at||""),pv=prev?.[kind];
   const connect=Number.isFinite(pt)&&pv!==null&&pv!==undefined&&t>=pt&&t-pt<=60000;
   return <g key={i}>{connect&&<line x1={last===first?140:4+272*(pt-first)/(last-first)} y1={58-52*pv/max} x2={x} y2={y} stroke="currentColor" strokeWidth="1.7"/>}<circle cx={x} cy={y} r="2.4" fill="currentColor"/></g>
  })}
 </svg>;
}
function PressureDetail({metrics,now}:{metrics:Metrics;now:number}){
 const age=metricFreshness(metrics,now),usable=age==="fresh";
 return <Box sx={{minWidth:0}}>
  <Typography color="text.secondary" variant="caption">{title(age)} local sample · {time(metrics.observedAt)} · no process data</Typography>
  <Box className="ops-inline-metrics">{(["cpu","ram","gpu","disk"] as const).map(k=><div key={k}><Typography variant="caption" color="text.secondary">{k==="disk"?"Root disk":k.toUpperCase()}</Typography><Typography sx={{fontWeight:730}}>{percent(metrics[k].percent)}</Typography><Typography variant="caption" color="text.secondary">{metrics[k].percent===null?metrics[k].reason||"Unavailable":metrics[k].source}</Typography></div>)}</Box>
  {metrics.resources?<><Typography variant="h3" sx={{mt:2}}>Measured capacity</Typography><Box className="ops-capacity-grid"><CapacityLine name="RAM available" c={metrics.resources.ram} ram/><CapacityLine name="Swap occupancy" c={metrics.resources.swap}/><CapacityLine name="RAM-backed /tmp" c={metrics.resources.tmp}/></Box>
   <Alert severity={usable&&metrics.resources.headroom.state==="critical"?"error":usable&&metrics.resources.headroom.state==="caution"?"warning":"info"} sx={{mt:1}}>{usable?title(metrics.resources.headroom.state):"Headroom unknown · sample not fresh"}{usable&&metrics.resources.headroom.reasons.length?" · "+metrics.resources.headroom.reasons.join("; "):""}</Alert></>:<Typography color="text.secondary" variant="caption">Capacity extension not supplied by this backend.</Typography>}
  <Box className="ops-pressure-grid" sx={{mt:2}}>{(["cpu","memory","io"] as const).map(k=>{
   const s=metrics.pressure[k];return <div className="ops-psi" key={k}><Typography variant="h3">{title(k)} stalls</Typography><Values rows={([10,60,300] as const).map(n=>[n+"s some",percent(s.some?.[`avg${n}`])])}/>{k!=="cpu"&&<Values rows={([10,60,300] as const).map(n=>[n+"s full",percent(s.full?.[`avg${n}`])])}/>}<Trend m={metrics} kind={k}/><Typography variant="caption" color="text.secondary">{s.source}</Typography></div>
  })}</Box>
  <Values rows={[["Swap pages in",metric(metrics.pressure.paging.in)],["Swap pages out",metric(metrics.pressure.paging.out)],["Major page faults",metric(metrics.pressure.paging.major)],["Comparable interval",metric(metrics.pressure.paging.seconds," s")]]}/>
  <Alert severity={usable&&metrics.pressure.advisory.state==="caution"?"warning":"info"} sx={{mt:1}}>{usable?title(metrics.pressure.advisory.state):"Unknown · no fresh advisory"}{usable&&metrics.pressure.advisory.reasons.length?" · "+metrics.pressure.advisory.reasons.join("; "):""} · Advisory only.</Alert>
 </Box>;
}
export function Operations({now,showGelt=true}:{now:number;showGelt?:boolean}){
 const metrics=useObservation("/api/system-metrics",parseMetrics),coord=useObservation("/api/coordination",parseCoordination);
 const sample=metrics.state.kind==="ready"?metrics.state.value:undefined,view=coord.state.kind==="ready"?coord.state.value:undefined;
 const elapsed=coord.state.kind==="ready"?performance.now()-coord.state.readStart:0;
 const warning=measuredMemoryWarning(sample,now),[page,setPage]=useState(0),[queuePage,setQueuePage]=useState(0);const nudged=useRef(false);
 useEffect(()=>{if(!nudged.current&&sample?.enabled&&sample.cpu.percent===null){nudged.current=true;const timer=window.setTimeout(()=>void metrics.read(),2100);return()=>window.clearTimeout(timer)}},[sample,metrics.read]);
 const history=view?.history||[],pages=Math.max(1,Math.ceil(history.length/10)),safePage=Math.min(page,pages-1),queue=view?.queue||[],queuePages=Math.max(1,Math.ceil(queue.length/10)),safeQueue=Math.min(queuePage,queuePages-1);
 return <Paper variant="outlined" component="section" id="operations" className="ops-section" sx={{p:{xs:2,sm:3}}}>
  <Heading id="operations-heading" eyebrow="WORKSTATION / COOPERATIVE COORDINATION" title="Resource control desk"><Stack direction="row" sx={{gap:1,flexWrap:"wrap"}}><Button variant="outlined" onClick={()=>void metrics.read()} disabled={metrics.state.kind==="loading"}>Sample metrics</Button><Button variant="outlined" onClick={()=>{setPage(0);setQueuePage(0);void coord.read()}} disabled={coord.state.kind==="loading"}>Refresh queue</Button></Stack></Heading>
  <Typography color="text.secondary" variant="body2" sx={{my:1}}>Manual observations only. No process is started, stopped, approved or automatically reassigned.</Typography>
  <Box className="ops-board">
   <Box className="ops-slot" sx={{borderColor:"divider"}}><Typography variant="overline">SINGLE ADVISORY RESERVATION</Typography>
    <Typography variant="h3" sx={{mb:1}}>{view?leaseStatus(view,elapsed):coord.state.kind==="loading"?"Reading queue…":"Coordination unavailable"}</Typography>
    <Typography color="text.secondary" variant="caption">{view?.state==="ready"?title(coordinationFreshness(view,elapsed))+" read · "+time(view.readAt)+" · last change "+time(view.updatedAt):view?.state==="disabled"?"Local ledger not initialized":"No current ledger observations"}</Typography>
    {view?.active&&<><ul className="ops-jobs"><JobRow job={view.active}/></ul><Typography variant="caption">Recorded lease until {time(view.active.leaseUntil)}</Typography></>}
    <Typography color="text.secondary" variant="body2" sx={{mt:1}}>Expired leases stay held until manually resolved. Reservation is not permission to run work.</Typography>
   </Box>
   <Box className="ops-slot" sx={{borderColor:"divider"}}><Typography variant="overline">MEASURED MEMORY CONTEXT</Typography><Alert severity={warning.severity} sx={{my:1}}>{warning.label}</Alert><Typography variant="caption" color="text.secondary">10-second PSI · some {sample&&metricFreshness(sample,now)==="fresh"?percent(sample.pressure.memory.some?.avg10):"Unknown"} · full {sample&&metricFreshness(sample,now)==="fresh"?percent(sample.pressure.memory.full?.avg10):"Unknown"}</Typography><ul className="ops-small">{warning.reasons.map(r=><li key={r}>{r}</li>)}</ul></Box>
  </Box>
  <Box className="ops-board" sx={{mt:2}}>
   <Box><Typography variant="h3">FIFO pending requests · {view?.state==="ready"?view.queue.length:"Unknown"}</Typography>{view?.state==="ready"?<ul className="ops-jobs">{view.queue.length?queue.slice(safeQueue*10,(safeQueue+1)*10).map((j,i)=><JobRow key={j.id} job={j} position={safeQueue*10+i+1}/>):<li>No queued requests in last read.</li>}</ul>:<Typography color="text.secondary">Queue unavailable.</Typography>}{queuePages>1&&<Box className="ops-heading"><Button size="small" disabled={safeQueue===0} onClick={()=>setQueuePage(safeQueue-1)}>Previous</Button><Typography variant="caption">Page {safeQueue+1}/{queuePages}</Typography><Button size="small" disabled={safeQueue===queuePages-1} onClick={()=>setQueuePage(safeQueue+1)}>Next</Button></Box>}</Box>
   <Box><Typography variant="h3">Persistent job history · {view?.state==="ready"?history.length:"Unknown"}</Typography><Box className="ops-heading"><Button size="small" disabled={safePage===0} onClick={()=>setPage(safePage-1)}>Newer</Button><Typography variant="caption">Page {safePage+1} / {pages}</Typography><Button size="small" disabled={safePage===pages-1} onClick={()=>setPage(safePage+1)}>Older</Button></Box>{view?.state==="ready"?<ul className="ops-jobs">{history.length?history.slice(safePage*10,(safePage+1)*10).map(j=><JobRow key={j.id} job={j}/>):<li>No terminal observations supplied.</li>}</ul>:<Typography color="text.secondary">History unavailable.</Typography>}</Box>
  </Box>
  <Box sx={{mt:3,borderTop:1,borderColor:"divider",pt:2}}><Typography variant="h2" component="h3">Local system-pressure detail</Typography>{sample?.enabled?<PressureDetail metrics={sample} now={now}/>:<Alert severity="info">{metrics.state.kind==="loading"?"Reading local metric availability…":sample?.enabled===false?"Local metrics disabled by operator.":"Local metrics unavailable."}</Alert>}</Box>
  <DeliveryEvidence/>
  {showGelt&&<GeltHealth/>}
 </Paper>;
}
export function Knowledge(){
 const knowledge=useObservation("/api/knowledge-usage",parseKnowledge),[page,setPage]=useState(0);
 const v=knowledge.state.kind==="ready"?knowledge.state.value:undefined,elapsed=knowledge.state.kind==="ready"?performance.now()-knowledge.state.readStart:0;
 const age=v?knowledgeFreshness(v,elapsed):"unknown",providers=v?.providers||[],pages=Math.max(1,Math.ceil(providers.length/4)),safePage=Math.min(page,pages-1),visible=providers.slice(safePage*4,(safePage+1)*4);
 return <Paper variant="outlined" component="section" id="knowledge" className="ops-section" sx={{p:{xs:2,sm:3}}}>
  <Heading id="knowledge-heading" eyebrow="OPTIONAL / LOCAL AGGREGATES" title="Knowledge usage"><Button variant="outlined" disabled={knowledge.state.kind==="loading"} onClick={()=>{setPage(0);void knowledge.read()}}>Refresh knowledge usage</Button></Heading>
  <Typography color="text.secondary" variant="body2" sx={{my:1}}>Provider-reported aggregate observations only. No query, document or raw event data.</Typography>
  {!v||v.state!=="ready"?<Alert severity="info">{knowledge.state.kind==="loading"?"Reading knowledge usage…":v?.state==="disabled"?"Knowledge usage input not configured":"Configured knowledge usage unavailable or invalid"}</Alert>:<>
   <Box className="ops-heading"><Chip variant="outlined" color={age==="stale"?"warning":"default"} label={(v.synthetic?"SYNTHETIC DEMO · ":"")+title(age)+" reporting window"}/><Typography variant="caption" color="text.secondary">Window {time(v.start)} – {time(v.end)} · exported {time(v.generatedAt)}</Typography></Box>
   <Box className="ops-board" sx={{my:2}}><Box><Typography variant="h3">Provider search operations</Typography><Values rows={aggregateSearches(providers).map(r=>[title(r.mode),metric(r.count)+" · "+r.known+"/"+r.total+" slots"])} /><Typography variant="caption" color="text.secondary">Complete mode coverage only; not distinct user searches.</Typography></Box>
   <Box><Typography variant="h3">Explicit cross-provider deduplication</Typography>{v.cross?<Values rows={REVIEWS.map(k=>[labels[k],metric(v.cross![k])])}/>:<Typography color="text.secondary">Unknown — not inferred from per-provider unique groups.</Typography>}</Box></Box>
   <Box className="ops-heading"><Typography variant="h3">{providers.length} provider slots · page {safePage+1}/{pages}</Typography><Stack direction="row"><Button size="small" disabled={safePage===0} onClick={()=>setPage(safePage-1)}>Previous</Button><Button size="small" disabled={safePage===pages-1} onClick={()=>setPage(safePage+1)}>Next</Button></Stack></Box>
   <TableContainer role="region" aria-label="Scrollable provider aggregates" tabIndex={0}><Table size="small" sx={{minWidth:500}}><TableHead><TableRow><TableCell>Observation</TableCell>{visible.map(p=><TableCell key={p.slot} align="right">Provider {p.slot}</TableCell>)}</TableRow></TableHead><TableBody>
    <TableRow><TableCell>Observed / freshness</TableCell>{visible.map(p=><TableCell key={p.slot} align="right">{title(providerFreshness(v,p,elapsed))} · {time(p.observedAt)}</TableCell>)}</TableRow>
    {MODES.map(k=><TableRow key={k}><TableCell>{title(k)} searches</TableCell>{visible.map(p=><TableCell align="right" key={p.slot}>{metric(p.searches[k])}</TableCell>)}</TableRow>)}
    {REVIEWS.map(k=><TableRow key={k}><TableCell>{labels[k]}</TableCell>{visible.map(p=><TableCell align="right" key={p.slot}>{metric(p.reviewed[k])}</TableCell>)}</TableRow>)}
    <TableRow><TableCell>Latency p95</TableCell>{visible.map(p=><TableCell key={p.slot} align="right">{metric(p.p95," ms")}</TableCell>)}</TableRow><TableRow><TableCell>Latency samples</TableCell>{visible.map(p=><TableCell key={p.slot} align="right">{metric(p.samples)}</TableCell>)}</TableRow>
   </TableBody></Table></TableContainer>
  </>}
 </Paper>;
}
