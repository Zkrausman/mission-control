"use strict";

const STALE_AFTER_MS = 24 * 60 * 60 * 1000;
const state = { animation: null, view: null, snapshot: null, query: "", project: "", status: "" };
let dashboardEpoch=0,dashboardLocked=false;
const connection=MissionConnectivity.create();

const dateFormatter = new Intl.DateTimeFormat(undefined, {dateStyle:"medium",timeStyle:"short"});
const $ = (id) => document.getElementById(id);
const escapeText = (value) => String(value ?? "");
const titleCase = (value) => escapeText(value).replaceAll("_", " ").replace(/\b\w/g, (c) => c.toUpperCase());

function el(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = escapeText(text);
  return node;
}

function cell(row, content, className) {
  const td = el("td", className);
  if (content instanceof Node) td.append(content);
  else td.textContent = escapeText(content);
  row.append(td);
  return td;
}

function freshness(timestamp) {
  if (!timestamp) return { label: "Unknown", className: "unknown" };
  const age = Date.now() - Date.parse(timestamp);
  if (!Number.isFinite(age)) return { label: "Unknown", className: "unknown" };
  if (age > STALE_AFTER_MS) return { label: "Stale", className: "stale" };
  return { label: "Fresh", className: "fresh" };
}

function statusClass(status) {
  if(status==="stale")return "status-stale";
  if (["passed", "approved", "done", "completed"].includes(status)) return "status-good";
  if (["failed", "changes_requested", "stalled", "declined"].includes(status)) return "status-bad";
  if (["awaiting_owner", "pending"].includes(status)) return "status-warn";
  if (["running", "in_progress"].includes(status)) return "status-info";
  return "status-neutral";
}

function statusPill(status) {
  return el("span", `status-pill ${statusClass(status)}`, titleCase(status || "unknown"));
}

function dateLabel(value) {
  if (!value) return "Unknown";
  const date = new Date(value);
  if (Number.isNaN(date.valueOf())) return "Unknown";
  return dateFormatter.format(date);
}

function projectMap() {
  return new Map((state.snapshot.projects || []).map((project) => [project.id, project]));
}

function fillProjectFilter(projects) {
  const select = $("project-filter");
  select.length = 1;
  for (const project of projects) {
    const option = el("option", "", project.name);
    option.value = project.id;
    select.append(option);
  }
}

function fillStatusFilter(snapshot) {
  const values = new Set();
  for (const list of [snapshot.evidence || [], snapshot.reviews || [], snapshot.tasks || [], snapshot.milestones || [], snapshot.decisions || []]) {
    for (const item of list) values.add(list === snapshot.evidence ? (state.view.revision_evidence[item.id]?.current_status || "unknown") : (item.status || "unknown"));
  }
  const select = $("status-filter");
  select.length = 1;
  [...values].sort().forEach((value) => {
    const option = el("option", "", titleCase(value));
    option.value = value;
    select.append(option);
  });
}

function selectProject(id) {
  state.project = id;
  $("project-filter").value = id;
  renderFiltered();
  $("drill-heading").setAttribute("tabindex", "-1");
  $("drill-heading").focus({preventScroll:true});
  $("drilldown").scrollIntoView({block:"start",behavior:"instant"});
}

function projectButton(project) {
  const button=el("button","project-select",project.name);
  button.type="button";
  button.addEventListener("click",()=>selectProject(project.id));
  return button;
}

function summarise(project) {
  const records=(state.snapshot.evidence||[]).filter(e=>e.project_id===project.id);
  const counts={passed:0,failed:0,running:0,pending:0,skipped:0,neutral:0,cancelled:0,unknown:0};
  for(const record of records) counts[state.view.revision_evidence[record.id]?.current_status||"unknown"]++;
  const reviews=(state.snapshot.reviews||[]).filter(r=>r.project_id===project.id);
  const tasks=(state.snapshot.tasks||[]).filter(t=>t.project_id===project.id);
  const blocked=[...tasks,...(state.snapshot.milestones||[]).filter(m=>m.project_id===project.id)].filter(t=>["stalled","awaiting_owner"].includes(t.status)).length;
  const changes=reviews.filter(r=>r.status==="changes_requested").length;
  return {records,counts,reviews,tasks,blocked,changes,attention:counts.failed+changes+blocked};
}

function matrixCell(row,count,tone,provided) {
  cell(row,el("span","matrix-count "+(count?tone:"zero"),provided?String(count):"—"));
}

function mobileTitleMayClamp(value) {
  const text=String(value||"");
  const width=[...text].reduce((sum,char)=>sum+(char.codePointAt(0)>0x2ff?2:1),0);
  return width>35;
}

function mobileCard(title, status) {
  const card=el("article","mobile-record-card");
  const heading=el("div","mobile-record-heading");
  const expandable=mobileTitleMayClamp(title);
  const titleNode=el("h3","mobile-record-title"+(expandable?" mobile-title-clamped":""),title);
  heading.append(titleNode);
  if(status)heading.append(statusPill(status));
  card.append(heading);
  if(expandable)card.append(mobileDisclosure("title",title,"Show full title"));
  return card;
}

function mobileField(card,label,value,className="") {
  if(value===undefined||value===null||value==="")return;
  const field=el("p","mobile-record-field");
  field.append(el("span","mobile-record-label",label),el("span",className,value));
  card.append(field);
}

function mobileDisclosure(label,value,preview) {
  if(!value)return null;
  const details=el("details","mobile-disclosure");
  details.append(el("summary","",preview||("Show full "+label.toLowerCase())));
  details.append(el("p","mobile-full-value",value));
  return details;
}

function mobileEmpty(root,title,detail) {
  root.replaceChildren(emptyState(title,detail));
}

function renderMatrix(projects) {
  const root=$("matrix-rows"),cards=$("matrix-cards");root.replaceChildren();cards.replaceChildren();
  if(!projects.size){root.append(emptyRow(7,"No project evidence supplied","Import an explicit snapshot to begin."));return mobileEmpty(cards,"No project evidence supplied","Import an explicit snapshot to begin.")}
  for(const project of projects.values()) {
    const data=summarise(project);
    const row=el("tr");const name=el("div","matrix-project");
    name.append(projectButton(project),el("div","sha",project.head_sha?project.head_sha.slice(0,12):"HEAD UNKNOWN"));
    cell(row,name);
    const c=data.counts, has=data.records.length>0;
    matrixCell(row,c.passed,"good",has);matrixCell(row,c.failed,"bad",has);
    matrixCell(row,c.running+c.pending,"warn",has);matrixCell(row,c.skipped+c.neutral,"neutral",has);
    matrixCell(row,c.unknown+c.cancelled,"neutral",has);matrixCell(row,data.attention,"bad",true);
    root.append(row);
    const card=mobileCard(project.name);
    const head=project.head_sha||"";
    mobileField(card,"Head",head?head.slice(0,12)+(head.length>12?"…":"") : "Unknown", "sha");
    if(head&&head.length>12)card.append(mobileDisclosure("commit SHA",head,"Show full commit SHA"));
    const counts=el("div","mobile-count-pills");
    for(const [label,count,tone] of [["Pass",c.passed,"good"],["Fail",c.failed,"bad"],["Pending / run",c.running+c.pending,"warn"],["Skip / neutral",c.skipped+c.neutral,"neutral"],["Other / unknown",c.unknown+c.cancelled,"neutral"],["Blockers",data.attention,"bad"]]){
      const pill=el("span","mobile-count-pill "+tone);
      pill.append(el("span","",label),el("strong","",label==="Blockers"||has?String(count):"—"));counts.append(pill);
    }
    card.append(counts);cards.append(card);
  }
}

const browserStorage=(()=>{try{return window.localStorage}catch{return null}})();
const ACK_KEY="mission-control.attention.v2",LEGACY_ACK_KEY="mission-control.attention.v1";
let acknowledgementStorage=true,ackWriteToken=0,ackHydrated=false,legacyPrivacyWarning=false,preferenceGeneration=0;
let acknowledged=[],storedFingerprints=[];
const acknowledgementMigration=(async()=>{
 const legacy=MissionViews.consumeLegacy(browserStorage,LEGACY_ACK_KEY,MissionAttention.normalise);
 if(!legacy.available)acknowledgementStorage=false;
 if(!legacy.cleared)legacyPrivacyWarning=true;
 try {
  storedFingerprints=MissionAttention.normaliseFingerprints(JSON.parse(browserStorage.getItem(ACK_KEY)||"[]"));
  if(legacy.value.length){
   const hashes=await Promise.all(legacy.value.map(MissionAttention.fingerprint));
   storedFingerprints=MissionAttention.normaliseFingerprints([...storedFingerprints,...hashes]);
   MissionAttention.storeFingerprints(browserStorage,ACK_KEY,storedFingerprints);
  }
 }catch{acknowledgementStorage=false}
})();
async function hydrateAcknowledgements(view,epoch){
  if(ackHydrated)return true;
  await acknowledgementMigration;
  if(epoch!==dashboardEpoch)return false;
  try{
    const queue=MissionAttention.derive(view.snapshot,view.revision_evidence,Date.now());
    const stored=new Set(storedFingerprints);
    const hashes=await Promise.all(queue.map(item=>MissionAttention.fingerprint(item.key)));
    if(epoch!==dashboardEpoch)return false;
    acknowledged=MissionAttention.normalise(queue.filter((item,i)=>stored.has(hashes[i])).map(item=>item.key));
  }catch{acknowledgementStorage=false}
  if(epoch!==dashboardEpoch)return false;
  ackHydrated=true;return true;
}
async function persistAcknowledgements() {
  const token=++ackWriteToken,keys=[...acknowledged];
  try {
    const hashes=MissionAttention.normaliseFingerprints(await Promise.all(keys.map(MissionAttention.fingerprint)));
    if(token!==ackWriteToken)return;
    MissionAttention.storeFingerprints(browserStorage,ACK_KEY,hashes);
    browserStorage.removeItem(LEGACY_ACK_KEY);
    storedFingerprints=hashes;
  } catch { acknowledgementStorage=false; }
}
function updateAcknowledgement(key,wasAcknowledged) {
  acknowledged=wasAcknowledged?MissionAttention.restore(acknowledged,key):MissionAttention.acknowledge(acknowledged,key);
  persistAcknowledgements();
  renderAttention(projectMap());
  $("attention-reason").focus();
}

