import {useState} from "react";
import {Alert,Box,Button,Dialog,DialogActions,DialogContent,DialogTitle,TextField,Typography} from "@mui/material";
import {PRESETS,DEFAULT_APPEARANCE,choosePreset,validColors,contrast,type Appearance,type Preset} from "./relay.ts";
import type {Mode} from "./theme.ts";
type Props={prefs:Appearance;save:(v:Appearance,makeDark?:boolean)=>void;mode:Mode;toggleMode:()=>void;persistent:boolean};
export function ThemePicker({prefs,save,mode,toggleMode,persistent}:Props){
 const [editing,setEditing]=useState(false),[surface,setSurface]=useState(prefs.surface),[accent,setAccent]=useState(prefs.accent);
 const valid=validColors(surface,accent),ratio=contrast(surface,accent);
 const edit=()=>{setSurface(prefs.surface);setAccent(prefs.accent);setEditing(true)};
 return <Box>
  <div className="relay-palettes">{(Object.keys(PRESETS) as Preset[]).map(name=><Button key={name} aria-pressed={prefs.preset===name&&mode==="dark"} variant="outlined" className="relay-palette" onClick={()=>save(choosePreset(name,prefs),true)} sx={{display:"grid",gap:1,p:1,borderColor:prefs.preset===name?"primary.main":"divider",justifyItems:"stretch",textAlign:"left",color:"text.primary"}}>
   <Box sx={{height:38,bgcolor:PRESETS[name].surface,border:"1px solid",borderColor:PRESETS[name].accent,borderRadius:1,display:"grid",placeItems:"center"}}><Box sx={{width:24,height:10,bgcolor:PRESETS[name].accent,borderRadius:1}}/></Box><span>{name}</span>
  </Button>)}</div>
  <div className="relay-picker-actions"><Button onClick={edit} variant="outlined">Custom colors</Button><Button onClick={toggleMode} variant="outlined">{mode==="light"?"Use selected dark theme":"Light contrast (session)"}</Button></div>
  <Typography variant="caption" color="text.secondary" role="status">{persistent?"Appearance preferences are stored in this browser.":"Storage unavailable · appearance applies for this session."}</Typography>
  {editing&&<Box sx={{mt:2,p:2,border:1,borderColor:"divider",borderRadius:1}}>
   <Typography variant="h3">Preview custom colors</Typography>
   <Box className="relay-custom-fields"><TextField label="Surface hex" size="small" value={surface} onChange={e=>setSurface(e.target.value.slice(0,7))}/><TextField label="Accent hex" size="small" value={accent} onChange={e=>setAccent(e.target.value.slice(0,7))}/></Box>
   {valid&&<Box sx={{p:2,bgcolor:surface,color:accent,borderRadius:1,border:"2px solid",borderColor:accent}}>Selected record preview · {ratio.toFixed(2)}:1 contrast</Box>}
   <Typography variant="caption" color="text.secondary" aria-live="polite">{valid?"Colors meet the dark-surface and accent contrast rule.":"Use two #RRGGBB colors; surface luminance below 0.075 and accent-to-surface contrast at least 4.5:1."}</Typography>
   <div className="relay-picker-actions"><Button onClick={()=>setEditing(false)}>Cancel</Button><Button variant="contained" disabled={!valid} onClick={()=>{save({preset:"Custom",surface:surface.toLowerCase(),accent:accent.toLowerCase(),compact:prefs.compact},true);setEditing(false)}}>Apply custom</Button></div>
  </Box>}
 </Box>
}
export function HeaderAppearance(props:Props){
 const [open,setOpen]=useState(false);
 return <><Button className="relay-appearance-button" variant="outlined" aria-label={"Change appearance · "+(props.mode==="light"?"Light contrast":props.prefs.preset)} aria-haspopup="dialog" aria-expanded={open} onClick={()=>setOpen(true)} sx={{borderRadius:"20px",color:"text.primary",borderColor:"divider",gap:1}}>
  <Box component="span" aria-hidden="true" sx={{width:9,height:9,borderRadius:"50%",bgcolor:"primary.main"}}/>{props.mode==="light"?"Light contrast":props.prefs.preset}
 </Button><Dialog open={open} onClose={()=>setOpen(false)} fullWidth maxWidth="sm" aria-labelledby="relay-picker-heading">
  <DialogTitle id="relay-picker-heading">Appearance</DialogTitle><DialogContent><ThemePicker {...props} save={(v,dark)=>{props.save(v,dark);setOpen(false)}} toggleMode={()=>{props.toggleMode();setOpen(false)}}/></DialogContent><DialogActions><Button onClick={()=>setOpen(false)}>Close</Button></DialogActions>
 </Dialog></>;
}
export function AppearanceSettings(props:Props){
 const [reset,setReset]=useState(false);
 return <Box sx={{display:"grid",gap:2}}>
  <Typography variant="h3" component="h3">Appearance</Typography><Typography variant="body2" color="text.secondary">Five Relay dark palettes. Changes apply immediately without replacing your task selection.</Typography><ThemePicker {...props}/>
  <Box sx={{pt:2,borderTop:1,borderColor:"divider"}}><Typography variant="h3">Display</Typography><label className="relay-density"><input type="checkbox" checked={props.prefs.compact} onChange={e=>props.save({...props.prefs,compact:e.target.checked})}/> Compact rows</label><Button variant="outlined" onClick={()=>setReset(true)}>Restore appearance defaults</Button></Box>
  <Dialog open={reset} onClose={()=>setReset(false)} aria-labelledby="relay-reset-heading"><DialogTitle id="relay-reset-heading">Restore Carbon and standard rows?</DialogTitle><DialogContent>Color and density reset only. Your supplied records and filters are unchanged.</DialogContent><DialogActions><Button onClick={()=>setReset(false)}>Cancel</Button><Button variant="contained" onClick={()=>{props.save({...DEFAULT_APPEARANCE},true);setReset(false)}}>Restore</Button></DialogActions></Dialog>
 </Box>
}
