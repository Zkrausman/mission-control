// Regenerate the shared Go embed from an explicitly supplied npm tarball.
import {createHash} from "node:crypto";
import {execFileSync} from "node:child_process";
import {mkdtempSync,readFileSync,writeFileSync,rmSync,copyFileSync} from "node:fs";
import {tmpdir} from "node:os";
import {join} from "node:path";
import {build} from "vite";

const archive=readFileSync(process.argv[2]);
if(createHash("sha512").update(archive).digest("base64")!=="Ie8UKY9x00MsuR3jO6AzUwzK2Z6MIV3Tf4EDdITiuk8Uaz8K7g0R082WqsqNaSU8DdgkrRvZThzhit83mi/uiw==")throw Error("Expected pele@1.13.0");
const dir=mkdtempSync(join(tmpdir(),"pele-"));
const vendor=new URL("../../internal/dashboard/static/vendor/",import.meta.url);
try{
 execFileSync("tar",["xz","-C",dir],{input:archive});
 const entry=join(dir,"entry.js");
 writeFileSync(entry,`import {register,render} from "./package/dist/esm/core.js";
 import flowchart from "./package/dist/esm/diagrams/flowchart.js";
 register(flowchart);
 export function flow(source){return render(source).svg}`);
 const [result]=await build({configFile:false,build:{write:false,target:"es2022",minify:true,rolldownOptions:{output:{minify:true}},lib:{entry,formats:["es"]}}});
 if(result.output.length!==1)throw Error("Unexpected chunks");
 writeFileSync(new URL("pele-flow.js",vendor),result.output[0].code.replace(/^\/\/ .*pele-.*$/gm,""));
 copyFileSync(join(dir,"package/LICENSE"),new URL("pele.LICENSE.txt",vendor));
}finally{rmSync(dir,{recursive:true,force:true})}
