import {useEffect,useState} from "react";
import {Button,Typography,Box} from "@mui/material";
const PREFIX="/react-preview/";
type InstallEvent=Event&{prompt:()=>Promise<void>;userChoice:Promise<{outcome:string}>};

export function previewScope(path:string){return path===PREFIX||path===PREFIX+"index.html"}
function standalone(){return window.matchMedia("(display-mode: standalone)").matches||Boolean((navigator as Navigator&{standalone?:boolean}).standalone)}
export function PreviewInstall(){
 const scoped=previewScope(location.pathname),[prompt,setPrompt]=useState<InstallEvent|null>(null),[installed,setInstalled]=useState(standalone),[unavailable,setUnavailable]=useState(false);
 useEffect(()=>{
  if(!scoped)return;
  const manifest=document.createElement("link");manifest.rel="manifest";manifest.href=PREFIX+"preview-manifest.webmanifest";document.head.append(manifest);
  const apple=document.createElement("link");apple.rel="apple-touch-icon";apple.href=PREFIX+"preview-icons/apple-touch-icon.png";document.head.append(apple);
  const before=(event:Event)=>{event.preventDefault();setPrompt(event as InstallEvent)};
  const done=()=>{setInstalled(true);setPrompt(null)};
  const media=window.matchMedia("(display-mode: standalone)"),changed=()=>setInstalled(standalone());
  window.addEventListener("beforeinstallprompt",before);window.addEventListener("appinstalled",done);media.addEventListener("change",changed);
  let alive=true;
  if(window.isSecureContext&&"serviceWorker" in navigator){
   navigator.serviceWorker.register(PREFIX+"preview-sw.js",{scope:PREFIX,updateViaCache:"none"}).catch(()=>{if(alive)setUnavailable(true)});
  }else setUnavailable(true);
  return()=>{alive=false;manifest.remove();apple.remove();window.removeEventListener("beforeinstallprompt",before);window.removeEventListener("appinstalled",done);media.removeEventListener("change",changed)};
 },[scoped]);
 if(!scoped||installed)return null;
 return <Box sx={{borderBottom:1,borderColor:"divider",p:1.5}}>
  <Typography variant="body2" sx={{fontWeight:700}}>Install private preview</Typography>
  <Typography variant="caption" color="text.secondary">Connect to the private HTTPS server. Android: browser install menu. iPhone: Share → Add to Home Screen. {unavailable?"Install support unavailable here.":"Offline mode displays only a generic unavailable screen."}</Typography>
  {prompt&&<Button variant="outlined" size="small" sx={{ml:1}} onClick={async()=>{const p=prompt;setPrompt(null);try{await p.prompt();await p.userChoice}catch{}}}>Install preview</Button>}
 </Box>;
}