function renderAttention(projects) {
  const list=$("attention-list");list.replaceChildren();
  const selected=$("attention-project").value;
  $("attention-project").length=1;
  for(const project of projects.values()){
    const option=el("option","",project.name);option.value=project.id;$("attention-project").append(option);
  }
  $("attention-project").value=projects.has(selected)?selected:"";
  const queue=MissionAttention.derive(state.snapshot,state.view.revision_evidence,Date.now());
  $("owner-asks-link").textContent=(state.snapshot.decisions||[]).filter(d=>d.status==="pending").length+" pending owner decision observations →";
  const ack=new Set(acknowledged);
  const unacknowledged=queue.filter(i=>!ack.has(i.key)).length;
  $("attention-count").textContent=String(unacknowledged);
  const reason=$("attention-reason").value,project=$("attention-project").value,show=$("attention-show-ack").checked;
  const visible=queue.filter(item=>(!reason||item.reason===reason)&&(!project||item.project===project)&&(show||!ack.has(item.key)));
  $("attention-info").textContent=`${unacknowledged} unacknowledged of ${queue.length} issues · ${visible.length} matching${acknowledgementStorage?" · Local browser only":" · Session only (storage unavailable)"}`;
  if(!visible.length)return list.append(emptyState("No matching inbox items","Acknowledging an item does not resolve its underlying status."));
  for(const item of visible.slice(0,20)){
    const card=el("article","attention-item");
    const body=el("div","attention-body");
    const open=el("button","project-select",item.title);open.type="button";open.addEventListener("click",()=>selectProject(item.project));
    body.append(open,el("small","",(projects.get(item.project)?.name||"Unknown")+" · "+dateLabel(item.at)));
    if(item.provenance)body.append(provenance(item.provenance));
    const was=ack.has(item.key);
    const button=el("button","inbox-ack",was?"Restore":"Acknowledge");button.type="button";button.setAttribute("aria-label",(was?"Restore ":"Acknowledge ")+item.title+" · "+item.reason);
    button.addEventListener("click",()=>updateAcknowledgement(item.key,was));
    card.append(statusPill(item.status),body,button);list.append(card);
  }
  if(visible.length>20)list.append(el("p","section-note",`Showing 20 of ${visible.length} matches. Refine the reason or project filter to see more.`));
}

function renderTimeline(projects) {
  const root=$("timeline");root.replaceChildren();
  const events=[];
  for(const record of state.snapshot.evidence||[]) if(record.observed_at) events.push({project:record.project_id,title:record.name,status:state.view.revision_evidence[record.id]?.current_status||"unknown",at:record.observed_at,kind:state.view.revision_evidence[record.id]?.relation==="historical"?"Historical CI / test ("+titleCase(record.status)+")":"CI / test"});
  for(const record of state.snapshot.reviews||[]) if(record.observed_at) events.push({project:record.project_id,title:record.title,status:record.status,at:record.observed_at,kind:"Review"});
  for(const task of state.snapshot.tasks||[]) {
    for(const event of task.history||[]) events.push({project:task.project_id,title:task.title,status:event.status,at:event.timestamp,kind:"Task history"});
    if(!task.history?.length&&task.updated_at) events.push({project:task.project_id,title:task.title,status:task.status,at:task.updated_at,kind:"Task status"});
  }
  for(const m of state.snapshot.milestones||[]){
    for(const event of m.history||[])events.push({project:m.project_id,title:m.title,status:event.status,at:event.timestamp,kind:"Milestone history"});
    if(!m.history?.length&&m.observed_at)events.push({project:m.project_id,title:m.title,status:m.status,at:m.observed_at,kind:"Milestone observation"});
  }
  for(const event of events)event.epoch=Date.parse(event.at);
  events.sort((a,b)=>b.epoch-a.epoch);
  for(const event of events.slice(0,5)) {
    const row=el("li"); const text=el("div","timeline-body");
    text.append(el("strong","",event.title),el("small","",`${projects.get(event.project)?.name||"Unknown"} · ${event.kind} · ${dateLabel(event.at)}`));
    row.append(el("span","timeline-dot"),text,statusPill(event.status));root.append(row);
  }
  if(!events.length) root.append(el("li","section-note","No observation timestamps supplied."));
}

function renderDrilldown(projects) {
  const root=$("drill-content");root.replaceChildren();
  const selected=projects.get(state.project);
  const project=selected||projects.values().next().value;
  $("drill-prompt").textContent=project?(selected?"Selected: ":"Preview: ")+project.name+" · "+(project.head_sha||"head unknown"):"No projects supplied.";
  if(!project)return;
  const observed=freshness(project.observed_at);
  root.append(el("p",`freshness ${observed.className}`,`Head observation · ${observed.label} · ${dateLabel(project.observed_at)}`),provenance(project.provenance));
  const data=summarise(project);
  const rows=[...data.records.map(r=>({title:r.name,status:state.view.revision_evidence[r.id]?.current_status||"unknown",at:r.observed_at,provenance:r.provenance,detail:state.view.revision_evidence[r.id]?.relation})),
    ...data.reviews.map(r=>({title:r.title,status:r.status,at:r.observed_at,provenance:r.provenance,detail:"review"})),
    ...data.tasks.map(r=>({title:r.title,status:r.status,at:r.updated_at,provenance:r.provenance,detail:"task"}))];
  for(const record of rows.slice(0,4)) {
    const item=el("div","drill-item");
    const head=el("div","drill-row");head.append(el("strong","",record.title),statusPill(record.status));item.append(head);
    const fresh=freshness(record.at);item.append(el("p",`freshness ${fresh.className}`,record.detail+" · "+fresh.label+" · "+dateLabel(record.at)));
    item.append(provenance(record.provenance));root.append(item);
  }
  if(rows.length>4)root.append(el("p","section-note",`Showing 4 of ${rows.length} records. Full filtered tables below.`));
  if(!rows.length) root.append(emptyState("No records supplied","Project head alone is not evidence."));
}

function historyDetails(events,label) {
  const details=el("details","history");
  details.append(el("summary","",label));
  // Closed histories do not create thousands of hidden DOM nodes.
  details.addEventListener("toggle",()=>{
    if(!details.open||details.querySelector("ol"))return;
    const list=el("ol");
    for(const event of events){
      const entry=el("li");
      entry.append(el("strong","",titleCase(event.status)+" · "+dateLabel(event.timestamp)),el("div","",event.note||"No note"),provenance(event.provenance));
      list.append(entry);
    }
    details.append(list);
  });
  return details;
}

function renderMilestones(projects) {
  const root=$("milestone-list"), graph=$("dependency-graph");
  root.replaceChildren();graph.replaceChildren();
  const all=state.snapshot.milestones||[];
  const byID=new Map(all.map(m=>[m.id,m]));
  const items=all.filter(m=>recordMatches(m,projects.get(m.project_id),"milestone")).sort((a,b)=>(a.due_at?Date.parse(a.due_at):Infinity)-(b.due_at?Date.parse(b.due_at):Infinity));
  $("milestone-total").textContent=String(items.length);
  if(!items.length){root.append(emptyState("No matching milestone observations","Declare milestones and dependencies in the supplied snapshot."));graph.append(el("p","section-note","No dependencies in view."));return}
  // Draw a compact dependency list instead of inventing schedule coordinates.
  let edges=0;
  for(const item of items) {
    const node=el("article","milestone-card");
    const head=el("div","drill-row");head.append(el("strong","",item.title),statusPill(item.status));node.append(head);
    node.append(el("p","secondary-cell",projects.get(item.project_id)?.name||"Unknown"));
    if(item.due_at)node.append(el("p","secondary-cell","Due · "+dateLabel(item.due_at)));
    else node.append(el("p","secondary-cell","Due date unknown"));
    const fresh=freshness(item.observed_at);
    node.append(el("p",`freshness ${fresh.className}`,fresh.label+" · "+dateLabel(item.observed_at)),provenance(item.provenance));
    if(item.history?.length)node.append(historyDetails(item.history,"Delivery history · "+item.history.length+" observations"));
    root.append(node);
    for(const dep of item.depends_on||[]){
      edges++;
      if(edges>100)continue;
      const previous=byID.get(dep);
      const row=el("div","dependency-edge");
      const from=el("div","dependency-node");from.append(el("strong","",previous?.title||dep),statusPill(previous?.status||"unknown"));
      const to=el("div","dependency-node");to.append(el("strong","",item.title),statusPill(item.status));
      const arrow=el("span","dependency-arrow","→");arrow.setAttribute("aria-label","prerequisite for");
      row.append(from,arrow,to);graph.append(row);
    }
  }
  if(edges>100)graph.append(el("p","section-note",`Showing 100 of ${edges} declared dependency edges. See JSON view or filter by project.`));
  if(!graph.childElementCount)graph.append(el("p","section-note","No explicit dependencies in view."));
}

