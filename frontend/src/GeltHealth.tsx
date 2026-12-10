import {useEffect,useState} from "react";
import {Alert,Box,Chip,Paper,Typography} from "@mui/material";
import {useObservation} from "./useObservation.ts";
import {geltHealthFreshness,parseGeltHealth,type GeltHealthView} from "./geltHealth.ts";

const title=(value:string)=>value.replaceAll("_"," ").replace(/^./,c=>c.toUpperCase());
const date=(value?:string)=>value?new Date(value).toLocaleString():"Unknown";
const count=(value:number|null|undefined)=>value===null||value===undefined?"Unknown":value.toLocaleString();
function Values({rows}:{rows:[string,string][]}){
 return <dl className="gelt-health-values">{rows.map(([name,value])=><div key={name}><dt>{name}</dt><dd>{value}</dd></div>)}</dl>;
}
function Details({view,age}:{view:GeltHealthView;age:"fresh"|"stale"|"unknown"}){
 const c=view.control!,j=view.journal!;
 return <>
  <Box className="gelt-health-grid">
   <Paper variant="outlined" className="gelt-health-card"><Typography component="h3" variant="h3">Caller-supplied recorded control</Typography><Values rows={[["State",title(c.state)],["Initialized",c.initialized===null?"Unknown":c.initialized?"Yes":"No"],["Breaker",title(c.breaker)],["Lockout",title(c.lockout)],["Reconciliation",title(c.reconciliation)],["Consistent",c.consistent===null?"Unknown":c.consistent?"Yes":"No"],["Observed",date(c.observedAt)]]}/></Paper>
   <Paper variant="outlined" className="gelt-health-card"><Typography component="h3" variant="h3">Caller supplied journal aggregates</Typography><Values rows={[["Journal summary",title(j.state)],["Entries",count(j.entries)],["Observations",count(j.observations)],["Risk within limits",count(j.riskWithinLimits)],["Risk limit exceeded",count(j.riskLimitExceeded)],["Risk unavailable",count(j.riskUnavailable)],["Breaker clear",count(j.breakerClear)],["Breaker halted",count(j.breakerHalted)],["Breaker unavailable",count(j.breakerUnavailable)],["Observed",date(j.observedAt)]]}/></Paper>
  </Box>
  <Typography variant="caption" color="text.secondary">Generated {date(view.generatedAt)} · read {date(view.readAt)} · {age} · control: caller supplied recorded local control · journal: caller supplied analytical aggregates.</Typography>
 </>;
}
export function GeltHealth(){
 const observation=useObservation("/api/gelt-health",parseGeltHealth),[elapsed,setElapsed]=useState(0),view=observation.state.kind==="ready"?observation.state.value:undefined;
 const readStart=observation.state.kind==="ready"?observation.state.readStart:undefined;
 useEffect(()=>{if(readStart===undefined)return;const timer=window.setInterval(()=>setElapsed(performance.now()-readStart),5000);return()=>window.clearInterval(timer)},[readStart]);
 const age=view?geltHealthFreshness(view,elapsed):"unknown";
 return <Box component="section" aria-labelledby="gelt-health-heading" sx={{mt:3,borderTop:1,borderColor:"divider",pt:2}}>
  <Box className="ops-heading"><Box><Typography variant="overline" color="primary.main" sx={{fontWeight:750,letterSpacing:".1em"}}>OPTIONAL / EXPLICIT SANITIZED SUMMARY</Typography><Typography component="h2" id="gelt-health-heading" variant="h2">Gelt health</Typography></Box></Box>
  <Typography color="text.secondary" variant="body2" sx={{my:1}}>Aggregate control, breaker and journal health only. No P&amp;L, positions, identifiers, raw journal content or action controls.</Typography>
  {view?.state==="ready"?<><Box className="ops-heading"><Chip variant="outlined" color={age==="stale"?"warning":"default"} label={(view.synthetic?"SYNTHETIC DEMO · ":"")+title(age)+" summary"}/></Box><Details view={view} age={age}/></>:
   <Alert severity="info">{observation.state.kind==="loading"?"Reading Gelt health…":view?.state==="disabled"?"Gelt health input not configured":"Configured Gelt health summary unavailable or invalid"}</Alert>}
 </Box>;
}
