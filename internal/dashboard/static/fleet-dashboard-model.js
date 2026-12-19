"use strict";
(function(root){
  const SERVICES = ["Gelt", "Brain", "Mission Control", "PaperDesk"];
  const DAY = 24 * 60 * 60 * 1000;
  const time = value => typeof value === "string" && Number.isFinite(Date.parse(value)) ? Date.parse(value) : null;
  function age(value, now) {
    const at=time(value);
    if(at===null || at>now+5000)return "unknown";
    return now-at>DAY?"stale":"fresh";
  }
  function relative(value, now) {
    const at=time(value);
    if(at===null || at>now+5000)return "Age unavailable";
    const minutes=Math.max(0,Math.floor((now-at)/60000));
    if(minutes<1)return "Just now";
    if(minutes<60)return minutes+"m ago";
    if(minutes<1440)return Math.floor(minutes/60)+"h ago";
    return Math.floor(minutes/1440)+"d ago";
  }
  function snapshotAge(view,now) {
    const observed=age(view?.snapshot?.generated_at,now);
    if(observed==="unknown")return "unknown";
    return view?.stale||observed==="stale"?"stale":"fresh";
  }
  function dataTime(view,now) {
    const generated=view?.snapshot?.generated_at;
    const observed=age(generated,now);
    const failed=view?.refresh_state==="failed";
    return {generated:observed==="unknown"?null:generated,age:observed,
      read:failed?view?.last_attempt_at:view?.last_good_at,readLabel:failed?"Read failed":"Last read"};
  }
  const normalName = value => String(value||"").split("/").at(-1).toLowerCase().replace(/[^a-z0-9]/g,"");
  function pinned(projects) {
    const used=new Set(), cards=SERVICES.map(name=>{
      const project=projects.find(p=>normalName(p.name)===normalName(name)&&!used.has(p.id));
      if(project)used.add(project.id);
      return {name,project:project||null};
    });
    return {cards,other:projects.filter(p=>!used.has(p.id))};
  }
  function githubPull(reference) {
    return typeof reference==="string" && /^https:\/\/github\.com\/[A-Za-z0-9][A-Za-z0-9-]{0,38}\/[A-Za-z0-9][A-Za-z0-9._-]{0,99}\/pull\/[1-9][0-9]{0,8}$/.test(reference) ? reference : "";
  }
  function newest(a,b) {
    return (time(b.at)??-Infinity)-(time(a.at)??-Infinity) || String(a.key).localeCompare(String(b.key));
  }
  function pulls(snapshot, projectId) {
    const explicit=(snapshot.pull_requests||[]).filter(p=>!projectId||p.project_id===projectId)
      .filter(p=>p.status==="open"||p.status==="merged")
      .map(p=>({key:p.id,project:p.project_id,title:p.title,status:p.status,at:p.status==="merged"?p.merged_at:p.opened_at,url:githubPull(p.provenance?.reference)}));
    return explicit.sort((a,b)=>Number(b.status==="open")-Number(a.status==="open")||newest(a,b));
  }
  function ci(snapshot, revision, projectId, now) {
    const project=(snapshot.projects||[]).find(p=>p.id===projectId);
    const headAge=age(project?.observed_at,now);
    if(headAge==="stale")return {label:"Stale",tone:"warn",detail:"Project head observation is stale"};
    if(headAge!=="fresh"||!project?.head_sha)return {label:"Unavailable",tone:"neutral",detail:"Fresh project head unavailable"};
    const records=(snapshot.evidence||[]).filter(e=>e.project_id===projectId&&e.kind==="ci"&&revision?.[e.id]?.relation==="current");
    const unknown=(snapshot.evidence||[]).some(e=>e.project_id===projectId&&e.kind==="ci"&&revision?.[e.id]?.relation!=="current"&&revision?.[e.id]?.relation!=="historical");
    const latest=new Map(),unorderable=new Set();
    for(const record of records) {
      const key=record.name;
      // An undated or invalid exact-head run could be newer than a dated
      // result for the same workflow. Its order cannot be inferred.
      if(age(record.observed_at,now)==="unknown"){unorderable.add(key);continue}
      const old=latest.get(key);
      if(!old || (time(record.observed_at)??-Infinity)>(time(old.observed_at)??-Infinity) ||
        (time(record.observed_at)===time(old.observed_at)&&String(record.id).localeCompare(String(old.id))>0))latest.set(key,record);
    }
    const rows=[...latest.values()].filter(r=>!unorderable.has(r.name));
    if(!records.length)return {label:"Unavailable",tone:"neutral",detail:"No exact-head CI observations"};
    const fresh=rows.filter(r=>age(r.observed_at,now)==="fresh");
    const status=r=>revision[r.id]?.current_status||"unknown";
    if(fresh.some(r=>status(r)==="failed"))return {label:"Failing",tone:"bad",detail:"Fresh exact-head failure"};
    if(unorderable.size)return {label:"Incomplete",tone:"neutral",detail:"Exact-head CI runs cannot be ordered reliably"};
    if(fresh.some(r=>["running","pending"].includes(status(r))))return {label:"Running",tone:"info",detail:"Fresh exact-head CI in progress"};
    if(!unknown&&fresh.length===rows.length&&rows.every(r=>status(r)==="passed"))return {label:"Passing",tone:"good",detail:"Fresh exact-head CI passed"};
    if(rows.every(r=>age(r.observed_at,now)==="stale"))return {label:"Stale",tone:"warn",detail:"Exact-head CI observations are stale"};
    return {label:"Incomplete",tone:"neutral",detail:"Exact-head CI evidence is incomplete"};
  }
  function work(snapshot,projectId,now) {
    const supplied=[...(snapshot.tasks||[]),...(snapshot.milestones||[])].filter(r=>r.project_id===projectId);
    const rows=supplied.filter(r=>age(r.updated_at||r.observed_at,now)==="fresh");
    if(!rows.length&&supplied.some(r=>age(r.updated_at||r.observed_at,now)==="stale"))return {label:"Stale work",tone:"warn"};
    if(rows.some(r=>r.status==="stalled"||r.status==="awaiting_owner"))return {label:"Blocked",tone:"warn"};
    if(rows.some(r=>r.status==="in_progress"))return {label:"In progress",tone:"info"};
    if(rows.some(r=>r.status==="open"))return {label:"Open work",tone:"neutral"};
    if(rows.length&&rows.every(r=>r.status==="done"))return {label:"Work completed",tone:"neutral"};
    return {label:"Status unavailable",tone:"neutral"};
  }
  function friction(summary) {
    if(!summary||summary.state==="unavailable")return {label:"Unavailable",tone:"neutral",count:null,complete:false};
    const n=Number.isSafeInteger(summary.count)&&summary.count>=0?summary.count:null;
    if(n===null)return {label:"Unavailable",tone:"neutral",count:null,complete:false};
    const complete=summary.state!=="partial"&&!summary.hasMore&&summary.complete===true;
    if(n===0&&!complete)return {label:"Incomplete",tone:"neutral",count:null,complete:false};
    return {label:String(n)+(complete?"":"+"),tone:"neutral",count:n,complete};
  }
  function blockers(snapshot,revision,acknowledged,now,attention) {
    const ack=new Set(acknowledged||[]);
    const queue=attention.derive(snapshot,revision,now).filter(r=>r.reason!=="stale"&&!ack.has(r.key));
    const decisions=(snapshot.decisions||[]).filter(r=>r.status==="pending");
    return {queue,decisions,count:queue.length+decisions.length};
  }
  function attentionSummary(view,summary,acknowledged,now,attention) {
    if(!view?.snapshot)return {value:"Unavailable",note:"Snapshot unavailable",count:0,complete:false};
    const b=blockers(view.snapshot,view.revision_evidence,acknowledged,now,attention);
    const f=friction(summary),count=b.count+(f.count??0);
    // Snapshot observations have no exhaustive blocker coverage. A complete
    // friction page alone cannot establish a cross-source total.
    const value=count>0?String(count)+"+":f.label==="Unavailable"?"Unavailable":"Incomplete";
    const fNote=f.count===null?f.label+" friction":f.label+" returned friction";
    return {value,note:fNote+" · "+b.count+" observed blockers",count,complete:false,blockers:b};
  }
  function health(view,sample,now) {
    if(!view)return {label:"Health unknown",value:"Unknown",tone:"neutral",detail:"Snapshot unavailable"};
    if(view.refresh_state==="failed")return {label:"Refresh failed",value:"Refresh failed",tone:"bad",detail:"Last refresh failed"};
    if(snapshotAge(view,now)==="unknown")return {label:"Health unknown",value:"Unknown",tone:"neutral",detail:"Snapshot age unavailable"};
    if(snapshotAge(view,now)==="stale")return {label:"Stale data",value:"Stale",tone:"warn",detail:"Snapshot is stale"};
    const observed=time(sample?.observed_at);
    if(!sample?.enabled||observed===null||observed>now+5000||now-observed>15000)
      return {label:"Health unknown",value:"Unknown",tone:"neutral",detail:"Fresh local pressure unavailable"};
    const state=sample.resources?.headroom?.state;
    if(state==="critical")return {label:"Resource critical",value:"Critical",tone:"bad",detail:"Fresh local headroom warning"};
    if(state==="caution")return {label:"Resource caution",value:"Caution",tone:"warn",detail:"Fresh local headroom warning"};
    if(state==="observed_headroom")return {label:"Headroom normal",value:"Normal",tone:"good",detail:"No measured headroom warning"};
    return {label:"Health unknown",value:"Unknown",tone:"neutral",detail:"Local pressure evidence incomplete"};
  }
  function activity(snapshot,revision) {
    const events=[];
    const add=(type,key,project,title,status,at,relation="")=>events.push({type,key,project,title,status,at,relation});
    for(const p of snapshot.pull_requests||[])if(p.status==="open"||p.status==="merged")
      add(p.status==="merged"?"merge":"pull",p.id,p.project_id,p.title,p.status,p.status==="merged"?p.merged_at:p.opened_at);
    for(const r of snapshot.evidence||[])add("ci",r.id,r.project_id,r.name,revision?.[r.id]?.current_status||"unknown",r.observed_at,revision?.[r.id]?.relation||"unknown");
    for(const r of snapshot.reviews||[])add("review",r.id,r.project_id,r.title,r.status,r.observed_at);
    for(const r of snapshot.decisions||[])add("decision",r.id,r.project_id,r.title,r.status,r.observed_at);
    for(const [type,rows] of [["task",snapshot.tasks||[]],["milestone",snapshot.milestones||[]]]) {
      for(const r of rows) {
        if(r.history?.length)r.history.forEach((h,i)=>add(type,r.id+":"+i,r.project_id,r.title,h.status,h.timestamp));
        else add(type,r.id,r.project_id,r.title,r.status,r.updated_at||r.observed_at);
      }
    }
    const dated=events.filter(e=>time(e.at)!==null).sort(newest);
    return {dated,undated:events.length-dated.length};
  }
  const api={SERVICES,DAY,time,age,relative,snapshotAge,dataTime,pinned,githubPull,pulls,ci,work,friction,blockers,attentionSummary,health,activity,newest};
  if(typeof module==="object"&&module.exports)module.exports=api;else root.MissionFleet=api;
})(globalThis);