function renderDecisions(projects) {
  const root=$("decision-list");root.replaceChildren();
  const items=(state.snapshot.decisions||[]).filter(item=>recordMatches(item,projects.get(item.project_id),"decisions"));
  items.sort((a,b)=>Number(b.status==="pending")-Number(a.status==="pending")||(Date.parse(b.observed_at)||0)-(Date.parse(a.observed_at)||0));
  $("decision-pending").textContent=items.filter(d=>d.status==="pending").length+" pending / "+items.length+" shown";
  if(!items.length){root.append(emptyState("No matching decision observations","Supply owner asks in a validated snapshot. Missing decisions are unknown."));return}
  for(const item of items){
    const card=el("article","decision-card");
    const heading=el("div","drill-row");heading.append(el("strong","",item.title),statusPill(item.status));card.append(heading);
    card.append(el("p","secondary-cell",projects.get(item.project_id)?.name||"Unknown project"));
    const why=el("div","decision-detail");why.append(el("span","eyebrow","Rationale"),el("p","",item.rationale));
    const scope=el("div","decision-detail");scope.append(el("span","eyebrow","Scope"),el("p","",item.scope));
    card.append(why,scope);
    const age=freshness(item.observed_at);card.append(el("p",`freshness ${age.className}`,age.label+" · "+dateLabel(item.observed_at)),provenance(item.provenance));
    if(item.approval_url&&/^https:\/\/github\.com\/[A-Za-z0-9][A-Za-z0-9-]{0,38}\/[A-Za-z0-9][A-Za-z0-9._-]{0,99}\/(pull|actions\/runs)\/[1-9][0-9]{0,18}$/.test(item.approval_url)){
      const link=el("a","source-link decision-link","Open supplied GitHub approval page ↗");link.href=item.approval_url;link.target="_blank";link.rel="noopener noreferrer";card.append(link);
    }else card.append(el("p","secondary-cell","No official approval link supplied"));
    root.append(card);
  }
}

function renderProjects() {
  const root = $("projects");
  root.replaceChildren();
  const projects = state.snapshot.projects || [];
  $("project-total").textContent = String(projects.length);
  if (projects.length === 0) {
    root.append(emptyState("No projects supplied", "Add generic project records to the snapshot."));
    return;
  }
  for (const project of projects) {
    const card = el("article", "project-card");
    const top = el("div", "project-card-top");
    top.append(el("span", "project-mark", project.name.slice(0, 1).toUpperCase()));
    top.append(projectButton(project));
    card.append(top);
    card.append(el("p", "project-description", project.description || "No description supplied"));
    card.append(el("p","secondary-cell", project.head_sha ? "Head · "+project.head_sha : "Head unknown"));
    const observed=freshness(project.observed_at);
    card.append(el("p",`freshness ${observed.className}`,`Project observation · ${observed.label} · ${dateLabel(project.observed_at)}`));
    card.append(provenance(project.provenance));
    const signals = el("div", "project-signals");
      const reviewCount = (state.snapshot.reviews || []).filter((item) => item.project_id === project.id).length;
    const current = summarise(project).counts;
    signals.append(el("span", "", "Head passes "), el("b", "", String(current.passed)),el("span","","Unknown / historical "),el("b","",String(current.unknown)));
    signals.append(el("span", "", "Reviews "), el("b", "", String(reviewCount)));
    card.append(signals);
    root.append(card);
  }
}

function recordMatches(record, project, type, extra) {
  const haystack = [record.title, record.name, record.rationale, record.scope, project?.name, project?.description, record.provenance?.source, record.provenance?.reference].join(" ").toLowerCase();
  return (!state.project || record.project_id === state.project) &&
    (!state.status || (type === "evidence" ? state.view.revision_evidence[record.id]?.current_status : record.status) === state.status) &&
    (!state.query || haystack.includes(state.query)) &&
    (!extra || extra(record));
}

function emptyState(title, detail) {
  const node = el("div", "empty");
  node.append(el("strong", "", title), el("span", "", detail));
  return node;
}

function renderEvidence(projects) {
  const root = $("evidence-rows"),cards=$("evidence-cards");
  root.replaceChildren();cards.replaceChildren();
  const items = (state.snapshot.evidence || []).filter((item) => recordMatches(item, projects.get(item.project_id), "evidence"));
  $("evidence-total").textContent = String(items.length);
  if (!items.length){root.append(emptyRow(6, "No matching CI or test evidence", "Unknown stays visible when a record has no status or timestamp."));return mobileEmpty(cards,"No matching CI or test evidence","Unknown stays visible when a record has no status or timestamp.")}
  for (const item of items) {
    const row = document.createElement("tr");
    cell(row, item.name, "primary-cell");
    cell(row, projects.get(item.project_id)?.name || "Unknown");
    cell(row, titleCase(item.kind));
    const revision = state.view.revision_evidence[item.id];
    const status = el("div");
    status.append(statusPill(revision?.current_status || "unknown"));
    status.append(el("div","secondary-cell", revision?.relation === "current" ? "Current head" : (revision?.relation === "historical" ? "Historical · "+titleCase(item.status) : "Unverified head · "+titleCase(item.status))));
    if (item.head_sha) status.append(el("div","secondary-cell sha",item.head_sha));
    cell(row,status);
    const fresh = freshness(item.observed_at);
    const dates=el("div");dates.append(el("span", `freshness ${fresh.className}`, `${fresh.label} · ${dateLabel(item.observed_at)}`));
    if(item.kind==="ci"&&(item.queued_at||item.started_at)){dates.append(el("div","secondary-cell","Queued · "+dateLabel(item.queued_at)),el("div","secondary-cell","Started · "+dateLabel(item.started_at)));}
    cell(row,dates);cell(row, provenance(item.provenance));
    root.append(row);
    const card=mobileCard(item.name,revision?.current_status||"unknown");
    mobileField(card,"Project",projects.get(item.project_id)?.name||"Unknown");
    mobileField(card,"Type",titleCase(item.kind));
    mobileField(card,"Revision",revision?.relation==="current"?"Current head":revision?.relation==="historical"?"Historical · "+titleCase(item.status):"Unverified head · "+titleCase(item.status));
    mobileField(card,"Observed",fresh.label+" · "+dateLabel(item.observed_at),"freshness "+fresh.className);
    if(item.head_sha)card.append(mobileDisclosure("commit SHA",item.head_sha,"Commit · "+item.head_sha.slice(0,12)+"…"));
    if(item.kind==="ci"&&(item.queued_at||item.started_at))mobileField(card,"Queue / start",dateLabel(item.queued_at)+" · "+dateLabel(item.started_at));
    card.append(provenance(item.provenance));cards.append(card);
  }
}

function renderReviews(projects) {
  const root = $("review-rows"),cards=$("review-cards");
  root.replaceChildren();cards.replaceChildren();
  const items = (state.snapshot.reviews || []).filter((item) => recordMatches(item, projects.get(item.project_id), "reviews"));
  $("review-total").textContent = String(items.length);
  if (!items.length){root.append(emptyRow(5, "No matching reviews supplied", "Review status comes only from this snapshot."));return mobileEmpty(cards,"No matching reviews supplied","Review status comes only from this snapshot.")}
  for (const item of items) {
    const row = document.createElement("tr");
    cell(row, item.title, "primary-cell");
    cell(row, projects.get(item.project_id)?.name || "Unknown");
    cell(row, statusPill(item.status));
    const fresh = freshness(item.observed_at);
    cell(row, el("span", `freshness ${fresh.className}`, `${fresh.label} · ${dateLabel(item.observed_at)}`));
    cell(row, provenance(item.provenance));
    root.append(row);
    const age=freshness(item.observed_at),card=mobileCard(item.title,item.status);
    mobileField(card,"Project",projects.get(item.project_id)?.name||"Unknown");
    mobileField(card,"Observed",age.label+" · "+dateLabel(item.observed_at),"freshness "+age.className);
    card.append(provenance(item.provenance));cards.append(card);
  }
}

function renderTasks(projects) {
  const root = $("task-rows"),cards=$("task-cards");
  root.replaceChildren();cards.replaceChildren();
  const items = (state.snapshot.tasks || []).filter((item) => recordMatches(item, projects.get(item.project_id), "tasks"));
  $("task-total").textContent = String(items.length);
  if (!items.length){root.append(emptyRow(5, "No matching tasks", "Only explicitly supplied task states appear here."));return mobileEmpty(cards,"No matching tasks","Only explicitly supplied task states appear here.")}
  for (const item of items) {
    const row = document.createElement("tr");
    cell(row, item.title, "primary-cell");
    cell(row, projects.get(item.project_id)?.name || "Unknown");
    cell(row, statusPill(item.status));
    const timestamp = item.updated_at;
    const fresh = freshness(timestamp);
    cell(row, el("span", `freshness ${fresh.className}`, `${fresh.label} · ${dateLabel(timestamp)}`));
    const detail = el("div");
    detail.append(provenance(item.provenance));
    if (item.stalled_since) detail.append(el("p","secondary-cell","Stalled since "+dateLabel(item.stalled_since)));
    if(item.history?.length)detail.append(historyDetails(item.history,"History · "+item.history.length+" events"));
    else detail.append(el("div","secondary-cell","No history supplied"));
    cell(row,detail);
    root.append(row);
    const freshTask=freshness(timestamp),card=mobileCard(item.title,item.status);
    mobileField(card,"Project",projects.get(item.project_id)?.name||"Unknown");
    mobileField(card,"Updated",freshTask.label+" · "+dateLabel(timestamp),"freshness "+freshTask.className);
    if(item.stalled_since)mobileField(card,"Stalled since",dateLabel(item.stalled_since));
    card.append(provenance(item.provenance));
    if(item.history?.length)card.append(historyDetails(item.history,"History · "+item.history.length+" events"));
    else mobileField(card,"History","No history supplied");
    cards.append(card);
  }
}

function emptyRow(columns, title, detail) {
  const row = document.createElement("tr");
  const td = el("td", "", "");
  td.colSpan = columns;
  td.append(emptyState(title, detail));
  row.append(td);
  return row;
}

function provenance(value) {
  const source = value?.source || "Unknown source";
  const reference = value?.reference || "No reference";
  const result=el("span","provenance",source+" · ");
  try {
    const url=new URL(reference);
    if(url.protocol==="https:"&&url.hostname==="github.com"&&!url.username&&!url.password&&!url.port&&/^\/[^/]+\/[^/]+\/(actions\/runs|pull)\/\d+$/.test(url.pathname)&&!url.search&&!url.hash) {
      const link=el("a","source-link",reference);link.href=url.href;link.rel="noopener noreferrer";link.target="_blank";result.append(link);return result;
    }
  } catch {}
  result.append(document.createTextNode(reference));return result;
}

