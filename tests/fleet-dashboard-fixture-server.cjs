"use strict";
const http=require("node:http"),fs=require("node:fs"),path=require("node:path");
const {fixture,friction,metrics}=require("./fixtures/fleet-dashboard.cjs");
const base=path.resolve(__dirname,"../internal/dashboard/static");
const types={".html":"text/html; charset=utf-8",".js":"text/javascript; charset=utf-8",".css":"text/css; charset=utf-8",
  ".json":"application/json",".webmanifest":"application/manifest+json",".png":"image/png",".ico":"image/x-icon",".md":"text/plain"};
function startServer(){
  let mode="ready";
  const replacementAt=new Date().toISOString();
  const server=http.createServer((req,res)=>{
    const url=new URL(req.url,"http://127.0.0.1");
    res.setHeader("Cache-Control","no-store");
    res.setHeader("Content-Security-Policy","default-src 'self'; style-src 'self'; script-src 'self'; img-src 'self' data:; connect-src 'self'; manifest-src 'self'; worker-src 'self'; base-uri 'none'; frame-ancestors 'none'");
    function json(value){res.setHeader("Content-Type","application/json");res.end(JSON.stringify(value))}
    if(req.method!=="GET"){res.writeHead(405);res.end();return}
    if(url.pathname==="/api/gelt-fleet")return json({State:"disconnected"});
    if(url.pathname==="/api/gelt-health")return json({state:"disabled"});
    if(url.pathname==="/api/queue-view")return json(mode==="empty"?{state:"unset"}:{
      ...mode==="queue-alerts"?require("../frontend/fixtures/synthetic-extras.json")["/api/queue-view"]:{},
      schema:"fleet.runtime_queue_view.v1",generated_at:replacementAt,mode:"queue-only",
      merge_queue_halted:true,halt_reason:"RED_MAIN on Zkrausman/mission-control (abcdef0)",ready_unblocked_count:0,
      open_prs:[{repo:"Zkrausman/mission-control",pr:1234,ci_green:false,bot:"not_applicable",path_check:"no_linear_allowed_paths_contract"},
        {repo:"Zkrausman/Gelt",pr:12,ci_green:true,bot:"clean",path_check:"protected_path"}]
    });
    if(url.pathname==="/api/health")return json({status:"available"});
    if(url.pathname==="/api/view"){
      const view=fixture();
      if(mode!=="replacement")view.build={version:"v0.1.0-test",commit:"abcdef0123456789"};
      if(mode==="empty"){
        view.snapshot={synthetic:true,version:"1",generated_at:view.snapshot.generated_at,projects:[],evidence:[],reviews:[],tasks:[]};
        view.revision_evidence={};
      }
      if(mode==="partial"||mode==="unavailable"||mode==="paged"){
        view.snapshot={synthetic:true,version:"1",generated_at:view.snapshot.generated_at,projects:[],evidence:[],reviews:[],tasks:[]};
        view.revision_evidence={};
      }
      if(mode==="stale"){
        view.snapshot.generated_at="2026-12-08T23:48:46Z";
        for(const p of view.snapshot.projects)p.observed_at=view.snapshot.generated_at;
        view.last_good_at=view.last_attempt_at="2026-12-19T03:52:09Z";
        view.stale=true;
      }
      if(mode==="replacement"||mode==="failed-replacement"){
        view.snapshot.generated_at=replacementAt;
        view.last_good_at=view.last_attempt_at=replacementAt;
        if(mode==="failed-replacement"){
          view.refresh_state="failed";view.stale=true;
          view.last_attempt_at=new Date().toISOString();
        }
      }
      if(mode==="missing-time"){
        delete view.snapshot.generated_at;view.stale=true;
      }
      return json(view);
    }
    if(url.pathname==="/api/friction-reports")return json(friction(mode,url.searchParams.get("view")||"triage"));
    if(url.pathname==="/api/system-metrics")return json(mode==="empty"?{enabled:false,pressure:{},resources:{}}:metrics());
    if(url.pathname==="/api/knowledge-usage"||url.pathname==="/api/coordination")return json({state:"unavailable",reason:"Synthetic source unavailable"});
    const relative=url.pathname==="/"?"/index.html":url.pathname;
    let file;
    try{file=path.resolve(base,"."+decodeURIComponent(relative))}catch{res.writeHead(400);res.end();return}
    if(!file.startsWith(base+path.sep)||!fs.existsSync(file)||!fs.statSync(file).isFile()){
      res.writeHead(404);res.end();return;
    }
    res.setHeader("Content-Type",types[path.extname(file)]||"application/octet-stream");
    fs.createReadStream(file).pipe(res);
  });
  return new Promise(resolve=>server.listen(0,"127.0.0.1",()=>resolve({
    url:"http://127.0.0.1:"+server.address().port,setMode:value=>{mode=value},
    close:()=>new Promise(done=>server.close(done))
  })));
}
module.exports={startServer};
if(require.main===module)startServer().then(s=>process.stdout.write(s.url+"\n"));
