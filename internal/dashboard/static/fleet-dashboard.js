"use strict";
(function(){
  const M=MissionFleet, byId=id=>document.getElementById(id);
  const tabs=[...document.querySelectorAll("[data-tab]")];
  const pages=[...document.querySelectorAll("[data-dashboard-page]")];
  const names={merge:"Merge",pull:"Open PR",ci:"CI / test",review:"Review",task:"Task",decision:"Decision",milestone:"Milestone"};
  let friction=null,showAll=false,active="overview";
  const node=(tag,cls,text)=>{
    const n=document.createElement(tag);
    if(cls)n.className=cls;
    if(text!==undefined)n.textContent=String(text);
    return n;
  };
  const titleCase=s=>String(s||"unknown").replaceAll("_"," ").replace(/\b\w/g,c=>c.toUpperCase());
  const tone=(label,kind)=>node("span","fleet-chip tone-"+kind,label);
  const timeText=value=>M.time(value)===null?"Time unavailable":new Date(value).toLocaleString(undefined,{dateStyle:"medium",timeStyle:"short"});
  function timeNode(value,now) {
    const n=node(M.time(value)===null?"span":"time","source-time",M.relative(value,now));
    if(M.time(value)!==null){n.dateTime=value;n.title=timeText(value)}
    return n;
  }
  function activate(name,{focus=false,write=false}={}) {
    if(!pages.some(p=>p.id===name))return false;
    active=name;
    for(const page of pages)page.hidden=page.id!==name;
    for(const tab of tabs){
      const selected=tab.dataset.tab===name;
      tab.setAttribute("aria-selected",String(selected));tab.tabIndex=selected?0:-1;
      if(selected&&focus)tab.focus();
    }
    if(write&&location.hash!=="#"+name)history.pushState(null,"","#"+name);
    return true;
  }
  function openSection(id,write=false) {
    const target=byId(id);
    if(!target)return false;
    const page=target.matches("[data-dashboard-page]")?target:target.closest("[data-dashboard-page]");
    if(!page)return false;
    activate(page.id);
    const ancestors=[];
    for(let parent=target;parent&&parent!==page;parent=parent.parentElement)
      if(parent.tagName==="DETAILS")ancestors.push(parent);
    for(const detail of ancestors.reverse())detail.open=true;
    if(write&&location.hash!=="#"+id)history.pushState(null,"","#"+id);
    return true;
  }
  window.MissionDashboardNavigation={openSection};
  for(const [i,tab] of tabs.entries()){
    tab.addEventListener("click",()=>activate(tab.dataset.tab,{write:true}));
    tab.addEventListener("keydown",event=>{
      let next;
      if(event.key==="ArrowRight")next=(i+1)%tabs.length;
      else if(event.key==="ArrowLeft")next=(i+tabs.length-1)%tabs.length;
      else if(event.key==="Home")next=0;
      else if(event.key==="End")next=tabs.length-1;
      else return;
      event.preventDefault();activate(tabs[next].dataset.tab,{focus:true,write:true});
    });
  }
  function readHash(){
    const id=location.hash.slice(1);
    if(!id){activate("overview");return}
    if(byId(id)?.hidden&&MissionViews.panels.includes(id)){goToSection(id);return}
    if(openSection(id))requestAnimationFrame(()=>byId(id)?.scrollIntoView({block:"start"}));
  }
  window.addEventListener("popstate",readHash);
  window.addEventListener("hashchange",readHash);
  document.addEventListener("click",event=>{
    if(event.defaultPrevented||event.button!==0||event.metaKey||event.ctrlKey||event.shiftKey||event.altKey)return;
    const link=event.target.closest?.('a[href^="#"]');
    if(!link)return;
    const id=link.getAttribute("href").slice(1);
    if(id==="main-content"||!byId(id))return;
    if(openSection(id)){
      event.preventDefault();
      goToSection(id);
    }
  });
  readHash();
  function kpi(label,value,note,kind="neutral",id="") {
    const card=node("article","fleet-kpi");
    card.append(node("p","kpi-label",label));
    const number=node("strong","kpi-value tone-text-"+kind,value);
    const sub=node("p","kpi-note",note);
    if(id){number.id=id+"-value";sub.id=id+"-note"}
    card.append(number,sub);return card;
  }
  function knownWork(snapshot,now) {
    const rows=[...(snapshot.tasks||[]),...(snapshot.milestones||[])];
    const known=new Set(),activeProjects=new Set();
    for(const row of rows){
      if(!["open","in_progress","stalled","awaiting_owner","done"].includes(row.status))continue;
      if(M.age(row.updated_at||row.observed_at,now)!=="fresh")continue;
      known.add(row.project_id);
      if(row.status==="in_progress")activeProjects.add(row.project_id);
    }
    const total=(snapshot.projects||[]).length,unknown=total-known.size;
    return {value:known.size?String(activeProjects.size)+(unknown>0?"+":""):"Unavailable",
      note:known.size?"In-progress work · "+(unknown?unknown+" unclassified":"observed projects"):"No fresh work status supplied"};
  }
  function renderHealth() {
    if(!byId("health-pill")||!state.view)return;
    const health=M.health(state.view,lastPressureSample,Date.now());
    byId("health-pill").className="health-pill tone-"+health.tone;
    byId("snapshot-label").textContent=health.label;
    if(byId("health-value")){
      byId("health-value").textContent=health.value;
      byId("health-value").className="kpi-value tone-text-"+health.tone;
      byId("health-note").textContent=health.detail;
    }
  }
  function renderDataTime(now=Date.now()) {
    if(!state.view||!byId("snapshot-time"))return;
    const data=M.dataTime(state.view,now);
    for(const [id,at] of [["snapshot-time",data.generated],["sync-time",data.read]]){
      const target=byId(id);
      if(!target)continue;
      if(M.time(at)===null){
        target.textContent="unavailable";target.removeAttribute("datetime");target.removeAttribute("title");
      }else{
        target.textContent=timeText(at);target.dateTime=at;target.title=at;
      }
    }
    byId("data-freshness").textContent=data.age==="stale"?" · Stale":"";
    byId("read-label").textContent=data.readLabel;
  }
  function renderSummary() {
    const root=byId("fleet-kpis");
    if(!root||!state.view||!state.snapshot)return;
    const view=state.view,s=view.snapshot,now=Date.now();
    const age=M.snapshotAge(view,now);
    const work=age!=="fresh"?{value:age==="stale"?"Stale":"Unavailable",note:"Work observations need refresh"}:knownWork(s,now);
    const freshProjects=new Set((s.projects||[]).filter(p=>M.age(p.observed_at,now)==="fresh").map(p=>p.id));
    const pulls=Array.isArray(s.pull_requests)?s.pull_requests.filter(p=>freshProjects.has(p.project_id)):[];
    const observed=pulls.some(p=>["open","merged","closed"].includes(p.status));
    const openCount=pulls.filter(p=>p.status==="open").length;
    // The snapshot has bounded PR observations and no exhaustive coverage marker.
    const open=age!=="fresh"?(age==="stale"?"Stale":"Unavailable"):openCount?openCount+"+":observed?"Incomplete":"Unavailable";
    const datedMerges=Array.isArray(pulls)?pulls.filter(p=>p.status==="merged"&&M.time(p.merged_at)!==null):[];
    const today=new Date(now).toISOString().slice(0,10);
    const todayCount=datedMerges.filter(p=>new Date(p.merged_at).toISOString().slice(0,10)===today).length;
    const undatedMerges=Array.isArray(pulls)&&pulls.some(p=>p.status==="merged"&&M.time(p.merged_at)===null);
    const mergeNote=datedMerges.length?todayCount+(undatedMerges?"+":"")+" merged today · UTC":"Merge dates unavailable";
    const attention=M.attentionSummary(view,friction,acknowledged,now,MissionAttention);
    const health=M.health(view,lastPressureSample,now);
    root.replaceChildren(
      kpi("Active Services",work.value,work.note),
      kpi("Open PRs",open,age!=="fresh"?"PR observations need refresh":observed?"Observed · "+mergeNote:mergeNote),
      kpi("Needs Attention",attention.value,attention.note,attention.count?"warn":"neutral"),
      kpi("System Health",health.value,health.detail,health.tone,"health")
    );
    const badge=byId("inbox-badge");
    badge.hidden=attention.count===0;
    badge.textContent=attention.count?String(attention.count)+(attention.complete?"":"+"):"";
    byId("inbox-count-note").textContent=attention.note+(attention.complete?"":" · Coverage incomplete");
    byId("tab-inbox").setAttribute("aria-label","Inbox"+(attention.count?", "+attention.value+" observed items":", "+attention.value));
    renderBriefs(attention,now);
    renderHealth();
  }
  function serviceCard(name,project,view,now) {
    const card=node("article","service-card");
    if(project)card.dataset.project=project.id;
    const top=node("div","service-card-top"),identity=node("div","service-identity");
    identity.append(node("span","service-mark",name.slice(0,1)),node("h4","service-name",name));
    top.append(identity);
    const age=M.snapshotAge(view,now);
    const work=age==="stale"?{label:"Stale snapshot",tone:"warn"}:age==="unknown"?{label:"Status unavailable",tone:"neutral"}:project?M.work(view.snapshot,project.id,now):{label:"Status unavailable",tone:"neutral"};
    top.append(tone(work.label,work.tone));card.append(top);
    const meta=node("p","service-meta");
    meta.append(node("span","","Observed "),timeNode(project?.observed_at,now));
    card.append(meta,node("p","service-description",project?.description||"No service summary supplied."));
    const prList=node("div","service-prs");
    const prAge=M.age(project?.observed_at,now);
    const rows=project&&age==="fresh"&&prAge==="fresh"?M.pulls(view.snapshot,project.id):[];
    // A review with a verified GitHub pull URL is useful evidence, but its
    // review status does not establish whether the pull request is open.
    const fallback=project&&age==="fresh"&&prAge==="fresh"&&!rows.length?(view.snapshot.reviews||[])
      .filter(r=>r.project_id===project.id&&M.githubPull(r.provenance?.reference))
      .map(r=>({key:r.id,title:r.title,status:"review",at:r.observed_at,url:M.githubPull(r.provenance.reference)}))
      .sort(M.newest):[];
    const shown=(rows.length?rows:fallback).slice(0,3);
    if(!shown.length)prList.append(node("p","service-empty",age==="stale"||prAge==="stale"?"PR observations stale":"PR observations unavailable"));
    for(const pr of shown){
      const row=node("div","service-pr");
      const label=pr.status==="review"?"Review":titleCase(pr.status);
      row.append(node("span","pr-state",label));
      const title=node(pr.url?"a":"span","pr-title",pr.title||"Untitled PR");
      if(pr.url){title.href=pr.url;title.target="_blank";title.rel="noopener noreferrer"}
      title.title=pr.title||"Untitled PR";row.append(title);prList.append(row);
    }
    card.append(prList);
    const ci=age==="stale"?{label:"Stale",tone:"warn",detail:"Snapshot is stale"}:age==="unknown"?{label:"Unavailable",tone:"neutral",detail:"Snapshot age unavailable"}:project?M.ci(view.snapshot,view.revision_evidence,project.id,now):{label:"Unavailable",tone:"neutral",detail:"No service observation"};
    const foot=node("div","service-footer");
    const signal=node("span","ci-signal tone-text-"+ci.tone,"CI · "+ci.label);
    signal.title=ci.detail;foot.append(signal);
    if(project&&name!=="PaperDesk"){
      const inspect=node("button","record-link","Records →");
      inspect.type="button";inspect.setAttribute("aria-label","Inspect "+name+" records");
      inspect.addEventListener("click",()=>selectProject(project.id));foot.append(inspect);
    }
    card.append(foot);return card;
  }
  function renderServices() {
    if(!state.view||!byId("service-cards"))return;
    const view=state.view,now=Date.now(),pinned=M.pinned(view.snapshot.projects||[]);
    byId("service-cards").replaceChildren(...pinned.cards.map(c=>serviceCard(c.name,c.project,view,now)));
    byId("other-services").hidden=!pinned.other.length;
    byId("other-service-cards").replaceChildren(...pinned.other.map(p=>serviceCard(p.name,p,view,now)));
  }
  function renderBriefs(attention,now) {
    const root=byId("overview-attention"),merges=byId("overview-merges");
    if(!root||!merges)return;
    root.replaceChildren();merges.replaceChildren();
    if(attention.count)root.append(node("p","brief-lead",attention.value+" observed items"));
    else root.append(node("p","brief-lead",attention.value==="0"?"No observed items":attention.value));
    const labels=[...(attention.blockers?.queue||[]).map(r=>r.title),...(attention.blockers?.decisions||[]).map(r=>r.title)];
    for(const label of labels.slice(0,2))root.append(node("p","brief-line",label));
    const merged=(state.snapshot.pull_requests||[]).filter(p=>p.status==="merged"&&M.time(p.merged_at)!==null)
      .map(p=>({key:p.id,title:p.title,at:p.merged_at})).sort(M.newest).slice(0,5);
    if(!merged.length)merges.append(node("p","brief-line","Merge observations unavailable"));
    for(const p of merged){
      const line=node("div","merge-line");line.append(node("span","brief-line",p.title),timeNode(p.at,now));merges.append(line);
    }
  }
  function renderActivity() {
    if(!state.view||!byId("activity-events"))return;
    const root=byId("activity-events"),filter=byId("activity-filter").value,now=Date.now();
    const model=M.activity(state.snapshot,state.view.revision_evidence);
    const rows=model.dated.filter(r=>!filter||r.type===filter),projects=new Map((state.snapshot.projects||[]).map(p=>[p.id,p.name]));
    root.replaceChildren();
    if(!rows.length)root.append(node("li","activity-empty","No dated observations match this filter."));
    for(const event of (showAll?rows:rows.slice(0,15))){
      const row=node("li","activity-row"),meta=node("div","activity-meta"),body=node("div","activity-body");
      meta.append(node("span","activity-kind",names[event.type]),timeNode(event.at,now));
      body.append(node("strong","",event.title),node("span","activity-project",projects.get(event.project)||"Project unavailable"));
      const status=event.type==="ci"&&event.relation!=="current"?"Evidence "+event.relation:titleCase(event.status);
      row.append(meta,body,node("span","activity-status",status));root.append(row);
    }
    const undated=byId("activity-undated");
    undated.textContent=model.undated?model.undated+" undated observations are excluded from this timeline.":"";undated.hidden=!model.undated;
    const toggle=byId("activity-show-all");toggle.hidden=rows.length<=15;
    toggle.textContent=showAll?"Show latest 15":"Show all "+rows.length;
    toggle.setAttribute("aria-expanded",String(showAll));
  }
  byId("activity-filter").addEventListener("change",()=>{showAll=false;renderActivity()});
  byId("activity-show-all").addEventListener("click",()=>{showAll=!showAll;renderActivity()});
  window.addEventListener("mission-view-rendered",()=>{renderSummary();renderServices();renderActivity()});
  window.addEventListener("mission-attention-changed",renderSummary);
  window.addEventListener("mission-pressure-updated",renderHealth);
  window.addEventListener("mission-friction-summary",event=>{friction=event.detail;renderSummary()});
  // Recalculate ages without replacing focused controls or closing disclosures.
  setInterval(()=>{
    if(!state.view||!byId("fleet-kpis"))return;
    const now=Date.now(),view=state.view,age=M.snapshotAge(view,now);
    renderDataTime(now);
    for(const t of document.querySelectorAll("time.source-time"))t.textContent=M.relative(t.dateTime,now);
    for(const card of document.querySelectorAll(".service-card[data-project]")){
      const work=age==="stale"?{label:"Stale snapshot",tone:"warn"}:age==="unknown"?{label:"Status unavailable",tone:"neutral"}:M.work(view.snapshot,card.dataset.project,now);
      const ci=age==="stale"?{label:"Stale",tone:"warn",detail:"Snapshot is stale"}:age==="unknown"?{label:"Unavailable",tone:"neutral",detail:"Snapshot age unavailable"}:M.ci(view.snapshot,view.revision_evidence,card.dataset.project,now);
      const chip=card.querySelector(".fleet-chip"),signal=card.querySelector(".ci-signal");
      chip.className="fleet-chip tone-"+work.tone;chip.textContent=work.label;
      signal.className="ci-signal tone-text-"+ci.tone;signal.textContent="CI · "+ci.label;signal.title=ci.detail;
    }
    renderSummary();
  },60000);
  if(state.snapshot){renderSummary();renderServices();renderActivity()}
  // Reading the file never changes its generation time.
  window.addEventListener("mission-view-rendered",()=>{
    renderDataTime();
  });
})();