let missionMapPage=0,missionMapSelection=null,missionMapAnimation=[];
const mapShort=(value,n=24)=>{const chars=[...String(value||"")];return chars.length>n?chars.slice(0,n-1).join("")+"…":chars.join("")};
function mapSelectionDetail(){
 const selected=missionMapSelection,root=$("map-detail");root.replaceChildren();
 if(!selected){root.append(emptyState("No observation selected","Supply a project snapshot to begin."));return}
 const snapshot=state.snapshot,project=(snapshot.projects||[]).find(p=>p.id===selected.project);
 if(!project)return;
 const heading=el("div","map-detail-heading");
 heading.append(el("div","eyebrow",selected.type==="project"?"Project observation":selected.type==="milestone"?"Milestone observation":"CI / test observation"),el("h3","",selected.title));
 const details=el("div","map-detail-body");
 if(selected.type==="project"){
  details.append(el("p","secondary-cell",project.head_sha?"Head · "+project.head_sha:"Head unknown"),provenance(project.provenance));
  const age=freshness(project.observed_at);
  details.append(el("p","freshness "+age.className,age.label+" · "+dateLabel(project.observed_at)));
  const items=MissionMap.latestEvidence((snapshot.evidence||[]).filter(e=>e.project_id===project.id));
  const list=el("ul","map-event-list");
  for(const e of items.slice(0,6)){
   const row=el("li");const relation=state.view.revision_evidence[e.id];
   row.append(statusPill(relation?.current_status||"unknown"),el("span","",e.name),el("small","secondary-cell",(relation?.relation||"unknown")+" · "+dateLabel(e.observed_at)),provenance(e.provenance));list.append(row);
  }
  details.append(el("h4","","Recent supplied CI/test observations"),items.length?list:el("p","secondary-cell","No CI/test evidence supplied"));
  if(items.length>6)details.append(el("p","secondary-cell","Showing 6 of "+items.length+" events; see project records."));
 }else if(selected.type==="milestone"){
  const item=(snapshot.milestones||[]).find(m=>m.id===selected.id);
  if(!item)return;
  const names=new Map((snapshot.milestones||[]).map(m=>[m.id,m.title]));
  details.append(statusPill(item.status),el("p","secondary-cell","Due · "+dateLabel(item.due_at)));
  const age=freshness(item.observed_at);
  details.append(el("p","freshness "+age.className,age.label+" · "+dateLabel(item.observed_at)),provenance(item.provenance));
  details.append(el("h4","","Declared prerequisites"));
  const deps=el("ul","map-event-list");
  for(const id of item.depends_on||[])deps.append(el("li","",names.get(id)||id));
  details.append(deps.childElementCount?deps:el("p","secondary-cell","No prerequisites supplied"));
 }else{
  const item=(snapshot.evidence||[]).find(e=>e.id===selected.id);
  if(!item)return;
  const rev=state.view.revision_evidence[item.id];
  const age=freshness(item.observed_at);
  details.append(statusPill(rev?.current_status||"unknown"),el("p","secondary-cell","Reported "+titleCase(item.status)+" · "+(rev?.relation||"unknown")+" revision"),el("p","secondary-cell",item.head_sha||"Head unknown"),el("p","freshness "+age.className,age.label+" · "+dateLabel(item.observed_at)),provenance(item.provenance));
 }
 const button=el("button","clear-button","Inspect project records →");button.type="button";button.addEventListener("click",()=>selectProject(project.id));heading.append(button);
 root.append(heading,details);
}
function chooseMapNode(node,group){
 missionMapSelection=node;
 for(const g of $("map-canvas").querySelectorAll(".map-node")){
  const selected=g===group;g.classList.toggle("map-selected",selected);g.setAttribute("aria-pressed",String(selected));
 }
 mapSelectionDetail();
}
function renderMissionMap(){
 const model=MissionMap.build(state.snapshot,state.view.revision_evidence,missionMapPage);
 missionMapPage=model.page;
 $("map-page").textContent=`Page ${model.page+1} of ${model.pages} · ${model.lanes.length} / ${model.projectTotal} projects`;
 $("map-previous").disabled=model.page===0;$("map-next").disabled=model.page+1>=model.pages;
 const age=freshness(state.snapshot.generated_at);
 $("map-freshness").textContent=(state.snapshot.synthetic?"Synthetic demo · ":"")+(age.className==="unknown"?(state.view.refresh_state!=="ready"?"Last-good snapshot · age unknown":"Snapshot age unknown"):state.view.stale?"Stale snapshot":age.label+" snapshot")+" · "+dateLabel(state.snapshot.generated_at);
 const canvas=$("map-canvas");canvas.replaceChildren();
 for(const animation of missionMapAnimation)animation.cancel();missionMapAnimation=[];
 if(!model.lanes.length){missionMapSelection=null;canvas.append(emptyState("No mapped projects","Supply explicitly observed projects."));$("map-coverage").textContent="No declared dependencies";mapSelectionDetail();return}
 const height=model.lanes.length*150+24;
 const svg=svgEl("svg",{viewBox:`0 0 1200 ${height}`,class:"mission-svg",role:"group","aria-label":"Mission map, project nodes and declared dependencies"});
 const defs=svgEl("defs");const marker=svgEl("marker",{id:"map-arrow",markerWidth:8,markerHeight:8,refX:7,refY:4,orient:"auto",markerUnits:"strokeWidth"});
 marker.append(svgEl("path",{d:"M0 0 L8 4 L0 8 Z",class:"map-arrow"}));defs.append(marker);svg.append(defs);
 const background=svgEl("g"),lines=svgEl("g"),nodes=svgEl("g");
 svg.append(background,lines,nodes);
 const positions=new Map(),nodeItems=[];
 const columns=Math.max(1,...model.lanes.map(l=>l.milestones.length)),slot=620/columns,milestoneWidth=Math.min(260,slot-18);
 for(const [i,lane] of model.lanes.entries()){
  const y=12+i*150;
  background.append(svgEl("rect",{x:8,y,width:1184,height:136,rx:12,class:"map-lane"}));
  const project=lane.project;
  const projectNode={type:"project",id:project.id,project:project.id,title:project.name,x:22,y:y+24,w:222,h:88,status:"unknown",subtitle:lane.evidenceTotal+" evidence · "+lane.milestoneTotal+" milestones",label:"PROJECT"};
  nodeItems.push(projectNode);
  for(const [j,m] of lane.milestones.entries()){
   const item={type:"milestone",id:m.id,project:project.id,title:m.title,x:286+j*slot+(slot-milestoneWidth)/2,y:y+24,w:milestoneWidth,h:88,status:m.status,subtitle:dateLabel(m.due_at),label:"MILESTONE"};
   positions.set(m.id,item);nodeItems.push(item);
   lines.append(svgEl("path",{d:`M ${projectNode.x+projectNode.w} ${projectNode.y+44} C 258 ${projectNode.y+44}, ${item.x-15} ${item.y+44}, ${item.x} ${item.y+44}`,class:"map-membership"}));
  }
  if(lane.evidence){
   const e=lane.evidence,relation=state.view.revision_evidence[e.id];
   const item={type:"evidence",id:e.id,project:project.id,title:e.name,x:928,y:y+24,w:244,h:88,status:lane.currentStatus,subtitle:(relation?.relation||"unknown")+" · "+dateLabel(e.observed_at),label:lane.evidenceLabel};
   nodeItems.push(item);
   lines.append(svgEl("path",{d:`M ${projectNode.x+projectNode.w} ${projectNode.y+83} L ${item.x} ${item.y+83}`,class:"map-membership"}));
  }else{
   const t=svgEl("text",{x:938,y:y+68,class:"map-empty-label"});t.textContent="CI/test evidence unknown";background.append(t);
  }
 }
 for(const [edgeIndex,edge] of model.edges.entries()){
  const a=positions.get(edge.from),b=positions.get(edge.to);
  if(!a||!b)continue;
  const ax=a.x+a.w/2,ay=a.y+a.h,bx=b.x+b.w/2,by=b.y;
  // Keep prerequisite paths in the gutters and out of other node frames.
  const rail=251+(edgeIndex%7)*4,sourceY=ay+9,targetY=by-9;
  const path=svgEl("path",{d:`M ${ax} ${ay} L ${ax} ${sourceY} L ${rail} ${sourceY} L ${rail} ${targetY} L ${bx} ${targetY} L ${bx} ${by}`,class:"map-dependency","marker-end":"url(#map-arrow)"});
  path.dataset.from=edge.from;path.dataset.to=edge.to;
  const title=svgEl("title");title.textContent=a.title+" prerequisite for "+b.title;path.append(title);lines.append(path);
 }
 const key=n=>n.type+":"+n.id;
 missionMapSelection=nodeItems.find(n=>missionMapSelection&&key(n)===key(missionMapSelection))||nodeItems[0];
 for(const item of nodeItems){
  const group=svgEl("g",{class:`map-node map-${item.type} map-tone-${statusClass(item.status)}`+(key(item)===key(missionMapSelection)?" map-selected":""),role:"button",tabindex:0,"aria-label":item.label+": "+item.title+", "+(item.type==="project"?item.subtitle:titleCase(item.status)),"aria-pressed":String(key(item)===key(missionMapSelection))});
  group.dataset.mapKey=key(item);
  const title=svgEl("title");title.textContent=item.title;group.append(title,svgEl("rect",{x:item.x,y:item.y,width:item.w,height:item.h,rx:9,class:"map-node-frame"}));
  const makeText=(cls,text,y)=>{const t=svgEl("text",{x:item.x+13,y:item.y+y,class:cls});t.textContent=text;group.append(t)};
  makeText("map-node-label",item.label,20);makeText("map-node-title",mapShort(item.title,item.type==="milestone"?(item.w>220?27:20):26),43);
  makeText("map-node-sub",mapShort(item.type==="project"?item.subtitle:titleCase(item.status)+" · "+item.subtitle,item.type==="milestone"?(item.w>220?31:23):30),65);
  if(item.type!=="project")group.append(svgEl("circle",{cx:item.x+item.w-15,cy:item.y+16,r:4,class:"map-status-dot"}));
  group.addEventListener("click",()=>chooseMapNode(item,group));
  group.addEventListener("keydown",event=>{if(event.key==="Enter"||event.key===" "){event.preventDefault();chooseMapNode(item,group)}});
  nodes.append(group);
 }
 canvas.append(svg);
 const visibleMilestones=model.lanes.reduce((total,l)=>total+l.milestones.length,0);
 const allMilestones=(state.snapshot.milestones||[]).length;
 $("map-coverage").textContent=`${visibleMilestones} / ${allMilestones} milestone nodes · ${model.edges.length} / ${model.declaredEdges} declared prerequisite edges (only edges with both nodes visible). Each project shows its latest dated evidence, or one undated observation when no date is supplied. Undated events cannot be chronologically ordered. Full records remain below.`;
 mapSelectionDetail();
 if(!matchMedia("(prefers-reduced-motion: reduce)").matches&&typeof window.anime?.animate==="function"){
  const {animate,stagger}=window.anime;
  const nodeTargets=nodes.querySelectorAll(".map-node"),edgeTargets=lines.querySelectorAll(".map-dependency");
  if(nodeTargets.length)missionMapAnimation.push(animate(nodeTargets,{opacity:[0.55,1],duration:260,delay:stagger(12),ease:"outQuad"}));
  if(edgeTargets.length)missionMapAnimation.push(animate(edgeTargets,{opacity:[0.15,1],duration:300,ease:"outQuad"}));
 }
}
$("map-previous").addEventListener("click",()=>{if(state.snapshot){missionMapPage--;renderMissionMap()}});
$("map-next").addEventListener("click",()=>{if(state.snapshot){missionMapPage++;renderMissionMap()}});
matchMedia("(prefers-reduced-motion: reduce)").addEventListener("change",event=>{
 if(event.matches&&!dashboardLocked){for(const a of missionMapAnimation)a.cancel();missionMapAnimation=[];for(const n of $("map-canvas").querySelectorAll(".map-node,.map-dependency"))n.style.removeProperty("opacity")}
});

