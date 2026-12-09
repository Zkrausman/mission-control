// Explicitly stage the already-built, generic production artifact for Go's
// static embed. No private input or operator-selected filesystem path.
import {mkdir,readFile,readdir,writeFile} from "node:fs/promises";
import {fileURLToPath} from "node:url";
import {join} from "node:path";
import {createHash} from "node:crypto";
import {FONT_HASHES} from "./font-assets.mjs";
const frontend=fileURLToPath(new URL("../",import.meta.url)),dist=join(frontend,"dist"),target=join(frontend,"../internal/dashboard/static/react-preview");
const fixed=new Set(["index.html","preview-manifest.webmanifest","preview-sw.js","preview-offline.html","preview-offline.css","preview-icons/icon-192.png","preview-icons/icon-512.png","preview-icons/icon-192-maskable.png","preview-icons/icon-512-maskable.png","preview-icons/apple-touch-icon.png","preview-icons/mission-control.svg","preview-icons/favicon.ico","preview-font-licenses/inter.txt","preview-font-licenses/space-grotesk.txt","preview-font-licenses/jetbrains-mono.txt"]);
const files=new Map(),fonts=new Set();
async function collect(dir,relative=""){
 for(const item of await readdir(dir,{withFileTypes:true})){
  const name=relative+item.name,path=join(dir,item.name);
  if(item.isDirectory()&&(name==="assets"||name==="preview-icons"||name==="preview-font-licenses")){await collect(path,name+"/");continue}
  if(!item.isFile()||!fixed.has(name)&&!/^assets\/[A-Za-z0-9_-]{1,96}\.(js|css|woff2)$/.test(name))throw Error("Unexpected preview artifact member");
  const bytes=await readFile(path);
  if(bytes.length===0||bytes.length>1024*1024||files.size>=32)throw Error("Preview artifact outside bound");
  if(name.endsWith(".js")&&(bytes.includes(Buffer.from("Synthetic service"))||bytes.includes(Buffer.from("demo-job-1"))))throw Error("Synthetic fixture in production artifact");
  if(name.endsWith(".woff2")){
   const match=name.match(/^assets\/(inter|space-grotesk|jetbrains-mono)-[A-Za-z0-9_-]{1,80}\.woff2$/);
   if(!match||fonts.has(match[1])||createHash("sha256").update(bytes).digest("hex")!==FONT_HASHES[match[1]])throw Error("Unapproved font asset");
   fonts.add(match[1]);
  }
  files.set(name,bytes);
 }
}
await collect(dist);
if(fonts.size!==Object.keys(FONT_HASHES).length||[...fixed].some(n=>!files.has(n))||![...files.keys()].some(n=>/^assets\/.*\.js$/.test(n)))throw Error("Incomplete preview artifact");
const html=files.get("index.html").toString("utf8");
if(html.split("MISSION_CONTROL_STYLE_NONCE").length!==2)throw Error("Missing preview nonce insertion point");
for(const m of html.matchAll(/(?:src|href)="\.\/(assets\/[^"]+)"/g))if(!files.has(m[1]))throw Error("Missing referenced asset");
// Refuse to overwrite any prior staged directory. CI always starts from a
// clean checkout. Interactive acceptance uses an isolated clean checkout.
await mkdir(target);
await mkdir(join(target,"assets"));await mkdir(join(target,"preview-icons"));await mkdir(join(target,"preview-font-licenses"));
for(const [name,bytes] of files)await writeFile(join(target,name),bytes,{flag:"wx"});
console.log("Staged",files.size,"generic production preview assets into Go embed");
