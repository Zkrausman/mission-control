import {readdirSync,readFileSync} from "node:fs";
import {join,extname} from "node:path";
import {gzipSync} from "node:zlib";

// Aggregate emitted asset budgets, not just the entry chunk. Includes
// deferred chunks so splitting does not conceal size growth.
const limits={".js":{raw:800*1024,gzip:240*1024},".css":{raw:120*1024,gzip:30*1024},".woff2":{raw:160*1024,gzip:160*1024}};
const totals={".js":{raw:0,gzip:0,files:0},".css":{raw:0,gzip:0,files:0},".woff2":{raw:0,gzip:0,files:0}};
function walk(dir){
 for(const item of readdirSync(dir,{withFileTypes:true})){
  const path=join(dir,item.name);
  if(item.isDirectory()){walk(path);continue}
  const ext=extname(path);
  if(!Object.hasOwn(totals,ext))continue;
  const data=readFileSync(path);
  if(ext===".js"&&(data.includes(Buffer.from("Synthetic service"))||data.includes(Buffer.from("demo-job-1"))))throw Error("Synthetic fixture emitted in production bundle");
  totals[ext].raw+=data.length;totals[ext].gzip+=gzipSync(data,{level:9}).length;totals[ext].files++;
 }
}
walk("dist");
if(!totals[".js"].files)throw Error("No emitted JavaScript");
if(totals[".woff2"].files!==3)throw Error("Missing or unexpected emitted licensed font");
for(const ext of Object.keys(limits)){
 console.log(ext,JSON.stringify(totals[ext]),"limits",JSON.stringify(limits[ext]));
 if(totals[ext].raw>limits[ext].raw||totals[ext].gzip>limits[ext].gzip)process.exitCode=1;
}