let analyticsScope="",analyticsPage=0;
const analyticsPageSize=12;
function analyticsNumber(value){if(value===null)return "Unknown";if(value<60000)return value===0?"0 min":"< 1 min";if(value<3600000)return Math.round(value/60000)+" min";return (value/3600000).toFixed(1)+" h"}
function renderDeliveryAnalytics(){
 const snapshot=state.snapshot,projects=projectMap(),select=$("analytics-project");
 if(analyticsScope&&!projects.has(analyticsScope))analyticsScope="";
 select.replaceChildren(el("option","","All supplied projects"));select.firstChild.value="";
 for(const project of projects.values()){const option=el("option","",project.name);option.value=project.id;select.append(option)}
 select.value=analyticsScope;
 const a=MissionAnalytics.build(snapshot,analyticsScope);
 $("analytics-freshness").textContent=(snapshot.synthetic?"Synthetic demo · ":"")+(freshness(snapshot.generated_at).className==="unknown"?"Snapshot age unknown · supplied history":state.view.stale?"Stale snapshot · supplied history":"Fresh snapshot · supplied history");
 const cards=$("analytics-cards");cards.replaceChildren();
 function card(label,value,desc){const c=el("article","analytics-card");c.append(el("h3","",label),el("strong","analytics-value",value),el("p","secondary-cell",desc));cards.append(c)}
 card("Dated PR merges",a.prCount?String(a.mergedCount):"Unknown",a.prCount+" supplied PR records · "+a.undatedMerged+" merged without date");
 card("Median review wait",analyticsNumber(a.review.value),a.review.count+" / "+a.prCount+" PRs with both timestamps");
 card("Median CI queue wait",analyticsNumber(a.ci.value),a.ci.count+" / "+a.ciCount+" CI records with both timestamps");
 card("Recurring blockers",a.historyCount?String(a.blockers.length):"Unknown",a.historyCount+" / "+a.workCount+" work records with history");
 const days=[...new Set([...a.throughput.map(x=>x.date),...a.quality.map(x=>x.date)])].sort().reverse();
 const pages=Math.max(1,Math.ceil(days.length/analyticsPageSize));analyticsPage=Math.min(analyticsPage,pages-1);
 const visible=days.slice(analyticsPage*analyticsPageSize,(analyticsPage+1)*analyticsPageSize).reverse();
 $("analytics-page").textContent="Page "+(analyticsPage+1)+" of "+pages+" · "+days.length+" dated observation days (UTC)";
 $("analytics-previous").disabled=analyticsPage===0;$("analytics-next").disabled=analyticsPage===pages-1;
 const throughput=$("analytics-throughput"),quality=$("analytics-quality"),blockers=$("analytics-blockers");throughput.replaceChildren();quality.replaceChildren();blockers.replaceChildren();
 const maxMerge=Math.max(1,...a.throughput.map(x=>x.count)),maxQuality=Math.max(1,...a.quality.map(x=>Object.values(x.counts).reduce((sum,n)=>sum+n,0)));
 const tMap=new Map(a.throughput.map(x=>[x.date,x.count])),qMap=new Map(a.quality.map(x=>[x.date,x.counts]));
 function barRow(date){const row=el("div","analytics-row");row.append(el("span","analytics-day",date));return row}
 for(const date of visible){
  const t=barRow(date),q=barRow(date),count=tMap.get(date),counts=qMap.get(date);
  const tb=el("div","analytics-track"),qb=el("div","analytics-track");
  if(count!==undefined){const fill=el("span","analytics-segment analytics-merge");fill.style.width=(count/maxMerge*100)+"%";tb.append(fill)}
  t.append(tb,el("span","analytics-row-label",count!==undefined?count+" merged":"Not observed"));throughput.append(t);
  if(counts){for(const [kind,n] of Object.entries(counts).sort()){const segment=el("span","analytics-segment "+statusClass(kind));segment.style.width=(n/maxQuality*100)+"%";segment.title=titleCase(kind)+": "+n;qb.append(segment)}}
  q.append(qb,el("span","analytics-row-label",counts?Object.entries(counts).sort().map(([kind,n])=>n+" "+titleCase(kind)).join(" · "):"Not observed"));quality.append(q);
 }
 if(!visible.length){throughput.append(emptyState("Unknown","No dated PR or CI/test observations supplied."));quality.append(emptyState("Unknown","No dated CI/test or PR observations supplied."))}
 $("analytics-quality-note").textContent=a.undatedEvidence+" / "+a.evidenceCount+" CI/test records lack a timestamp. Reported statuses include historical revisions; they do not establish current-head readiness.";
 if(a.blockers.length){for(const item of a.blockers.slice(0,12)){const row=el("li","");row.append(el("span","",item.title),el("span","secondary-cell",projects.get(item.project_id)?.name||item.project_id),el("strong","",item.count+" observed episodes"));blockers.append(row)}}else blockers.append(el("li","secondary-cell",a.historyCount?"No repeated blocked episodes in supplied histories.":"Unknown · no task or milestone history supplied."));
 if(a.blockers.length>12)blockers.append(el("li","secondary-cell","Showing 12 of "+a.blockers.length+" recurring blockers."));
 const sources=$("analytics-pr-sources");sources.replaceChildren();
 const prs=(snapshot.pull_requests||[]).filter(p=>!analyticsScope||p.project_id===analyticsScope);
 for(const p of prs){
  const row=el("li","analytics-source"),heading=el("div","analytics-source-title");
  heading.append(el("strong","",p.title),statusPill(p.status));
  row.append(heading,el("span","secondary-cell",projects.get(p.project_id)?.name||p.project_id),el("span","secondary-cell","Opened · "+dateLabel(p.opened_at)+" · merged · "+dateLabel(p.merged_at)),el("span","secondary-cell","Review requested · "+dateLabel(p.review_requested_at)+" · reviewed · "+dateLabel(p.reviewed_at)),provenance(p.provenance));sources.append(row);
 }
 if(!prs.length)sources.append(el("li","secondary-cell","Unknown · no pull-request lifecycle observations supplied."));
}
$("analytics-project").addEventListener("change",e=>{analyticsScope=e.target.value;analyticsPage=0;if(state.snapshot)renderDeliveryAnalytics()});
$("analytics-previous").addEventListener("click",()=>{if(state.snapshot){analyticsPage--;renderDeliveryAnalytics()}});
$("analytics-next").addEventListener("click",()=>{if(state.snapshot){analyticsPage++;renderDeliveryAnalytics()}});

