import {createTheme} from "@mui/material/styles";
import {type Appearance,DEFAULT_APPEARANCE} from "./relay.ts";
export type Mode="dark"|"light";
export function missionTheme(mode:Mode,p:Appearance=DEFAULT_APPEARANCE){
 const dark=mode==="dark",accent=dark?p.accent:"#00677e",surface=dark?p.surface:"#ffffff",canvas=dark?"#0d100f":"#edf3f7";
 const rule=dark?"#"+[1,3,5].map(i=>Math.round(parseInt(surface.slice(i,i+2),16)*.82+255*.18).toString(16).padStart(2,"0")).join(""):"#d3dee7";
 return createTheme({
  palette:{
   mode,primary:{main:accent,contrastText:dark?surface:"#ffffff"},
   secondary:{main:dark?"#d4c9ee":"#604db1"},
   success:{main:dark?"#a6e8c2":"#157651"},
   error:{main:dark?"#ff9b9b":"#bc2942"},
   warning:{main:dark?"#ffdc95":"#9a6100"},
   info:{main:dark?"#85d9f7":"#126cb0"},
   background:{default:canvas,paper:surface},
   text:{primary:dark?"#f3f4ed":"#122333",secondary:dark?"#bcc3bb":"#405b6c"},
   divider:rule
  },
  shape:{borderRadius:6},
  typography:{
   fontFamily:'Inter, ui-sans-serif, system-ui, sans-serif',fontSize:15,body1:{fontSize:15,lineHeight:1.5},
   h1:{fontFamily:'"Space Grotesk", sans-serif',fontWeight:700,letterSpacing:"-.045em",fontSize:"clamp(38px,4vw,64px)",lineHeight:1.06},
   h2:{fontFamily:'"Space Grotesk", sans-serif',fontSize:"26px",fontWeight:700,letterSpacing:"-.045em",lineHeight:1.06},
   h3:{fontFamily:'"Space Grotesk", sans-serif',fontSize:"19px",fontWeight:700,letterSpacing:"-.035em",lineHeight:1.15},
   button:{fontWeight:650,textTransform:"none"},
   caption:{fontFamily:'"JetBrains Mono", ui-monospace, monospace',fontWeight:500,fontSize:"12px",lineHeight:1.5}
  },
  components:{
   MuiButton:{defaultProps:{disableElevation:true},styleOverrides:{root:{borderRadius:6,minHeight:40,"&:focus-visible":{outline:"3px solid "+accent,outlineOffset:"2px"}}}},
   MuiPaper:{styleOverrides:{root:{backgroundImage:"none"}}},
   MuiDialog:{styleOverrides:{paper:{backgroundImage:"none"}}},
   MuiChip:{styleOverrides:{root:{fontWeight:600,borderRadius:20}}},
   MuiTableCell:{styleOverrides:{root:{fontVariantNumeric:"tabular-nums",padding:p.compact?"8px":"16px","@media(max-width:620px)":{padding:p.compact?"6px":"10px"}},head:{fontWeight:600,fontSize:"12px"}}}
  }
 });
}
