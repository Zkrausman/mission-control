import {createTheme} from "@mui/material/styles";
export type Mode="dark"|"light";

export function missionTheme(mode:Mode){
 const dark=mode==="dark";
 return createTheme({
  palette:{
   mode,
   primary:{main:dark?"#6ed5e9":"#00677e",contrastText:dark?"#07151f":"#ffffff"},
   secondary:{main:dark?"#baa7ff":"#604db1"},
   success:{main:dark?"#6bd5a8":"#157651"},
   error:{main:dark?"#ff8b99":"#bc2942"},
   warning:{main:dark?"#f6c56c":"#9a6100"},
   info:{main:dark?"#8fc7ff":"#126cb0"},
   background:{default:dark?"#0a1220":"#edf3f7",paper:dark?"#142133":"#ffffff"},
   text:{primary:dark?"#edf5ff":"#122333",secondary:dark?"#adc2d1":"#405b6c"},
   divider:dark?"#304659":"#d3dee7"
  },
  shape:{borderRadius:10},
  typography:{
   fontFamily:'"Inter", ui-sans-serif, system-ui, -apple-system, "Segoe UI", sans-serif',
   h1:{fontWeight:760,letterSpacing:"-.045em",fontSize:"clamp(2rem,5vw,3.6rem)",lineHeight:1.1},
   h2:{fontSize:"1.2rem",fontWeight:700,letterSpacing:"-.02em"},
   h3:{fontSize:"1rem",fontWeight:700},
   button:{fontWeight:650,textTransform:"none"},
   caption:{fontWeight:550}
  },
  components:{
   MuiButton:{styleOverrides:{root:{borderRadius:8,minHeight:38}}},
   MuiPaper:{styleOverrides:{root:{backgroundImage:"none"}}},
   MuiChip:{styleOverrides:{root:{fontWeight:650}}},
   MuiTableCell:{styleOverrides:{root:{fontVariantNumeric:"tabular-nums"},head:{fontWeight:700,fontSize:".72rem",letterSpacing:".04em"}}}
  }
 });
}