let fleetPage=0,fleetProject="",fleetType="",fleetQuery="",fleetAnimation=null;
const fleetTypeLabel={milestone:"Milestone",task:"Task history",failure:"CI / test failure",decision:"Owner decision",merge:"PR merge"};
function renderFleetTimeline(animate=false){
 const snapshot=state.snapshot,projects=projectMap(),select=$("fleet-project");
 if(fleetProject&&!projects.has(fleetProject))fleetProject="";
 select.replaceChildren(el("option","","All projects"));select.firstChild.value="";
 for(const project of projects.values()){const option=el("option","",project.name);option.value=project.id;select.append(option)}
 select.value=fleetProject;
 const model=MissionTimeline.build(snapshot,state.view.revision_evidence,{project:fleetProject,type:fleetType,query:fleetQuery,page:fleetPage});
 fleetPage=model.page;
 const age=freshness(snapshot.generated_at);
 $("fleet-freshness").textContent=(snapshot.synthetic?"Synthetic demo · ":"")+(age.className==="unknown"?"Snapshot age unknown":state.view.stale?"Stale snapshot":age.label+" snapshot");
 $("fleet-count").textContent=model.matched+" / "+model.total+" supplied events · "+model.undated+" with unknown date · page "+(model.page+1)+" of "+model.pages;
 $("fleet-previous").disabled=model.page===0;$("fleet-next").disabled=model.page===model.pages-1;
 if(fleetAnimation){fleetAnimation.cancel();fleetAnimation=null}
 const root=$("fleet-events");root.replaceChildren();
 if(!model.visible){root.append(emptyState("No matching supplied events","Import milestone history, reported failures, decisions or PR merge observations. Missing evidence is unknown."));return}
 for(const group of model.groups){
  const day=el("section","fleet-day");day.append(el("h3","fleet-date",group.date==="Unknown date"?group.date:group.date+" UTC"));
  const list=el("ol","fleet-list");
  for(const item of group.items){
   const row=el("li","fleet-event");row.dataset.eventKey=item.key;
   const meta=el("div","fleet-meta");const at=el(item.epoch===null?"span":"time","fleet-time",item.epoch===null?"Time unknown":new Date(item.epoch).toISOString().slice(11,19)+" UTC");if(item.epoch!==null){at.dateTime=item.at;at.title=item.at}meta.append(at,el("span","fleet-type",fleetTypeLabel[item.type]),el("span","secondary-cell",projects.get(item.project_id)?.name||item.project_id));
   const body=el("div","fleet-body"),heading=el("div","fleet-title");
   heading.append(el("h4","",item.title),statusPill(item.status));
   body.append(heading);
   if(item.type==="failure")body.append(el("p","secondary-cell",item.note+" · "+item.relation+" revision. Historical results do not establish current-head readiness."));
   else if(item.note)body.append(el("p","secondary-cell",item.note));
   body.append(provenance(item.provenance));
   if(item.approval_url){const link=el("a","source-link","Existing official page ↗");link.href=item.approval_url;link.target="_blank";link.rel="noopener noreferrer";body.append(link)}
   row.append(meta,body);list.append(row);
  }
  day.append(list);root.append(day);
 }
 if(animate&&!matchMedia("(prefers-reduced-motion: reduce)").matches&&typeof window.anime?.animate==="function"){
  const {animate,stagger}=window.anime;
  fleetAnimation=animate(root.querySelectorAll(".fleet-event"),{opacity:[.6,1],translateY:[4,0],duration:230,delay:stagger(9),ease:"outQuad"});
 }
}
$("fleet-project").addEventListener("change",e=>{fleetProject=e.target.value;fleetPage=0;if(state.snapshot)renderFleetTimeline(true)});
$("fleet-type").addEventListener("change",e=>{fleetType=e.target.value;fleetPage=0;if(state.snapshot)renderFleetTimeline(true)});
$("fleet-search").addEventListener("input",e=>{fleetQuery=e.target.value;fleetPage=0;if(state.snapshot)renderFleetTimeline()});
$("fleet-previous").addEventListener("click",()=>{if(state.snapshot){fleetPage--;renderFleetTimeline(true)}});
$("fleet-next").addEventListener("click",()=>{if(state.snapshot){fleetPage++;renderFleetTimeline(true)}});
matchMedia("(prefers-reduced-motion: reduce)").addEventListener("change",event=>{if(event.matches&&fleetAnimation){fleetAnimation.cancel();fleetAnimation=null;for(const n of $("fleet-events").querySelectorAll(".fleet-event")){n.style.removeProperty("opacity");n.style.removeProperty("transform")}}});

function render() {
  const snapshot = state.snapshot;
  const projects = projectMap();
  $("data-mode").textContent=snapshot.synthetic ? "SYNTHETIC DEMO" : "SUPPLIED SNAPSHOT";
  renderMissionMap();renderDeliveryAnalytics();renderFleetTimeline(true);renderMatrix(projects);renderAttention(projects);renderTimeline(projects);
  const timestamp = snapshot.generated_at;
  $("generated-at").textContent = dateLabel(timestamp);
  const snapshotAge = freshness(timestamp);
  if (state.view.stale && snapshotAge.className === "fresh") { snapshotAge.label="Stale";snapshotAge.className="stale"; }
  $("snapshot-label").textContent = snapshotAge.className === "unknown" ? "SNAPSHOT AGE UNKNOWN" : `${snapshotAge.label.toUpperCase()} SNAPSHOT`;
  $("snapshot-dot").className = `state-dot ${snapshotAge.className}`;
  $("project-count").textContent = String((snapshot.projects || []).length);
  $("evidence-count").textContent = String((snapshot.evidence || []).length);
  $("review-count").textContent = String((snapshot.reviews || []).length);
  $("task-count").textContent = String((snapshot.tasks || []).filter((item) => ["stalled", "awaiting_owner"].includes(item.status)).length);
  renderProjects();
  renderFiltered(projects);
}

function renderFiltered(projects = projectMap()) {
  performance.clearMeasures("mc-filter");
  performance.mark("mc-filter-start");
  renderDrilldown(projects);
  renderEvidence(projects);
  renderReviews(projects);
  renderTasks(projects);
 renderMilestones(projects);
 renderDecisions(projects);
  performance.mark("mc-filter-end");
  performance.measure("mc-filter","mc-filter-start","mc-filter-end");
  performance.clearMarks("mc-filter-start");performance.clearMarks("mc-filter-end");
}

function animateSnapshot() {
  if (state.animation) { for(const animation of state.animation) animation.cancel();state.animation=null; }
  if (matchMedia("(prefers-reduced-motion: reduce)").matches || typeof window.anime?.animate !== "function") return;
  // Reveal only the bounded overview, not every record or filter redraw.
  const panels = document.querySelectorAll(".metric-card,.command-panel,.attention-panel");
  const events = document.querySelectorAll(".timeline li");
  const dots = document.querySelectorAll(".attention-item .status-pill");
  const {animate,stagger}=window.anime;
  state.animation=[
    animate(panels,{opacity:[0.72,1],translateY:[6,0],duration:260,delay:stagger(22),ease:"outQuad"}),
    animate(events,{opacity:[0.6,1],translateX:[-5,0],duration:240,delay:stagger(28),ease:"outQuad"}),
    animate(dots,{scale:[0.96,1],duration:220,ease:"outQuad"})
  ];
}

let lastPressureSample=null;
let pressureRequestFailed=false;
const metricDateFormatter=new Intl.DateTimeFormat(undefined,{dateStyle:"medium",timeStyle:"medium"});
function metricDate(value){
  const at=new Date(value);return Number.isFinite(at.valueOf())?metricDateFormatter.format(at):"Unknown";
}
function pressureAge(sample){
  if(!sample)return "unknown";
  if(!sample.enabled)return "disabled";
  if(pressureRequestFailed)return "stale";
  const age=Date.now()-Date.parse(sample.observed_at);
  if(!Number.isFinite(age)||age< -5000)return "unknown";
  return age>15000?"stale":"fresh";
}
function updatePressureAge(){
  if(!state.snapshot)return;
  const sample=lastPressureSample,p=sample?.pressure;
  const age=pressureAge(sample);
  $("pressure-freshness").textContent=age==="disabled"?"Local metrics disabled":age==="unknown"?"Sample freshness unknown":`${titleCase(age)} local sample · ${metricDate(sample.observed_at)}`;
  $("pressure-freshness").className="freshness "+(age==="disabled"?"unknown":age);
  $("resource-freshness").textContent=age==="disabled"?"Disabled":age==="unknown"?"Sample unavailable":titleCase(age)+" sample · "+metricDate(sample.observed_at);
  $("resource-freshness").className="freshness "+(age==="disabled"?"unknown":age);
  const resourceAdvice=MissionResources.advisory(sample,age);
  $("resource-advice").textContent=resourceAdvice.label;
  $("resource-advice").className="job-advice "+({critical:"job-critical",caution:"job-warn",observed_headroom:"job-low",unknown:"job-unknown"})[resourceAdvice.state];
  const resourceReasons=$("resource-reasons");resourceReasons.replaceChildren();
  for(const reason of resourceAdvice.reasons)resourceReasons.append(el("li","",reason));
  const usable=age==="fresh"&&p?.advisory;
  const advisoryState=usable?p.advisory.state:"unknown";
  $("heavy-job-advice").textContent=advisoryState==="caution"?"Caution · pressure observed":advisoryState==="low_observed_pressure"?"Low observed pressure · advisory":"Unknown · insufficient fresh observations";
  $("heavy-job-advice").className="job-advice "+(advisoryState==="caution"?"job-warn":advisoryState==="low_observed_pressure"?"job-low":"job-unknown");
  const root=$("heavy-job-reasons");root.replaceChildren();
  for(const reason of usable?p.advisory.reasons: [age==="disabled"?"Local metrics not enabled":"Sample again to obtain fresh comparable observations."])root.append(el("li","",reason));
}
function svgEl(tag,attrs={}){
  const node=document.createElementNS("http://www.w3.org/2000/svg",tag);
  for(const [key,value] of Object.entries(attrs))node.setAttribute(key,String(value));
  return node;
}
function trendGraph(history,key,label){
  const valid=history.filter(p=>Number.isFinite(p[key])&&Number.isFinite(Date.parse(p.observed_at)));
  const group=el("div","trend-chart");
  if(!valid.length){group.append(el("p","secondary-cell","Recent samples unavailable"));return group}
  const max=Math.max(1,...valid.map(p=>p[key]));
  const ceiling=Math.min(100,Math.ceil(max));
  const start=Date.parse(history[0].observed_at),end=Date.parse(history.at(-1).observed_at);
  if(!Number.isFinite(start)||!Number.isFinite(end)){group.append(el("p","secondary-cell","Trend timestamps unavailable"));return group}
  const chart=svgEl("svg",{viewBox:"0 0 300 60",role:"img","aria-label":label+" recent some avg10 samples, scale 0 to "+ceiling+" percent"});
  chart.append(svgEl("line",{x1:4,y1:55,x2:296,y2:55,class:"psi-baseline"}));
  let segment="",previous=null;
  for(const point of history){
    const time=Date.parse(point.observed_at),value=point[key];
    if(!Number.isFinite(time)||!Number.isFinite(value)){previous=null;continue}
    const x=end===start?150:4+292*(time-start)/(end-start);
    const y=55-50*value/ceiling;
    segment+=(previous!==null&&time>=previous&&time-previous<=60000?" L ":" M ")+x+" "+y;
    chart.append(svgEl("circle",{cx:x,cy:y,r:2.5,class:"psi-point"}));
    previous=time;
  }
  chart.prepend(svgEl("path",{d:segment,class:"psi-line",fill:"none"}));
  group.append(chart,el("small","secondary-cell",`${valid.length} samples · scale 0–${ceiling}% · ${metricDate(history[0].observed_at)} – ${metricDate(history.at(-1).observed_at)}`));
  return group;
}
function renderPressure(sample){
  lastPressureSample=sample;pressureRequestFailed=false;
  const pressure=sample.pressure;
  const root=$("stall-trends");root.replaceChildren();
  for(const [key,label,historyKey] of [["cpu","CPU stall","cpu_some_avg10"],["memory","Memory stall","memory_some_avg10"],["io","I/O stall","io_some_avg10"]]){
    const r=pressure?.[key],card=el("article","psi-card");
    card.append(el("h3","",label),el("p","secondary-cell",r?.source||"Unknown source"));
    const windows=el("div","psi-windows");
    for(const [field,window] of [["avg10","10s"],["avg60","60s"],["avg300","300s"]]){
      const val=r?.some?.[field],v=el("div","psi-window");
      v.append(el("small","",window+" some"),el("strong","",Number.isFinite(val)?val.toFixed(2)+"%":"Unknown"));windows.append(v);
    }
    card.append(windows);
    if(key==="cpu")card.append(el("p","secondary-cell","Full CPU stall is undefined at system level."));
    else {
      const full=r?.full;
      card.append(el("p","secondary-cell",full?`Full: ${full.avg10.toFixed(2)}% / ${full.avg60.toFixed(2)}% / ${full.avg300.toFixed(2)}% (10 / 60 / 300s)`:"Full stall unavailable"));
    }
    if(r?.reason)card.append(el("p","secondary-cell",r.reason));
    card.append(trendGraph(pressure?.history||[],historyKey,label));root.append(card);
  }
  const paging=pressure?.paging;
  $("paging-source").textContent=(paging?.source||"Unknown source")+(Number.isFinite(paging?.interval_seconds)?" · "+paging.interval_seconds.toFixed(1)+"s interval":" · No comparable interval");
  const pagingRoot=$("paging-deltas");pagingRoot.replaceChildren();
  for(const [key,label] of [["swap_in_pages","Swap pages in"],["swap_out_pages","Swap pages out"],["major_faults","Major page faults"]]){
    const n=paging?.[key],item=el("div","psi-window");
    item.append(el("small","",label),el("strong","",Number.isSafeInteger(n)&&n>=0?String(n):"Unknown"));pagingRoot.append(item);
  }
  if(paging?.reason)pagingRoot.append(el("p","secondary-cell",paging.reason));
  updatePressureAge();
}
$("pressure-refresh").addEventListener("click",()=>loadMetrics(false));
setInterval(updatePressureAge,5000);

