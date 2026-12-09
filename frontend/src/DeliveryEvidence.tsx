import {Alert,Box,Button,Chip,Typography} from "@mui/material";
import {useObservation} from "./useObservation.ts";
import {parseDelivery,deliveryFreshness,coverage,sampleMean} from "./delivery.ts";
const n=(v:number|null)=>v===null?"Unknown":v.toLocaleString();
const time=(v?:string)=>v?new Date(v).toLocaleString():"Unknown";
const duration=(v:number|null)=>v===null?"Unknown":v===0?"0 ms":v<60000?v.toLocaleString(undefined,{maximumFractionDigits:2})+" ms":(v/60000).toLocaleString(undefined,{maximumFractionDigits:2})+" min";
function Ratio({label,value,denominator}:{label:string;value:number|null;denominator:number|null}){
 const c=coverage(value,denominator);return <div className="delivery-signal"><Typography variant="caption" color="text.secondary">{label}</Typography><Typography variant="h3">{n(value)} <Typography component="span" variant="caption" color="text.secondary">of {n(denominator)}</Typography></Typography>{c.percentage!==null&&<meter className="ops-meter" min={0} max={100} value={c.percentage} aria-label={label+" observed coverage"}/>}</div>;
}
function TimePair({label,pair,denominator}:{label:string;pair:{samples:number|null;total:number|null};denominator:number|null}){
 return <div className="delivery-signal"><Typography variant="caption" color="text.secondary">{label}</Typography><Typography variant="h3">{duration(pair.total)}</Typography><Typography variant="caption" color="text.secondary">{n(pair.samples)} measured samples / {n(denominator)} completed · sample mean {duration(sampleMean(pair))}</Typography></div>;
}
export function DeliveryEvidence(){
 const data=useObservation("/api/delivery-evidence",parseDelivery),view=data.state.kind==="ready"?data.state.value:undefined,age=view?deliveryFreshness(view,data.state.kind==="ready"?performance.now()-data.state.readStart:0):"unknown";
 return <Box id="delivery-evidence" className="ops-section" sx={{mt:3,pt:2,borderTop:1,borderColor:"divider"}}>
  <div className="ops-heading"><div><Typography variant="overline" color="primary.main" sx={{letterSpacing:".09em",fontWeight:700}}>OPTIONAL / EXPLICIT LOCAL AGGREGATES</Typography><Typography variant="h2" component="h3" id="delivery-evidence-heading" tabIndex={-1}>Delivery evidence &amp; friction</Typography></div><Button variant="outlined" disabled={data.state.kind==="loading"} onClick={()=>void data.read()}>Refresh aggregates</Button></div>
  <Typography variant="body2" color="text.secondary" sx={{my:1}}>Measured samples only. No raw prompts or identities, cost estimation, process control, or scoring. Repeated checks may be required by review.</Typography>
  {!view||view.state!=="ready"?<Alert severity="info">{data.state.kind==="loading"?"Reading optional delivery aggregates…":view?.state==="disabled"?"Delivery evidence input not configured":"Delivery evidence unavailable or not integrated in this backend"}</Alert>:<>
   <div className="ops-heading"><Chip variant="outlined" color={age==="stale"?"warning":"default"} label={(view.synthetic?"SYNTHETIC DEMO · ":"")+age+" reporting window"}/><Typography variant="caption" color="text.secondary">Window {time(view.start)} – {time(view.end)} · exported {time(view.generatedAt)}</Typography></div>
   <div className="delivery-grid"><Ratio label="Work completed" value={view.work.completed} denominator={view.work.observed}/><Ratio label="Milestones completed" value={view.milestones.completed} denominator={view.milestones.observed}/><Ratio label="Explicit stalls" value={view.work.stalled} denominator={view.work.observed}/><Ratio label="Unchanged-head repeated checks" value={view.verification.repeat} denominator={view.verification.eligible}/><Ratio label="Completed verifications" value={view.verification.completed} denominator={view.verification.observed}/><Ratio label="Assessed responses" value={view.responses.assessed} denominator={view.responses.observed}/><Ratio label="Assessed receipt-only" value={view.responses.receipt} denominator={view.responses.assessed}/><TimePair label="Work elapsed · sample sum" pair={view.work.elapsed} denominator={view.work.completed}/><TimePair label="Verification · sample sum" pair={view.verification.duration} denominator={view.verification.completed}/></div>
   <Typography variant="h3" sx={{mt:1}}>Actually reported token counts</Typography><div className="delivery-grid">{(["input","output","total"] as const).map(k=><div key={k} className="delivery-signal"><Typography variant="caption" color="text.secondary">{k==="total"?"Directly reported total":k+" tokens"}</Typography><Typography variant="h3">{n(view.tokens[k].total)}</Typography><Typography variant="caption" color="text.secondary">{n(view.tokens[k].samples)} reports / {n(view.tokens.observed)} observed invocations</Typography></div>)}</div>
   <Typography variant="caption" color="text.secondary">Sample sums may overlap; not wall-clock runtime. Direct total is never inferred from input/output.</Typography>
  </>}
 </Box>;
}
