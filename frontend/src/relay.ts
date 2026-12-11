// Owner-approved Relay visual tokens. No product data or demo records.
export const PRESETS={
 Carbon:{surface:"#201f21",accent:"#ffd05b"},
 Phosphor:{surface:"#151a17",accent:"#c0f583"},
 Ember:{surface:"#211918",accent:"#ff997c"},
 Ultraviolet:{surface:"#201c2a",accent:"#cbb2ff"},
 Glacier:{surface:"#152027",accent:"#85d9f7"},
 Parchment:{surface:"#fffbef",accent:"#794600"},
 Porcelain:{surface:"#f5faff",accent:"#195794"}
} as const;
// Kept beside the approved surfaces so pure tests can qualify actual theme
// text and canvas tokens without loading Material UI or launching a browser.
export const MODE_COLORS={
 dark:{canvas:"#0d100f",textPrimary:"#f3f4ed",textSecondary:"#bcc3bb"},
 light:{canvas:"#eef0ed",textPrimary:"#202420",textSecondary:"#505a53"}
} as const;
export type Preset=keyof typeof PRESETS;
export type Appearance={preset:Preset|"Custom";surface:string;accent:string;compact:boolean};
export const DEFAULT_APPEARANCE:Appearance={preset:"Carbon",...PRESETS.Carbon,compact:false};
export const APPEARANCE_KEY="mission-control.relay.appearance.v1";
const hex=(v:unknown):v is string=>typeof v==="string"&&/^#[0-9a-f]{6}$/i.test(v);
export function luminance(value:string){
 if(!hex(value))return NaN;
 const rgb=[1,3,5].map(i=>parseInt(value.slice(i,i+2),16)/255).map(x=>x<=.04045?x/12.92:((x+.055)/1.055)**2.4);
 return rgb[0]*.2126+rgb[1]*.7152+rgb[2]*.0722;
}
export function contrast(a:string,b:string){const x=luminance(a),y=luminance(b);return (Math.max(x,y)+.05)/(Math.min(x,y)+.05)}
export function validColors(surface:unknown,accent:unknown):surface is string{
 return hex(surface)&&hex(accent)&&(luminance(surface)<.075||luminance(surface)>=.65)&&contrast(surface,accent)>=4.5;
}
export function appearanceMode(p:Appearance):"dark"|"light"{return luminance(p.surface)>=.65?"light":"dark"}
export function normalizeAppearance(raw:unknown):Appearance{
 if(!raw||typeof raw!=="object"||Array.isArray(raw))return {...DEFAULT_APPEARANCE};
 const v=raw as Record<string,unknown>;
 if(typeof v.compact!=="boolean")return {...DEFAULT_APPEARANCE};
 if(v.preset==="Custom"&&validColors(v.surface,v.accent)&&typeof v.accent==="string")return {preset:"Custom",surface:v.surface.toLowerCase(),accent:v.accent.toLowerCase(),compact:v.compact};
 if(typeof v.preset==="string"&&Object.hasOwn(PRESETS,v.preset)){
  const preset=v.preset as Preset,c=PRESETS[preset];
  if(v.surface===c.surface&&v.accent===c.accent)return {preset,...c,compact:v.compact};
 }
 return {...DEFAULT_APPEARANCE};
}
export function choosePreset(preset:Preset,prior:Appearance):Appearance{return {preset,...PRESETS[preset],compact:prior.compact}}
export function readAppearance():Appearance{try{return normalizeAppearance(JSON.parse(localStorage.getItem(APPEARANCE_KEY)||"null"))}catch{return {...DEFAULT_APPEARANCE}}}
export function persistAppearance(value:Appearance):boolean{try{localStorage.setItem(APPEARANCE_KEY,JSON.stringify(normalizeAppearance(value)));return true}catch{return false}}