function renderCapacityCards(sample){
 const resources=sample?.resources||{},memory=sample?.pressure?.memory;
 const models=[MissionResources.capacity("ram",resources.ram),MissionResources.capacity("swap",resources.swap),MissionResources.capacity("tmp",resources.tmp_ram),MissionResources.memoryPressure(memory)];
 const root=$("capacity-cards");root.replaceChildren();
 for(const model of models){
  const card=el("article","pressure-card capacity-card");
  card.append(el("div","eyebrow",model.title),el("strong","capacity-value",model.value),el("p","secondary-cell",model.detail));
  if(Number.isFinite(model.percent)){
   const meter=el("meter","pressure-meter");meter.min=0;meter.max=100;meter.value=model.percent;meter.setAttribute("aria-label",model.meterLabel);card.append(meter);
  }
  if(model.note)card.append(el("p","secondary-cell",model.note));
  card.append(el("small","secondary-cell",model.source));root.append(card);
 }
}

let metricsLoading=false;
async function loadMetrics(initial=false) {
  if(metricsLoading||!state.snapshot||dashboardLocked)return;
  const epoch=dashboardEpoch;
  metricsLoading=true;
  const button=$("metrics-refresh");button.disabled=true; $("pressure-refresh").disabled=true;
  try{
    const sample=await connection.readJSON("/api/system-metrics");
    if(epoch!==dashboardEpoch)return;
    const root=$("pressure-cards");root.replaceChildren();
    $("metrics-state").textContent=sample.enabled
      ? "Local OS sample · "+metricDate(sample.observed_at)+" · no process data"
      : "Disabled by default. Start with --system-metrics to opt in.";
    for(const [key,title] of [["cpu","CPU busy"],["gpu","GPU busy"],["disk","Root disk pressure"]]){
      const record=sample[key];
      const card=el("article","pressure-card");
      const val=record?.percent;
      const available=Number.isFinite(val)&&val>=0&&val<=100;
      card.append(el("div","eyebrow",title));
      card.append(el("strong","pressure-value",available?val.toFixed(1)+"%":"Unknown"));
      if(available){const meter=el("meter","pressure-meter");meter.min=0;meter.max=100;meter.value=val;meter.setAttribute("aria-label",title+" percentage");card.append(meter)}
      else card.append(el("p","secondary-cell",record?.reason||"No supported source"));
      card.append(el("small","secondary-cell",record?.source||"Unknown source"));
      root.append(card);
    }
    renderCapacityCards(sample);renderPressure(sample);
    button.disabled=!sample.enabled; $("pressure-refresh").disabled=!sample.enabled;
    if(initial&&sample.enabled&&sample.cpu?.percent===null) setTimeout(()=>loadMetrics(false),2100);
  }catch(error){
    if(epoch!==dashboardEpoch)return;
    if(error instanceof TypeError||error?.name==="AbortError"||navigator.onLine===false){lockDashboard();return}
    $("metrics-state").textContent="Local metrics unavailable; no previous readings are displayed.";
    $("pressure-cards").replaceChildren();renderCapacityCards(null);$("stall-trends").replaceChildren();$("paging-deltas").replaceChildren();$("paging-source").textContent="Unknown source";
    lastPressureSample=null;pressureRequestFailed=true;updatePressureAge();
    button.disabled=false; $("pressure-refresh").disabled=false;
  }finally{metricsLoading=false}
}
$("metrics-refresh").addEventListener("click",()=>loadMetrics(false));

// A disconnected document is not an offline data store. Drop the live DOM and
// model, invalidate in-flight reads, and require a new online navigation.
function lockDashboard(message="Check your connection and Tailscale, then try again."){
  if(dashboardLocked)return;
  dashboardLocked=true;dashboardEpoch++;connection.stop();
  state.view=null;state.snapshot=null;lastPressureSample=null;missionMapSelection=null;acknowledged=[];savedViews=[];state.query="";state.project="";state.status="";fleetQuery="";fleetProject="";analyticsScope="";
  for(const animation of state.animation||[])animation.cancel();state.animation=null;
  for(const animation of missionMapAnimation)animation.cancel();missionMapAnimation=[];
  if(fleetAnimation){fleetAnimation.cancel();fleetAnimation=null}
  const shell=$("dashboard-shell");shell.hidden=true;shell.replaceChildren();
  $("toast").textContent="";$("toast").classList.remove("visible");
  $("availability-title").textContent="Dashboard unavailable";
  $("availability-message").textContent=message+" No private snapshot, metrics or decisions are available offline.";
  $("availability-screen").hidden=false;
  if(document.visibilityState==="visible")$("availability-title").focus({preventScroll:true});
}
function reconnectDashboard(){if(dashboardLocked&&navigator.onLine!==false&&document.visibilityState==="visible")location.reload()}
window.addEventListener("offline",()=>lockDashboard());
window.addEventListener("online",reconnectDashboard);
window.addEventListener("pagehide",()=>lockDashboard());
window.addEventListener("pageshow",event=>{if(event.persisted)reconnectDashboard()});
// Revalidate before exposing a resumed or restored private document.
document.addEventListener("visibilitychange",()=>{
  if(document.visibilityState==="hidden")lockDashboard();
  else reconnectDashboard();
});

async function init(refresh = false) {
  if(dashboardLocked)return;
  const epoch=dashboardEpoch,preferencesBeforeRefresh=preferenceGeneration;
  const button = $("refresh");
  if (button.disabled) return;
  button.disabled = true;
  try {
    const view=await connection.readJSON("/api/view"+(refresh ? "?refresh=1" : ""), { headers: { Accept: "application/json" }});
    if(epoch!==dashboardEpoch)return;
    if(navigator.onLine===false){lockDashboard();return}
    if(!await hydrateAcknowledgements(view,epoch)||epoch!==dashboardEpoch)return;
    state.view=view;state.snapshot=view.snapshot;
    refreshSavedViews();
    if(state.view.refresh_state==="ready"){
      acknowledged=MissionAttention.reconcile(acknowledged,MissionAttention.derive(state.snapshot,state.view.revision_evidence,Date.now()));
      if(preferencesBeforeRefresh===preferenceGeneration)persistAcknowledgements();
    }
    fillProjectFilter(state.snapshot.projects || []);
    fillStatusFilter(state.snapshot);
    $("project-filter").value = state.project;
    $("status-filter").value = state.status;
    state.project = $("project-filter").value;
    state.status = $("status-filter").value;
    $("refresh-state").textContent = (state.view.refresh_state === "failed" ? "Refresh failed · showing stale last-good snapshot" : state.view.refresh_state === "refreshing" ? "Refresh in progress · showing last-good snapshot" : "Last successful load") + " · "+dateLabel(state.view.last_good_at);
    performance.clearMeasures("mc-render");
    performance.mark("mc-render-start");
    render();
    performance.mark("mc-render-end");
    performance.measure("mc-render","mc-render-start","mc-render-end");
    performance.clearMarks("mc-render-start");performance.clearMarks("mc-render-end");
    $("availability-screen").hidden=true;$("dashboard-shell").hidden=false;
    animateSnapshot();
    connection.start(()=>document.visibilityState==="visible"&&!dashboardLocked,()=>lockDashboard("Private server connection could not be confirmed."));
    if(!refresh)loadMetrics(true);
  } catch (error) {
    if(epoch!==dashboardEpoch)return;
    lockDashboard("Could not load the supplied snapshot. Check the private server and try again.");
    console.error("Mission Control snapshot load failed", error);
  } finally {
    button.disabled = false;
  }
}

$("search").addEventListener("input", (event) => { state.query = event.target.value.trim().toLowerCase(); if (state.snapshot) renderFiltered(); });
$("project-filter").addEventListener("change", (event) => { state.project = event.target.value; if (state.snapshot) renderFiltered(); });
$("status-filter").addEventListener("change", (event) => { state.status = event.target.value; if (state.snapshot) renderFiltered(); });
$("clear-filters").addEventListener("click", () => {
  $("search").value = "";
  $("project-filter").value = "";
  $("status-filter").value = "";
  state.query = ""; state.project = ""; state.status = "";
  if (state.snapshot) renderFiltered();
});

matchMedia("(prefers-reduced-motion: reduce)").addEventListener("change",event=>{
  if(event.matches&&state.animation){for(const animation of state.animation)animation.cancel();state.animation=null;for(const node of document.querySelectorAll(".metric-card,.command-panel,.attention-panel,.timeline li,.attention-item .status-pill")){node.style.removeProperty("opacity");node.style.removeProperty("transform");}}
});
for(const id of ["attention-reason","attention-project","attention-show-ack"]) $(id).addEventListener("change",()=>{if(state.snapshot)renderAttention(projectMap())});
$("refresh").addEventListener("click", () => init(true));
const VIEW_KEY="mission-control.views.v1",LAYOUT_KEY="mission-control.layout.v1";
let layout=MissionViews.settings(null),savedViews=[],viewStorage=true;
{
 const legacyViews=MissionViews.consumeLegacy(browserStorage,VIEW_KEY,MissionViews.normalise);
 savedViews=legacyViews.value;
 if(!legacyViews.available)viewStorage=false;
 if(!legacyViews.cleared)legacyPrivacyWarning=true;
}
try{layout=MissionViews.settings(JSON.parse(browserStorage.getItem(LAYOUT_KEY)||"null"))}
catch{viewStorage=false}
function describeViewStorage(){
  $("views-storage").textContent=legacyPrivacyWarning
   ?"Browser storage could not be fully cleared. Use Clear local data or your browser site-data settings."
   :viewStorage?"Only display layout and opaque acknowledgement fingerprints persist. Named filter views stay in this connected session."
   :"Storage unavailable; all preferences apply to this connected session.";
}
function saveViewPreferences(){
  try{browserStorage.setItem(LAYOUT_KEY,JSON.stringify(layout))}
  catch{viewStorage=false}
  describeViewStorage();
}
function applyLayout(){
  document.body.classList.toggle("density-compact",layout.density==="compact");
  $("view-density").value=layout.density;
  for(const id of MissionViews.panels){
    const section=$(id);const wasHidden=section.hidden;
    section.hidden=layout.hidden.includes(id);
    if(wasHidden&&!section.hidden&&!matchMedia("(prefers-reduced-motion: reduce)").matches&&typeof window.anime?.animate==="function")
      window.anime.animate(section,{opacity:[0.8,1],duration:180,ease:"outQuad"});
    $("toggle-"+id).checked=!layout.hidden.includes(id);
  }
}
function refreshSavedViews(){
  const selected=$("saved-view-select").value;
  const select=$("saved-view-select");select.length=1;
  for(const item of savedViews){const option=el("option","",item.name);option.value=item.name;select.append(option)}
  select.value=savedViews.some(v=>v.name===selected)?selected:"";
  $("load-view").disabled=!select.value||!state.snapshot;
  $("delete-view").disabled=!select.value;
}
function filtersNow(){
  return {query:$("search").value,project:state.project,status:state.status,attentionReason:$("attention-reason").value,attentionProject:$("attention-project").value,showAck:$("attention-show-ack").checked};
}
function setAvailableValue(id,value){
 const select=$(id);
 select.value=[...select.options].some(o=>o.value===value)?value:"";
 return select.value;
}
function loadSavedView(item){
  layout=MissionViews.settings(item.layout);
  const f=MissionViews.filters(item.filters);
  $("search").value=f.query;state.query=f.query.trim().toLowerCase();
  state.project=setAvailableValue("project-filter",f.project);
  state.status=setAvailableValue("status-filter",f.status);
  setAvailableValue("attention-reason",f.attentionReason);
  setAvailableValue("attention-project",f.attentionProject);
  $("attention-show-ack").checked=f.showAck;
  applyLayout();saveViewPreferences();
  if(state.snapshot){renderFiltered();renderAttention(projectMap())}
  $("view-message").textContent="Loaded “"+item.name+"”. Unavailable project/status filters fall back to all.";
}
$("view-density").addEventListener("change",()=>{layout=MissionViews.settings({...layout,density:$("view-density").value});applyLayout();saveViewPreferences()});
for(const id of MissionViews.panels)$("toggle-"+id).addEventListener("change",()=>{
  layout=MissionViews.settings({...layout,hidden:MissionViews.panels.filter(p=>!$("toggle-"+p).checked)});
  applyLayout();saveViewPreferences();
});
$("saved-view-select").addEventListener("change",refreshSavedViews);
$("save-view").addEventListener("click",()=>{
  if(!state.snapshot){$("view-message").textContent="Load a snapshot before saving a view.";return}
  const name=$("view-name").value;
  const result=MissionViews.save(savedViews,name,layout,filtersNow());
  if(!result.ok){$("view-message").textContent="Enter a view name or delete an older view (limit 10).";return}
  savedViews=result.views;saveViewPreferences();refreshSavedViews();
  $("saved-view-select").value=name.trim().slice(0,40);refreshSavedViews();
  $("view-message").textContent="View saved for this connected session.";
});
$("load-view").addEventListener("click",()=>{
  const item=savedViews.find(v=>v.name===$("saved-view-select").value);
  if(item)loadSavedView(item);
});
$("delete-view").addEventListener("click",()=>{
  const name=$("saved-view-select").value;
  savedViews=savedViews.filter(v=>v.name!==name);saveViewPreferences();refreshSavedViews();
  $("view-message").textContent="Session view deleted.";
});
$("reset-layout").addEventListener("click",()=>{layout=MissionViews.settings(null);applyLayout();saveViewPreferences();$("view-message").textContent="Layout reset."});
$("clear-local-data").addEventListener("click",()=>{
  // Invalidate pending preference writes before clearing only this app's keys.
  preferenceGeneration++;ackWriteToken++;acknowledged=[];storedFingerprints=[];savedViews=[];
  const cleared=MissionViews.clearKnown(browserStorage,[ACK_KEY,LEGACY_ACK_KEY,VIEW_KEY,LAYOUT_KEY]);
  acknowledgementStorage=cleared;viewStorage=cleared;legacyPrivacyWarning=!cleared;
  layout=MissionViews.settings(null);applyLayout();
  $("view-name").value="";$("search").value="";$("project-filter").value="";$("status-filter").value="";
  $("attention-project").value="";$("attention-reason").value="";$("attention-show-ack").checked=false;
  state.query="";state.project="";state.status="";
  refreshSavedViews();describeViewStorage();
  if(state.snapshot){renderFiltered();renderAttention(projectMap())}
  $("view-message").textContent=cleared?"Local preferences cleared. No source observations were changed.":"Could not clear all browser storage. Use browser site-data settings.";
});
function goToSection(id){
  if(layout.hidden.includes(id)){
    layout=MissionViews.settings({...layout,hidden:layout.hidden.filter(p=>p!==id)});
    applyLayout();saveViewPreferences();
  }
  const section=$(id);if(!section)return;
  for(const link of document.querySelectorAll(".nav-link")){
    const active=link.getAttribute("href")==="#"+id;
    link.classList.toggle("active",active);
    if(active)link.setAttribute("aria-current","location");else link.removeAttribute("aria-current");
  }
  const focus=section.querySelector("h1,h2")||section;
  focus.setAttribute("tabindex","-1");focus.focus({preventScroll:true});
  section.scrollIntoView({block:"start",behavior:"instant"});
}
for(const link of document.querySelectorAll('.nav-link,a[href="#pressure-trends"]')){
  link.addEventListener("click",event=>{
    const id=link.getAttribute("href")?.slice(1);
    if(id&&$(id)){event.preventDefault();goToSection(id)}
  });
}
document.addEventListener("keydown",event=>{
  if(dashboardLocked)return;
  if(event.defaultPrevented||event.repeat||event.ctrlKey||event.metaKey)return;
  const target=event.target;
  if(target instanceof Element&&target.matches("input,select,textarea,button,[contenteditable]"))return;
  if(event.key==="/"&&!event.altKey){event.preventDefault();$("search").focus();$("search").scrollIntoView({block:"center"});return}
  if(event.altKey&&event.shiftKey){
    const sections={Digit1:"overview",Digit2:"attention-panel",Digit3:"evidence",Digit4:"reviews",Digit5:"tasks",Digit6:"milestones",Digit7:"system-pressure",Digit8:"view-settings",Digit9:"decisions"};
    const id=sections[event.code];if(id){event.preventDefault();goToSection(id)}
  }
});
applyLayout();refreshSavedViews();saveViewPreferences();

if(navigator.onLine===false||document.visibilityState==="hidden")lockDashboard();else init();
