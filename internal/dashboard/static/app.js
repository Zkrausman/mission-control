"use strict";

const STALE_AFTER_MS = 24 * 60 * 60 * 1000;
const state = { snapshot: null, query: "", project: "", status: "" };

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
  if (["passed", "approved", "done"].includes(status)) return "status-good";
  if (["failed", "changes_requested", "stalled"].includes(status)) return "status-bad";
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
  return new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeStyle: "short" }).format(date);
}

function projectMap() {
  return new Map((state.snapshot.projects || []).map((project) => [project.id, project]));
}

function fillProjectFilter(projects) {
  const select = $("project-filter");
  for (const project of projects) {
    const option = el("option", "", project.name);
    option.value = project.id;
    select.append(option);
  }
}

function fillStatusFilter(snapshot) {
  const values = new Set();
  for (const list of [snapshot.evidence || [], snapshot.reviews || [], snapshot.tasks || []]) {
    for (const item of list) values.add(item.status || "unknown");
  }
  const select = $("status-filter");
  [...values].sort().forEach((value) => {
    const option = el("option", "", titleCase(value));
    option.value = value;
    select.append(option);
  });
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
    top.append(el("span", "project-name", project.name));
    card.append(top);
    card.append(el("p", "project-description", project.description || "No description supplied"));
    const signals = el("div", "project-signals");
    const evidenceCount = (state.snapshot.evidence || []).filter((item) => item.project_id === project.id).length;
    const reviewCount = (state.snapshot.reviews || []).filter((item) => item.project_id === project.id).length;
    signals.append(el("span", "", "Signals "), el("b", "", String(evidenceCount)));
    signals.append(el("span", "", "Reviews "), el("b", "", String(reviewCount)));
    card.append(signals);
    root.append(card);
  }
}

function recordMatches(record, project, type, extra) {
  const haystack = [record.title, record.name, project?.name, project?.description, record.provenance?.source, record.provenance?.reference].join(" ").toLowerCase();
  return (!state.project || record.project_id === state.project) &&
    (!state.status || record.status === state.status) &&
    (!state.query || haystack.includes(state.query)) &&
    (!extra || extra(record));
}

function emptyState(title, detail) {
  const node = el("div", "empty");
  node.append(el("strong", "", title), el("span", "", detail));
  return node;
}

function renderEvidence(projects) {
  const root = $("evidence-rows");
  root.replaceChildren();
  const items = (state.snapshot.evidence || []).filter((item) => recordMatches(item, projects.get(item.project_id), "evidence"));
  $("evidence-total").textContent = String(items.length);
  if (!items.length) return root.append(emptyRow(6, "No matching CI or test evidence", "Unknown stays visible when a record has no status or timestamp."));
  for (const item of items) {
    const row = document.createElement("tr");
    cell(row, item.name, "primary-cell");
    cell(row, projects.get(item.project_id)?.name || "Unknown");
    cell(row, titleCase(item.kind));
    cell(row, statusPill(item.status));
    const fresh = freshness(item.observed_at);
    cell(row, el("span", `freshness ${fresh.className}`, `${fresh.label} · ${dateLabel(item.observed_at)}`));
    cell(row, provenance(item.provenance));
    root.append(row);
  }
}

function renderReviews(projects) {
  const root = $("review-rows");
  root.replaceChildren();
  const items = (state.snapshot.reviews || []).filter((item) => recordMatches(item, projects.get(item.project_id), "reviews"));
  $("review-total").textContent = String(items.length);
  if (!items.length) return root.append(emptyRow(5, "No matching reviews supplied", "Review status comes only from this snapshot."));
  for (const item of items) {
    const row = document.createElement("tr");
    cell(row, item.title, "primary-cell");
    cell(row, projects.get(item.project_id)?.name || "Unknown");
    cell(row, statusPill(item.status));
    const fresh = freshness(item.observed_at);
    cell(row, el("span", `freshness ${fresh.className}`, `${fresh.label} · ${dateLabel(item.observed_at)}`));
    cell(row, provenance(item.provenance));
    root.append(row);
  }
}

function renderTasks(projects) {
  const root = $("task-rows");
  root.replaceChildren();
  const items = (state.snapshot.tasks || []).filter((item) => recordMatches(item, projects.get(item.project_id), "tasks", (record) => ["stalled", "awaiting_owner"].includes(record.status)));
  $("task-total").textContent = String(items.length);
  if (!items.length) return root.append(emptyRow(5, "No matching stalled or awaiting-owner tasks", "Only explicitly supplied task states appear here."));
  for (const item of items) {
    const row = document.createElement("tr");
    cell(row, item.title, "primary-cell");
    cell(row, projects.get(item.project_id)?.name || "Unknown");
    cell(row, statusPill(item.status));
    const timestamp = item.stalled_since || item.updated_at;
    const fresh = freshness(timestamp);
    cell(row, el("span", `freshness ${fresh.className}`, `${fresh.label} · ${dateLabel(timestamp)}`));
    cell(row, provenance(item.provenance));
    root.append(row);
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
  return el("span", "provenance", `${source} · ${reference}`);
}

function render() {
  const snapshot = state.snapshot;
  const projects = projectMap();
  const timestamp = snapshot.generated_at;
  $("generated-at").textContent = dateLabel(timestamp);
  const snapshotAge = freshness(timestamp);
  $("snapshot-label").textContent = snapshotAge.className === "unknown" ? "SNAPSHOT AGE UNKNOWN" : `${snapshotAge.label.toUpperCase()} SNAPSHOT`;
  $("snapshot-dot").className = `state-dot ${snapshotAge.className}`;
  $("project-count").textContent = String((snapshot.projects || []).length);
  $("evidence-count").textContent = String((snapshot.evidence || []).length);
  $("review-count").textContent = String((snapshot.reviews || []).length);
  $("task-count").textContent = String((snapshot.tasks || []).filter((item) => ["stalled", "awaiting_owner"].includes(item.status)).length);
  renderProjects();
  renderEvidence(projects);
  renderReviews(projects);
  renderTasks(projects);
}

function showError(message) {
  const toast = $("toast");
  toast.textContent = message;
  toast.classList.add("visible");
}

async function init() {
  try {
    const response = await fetch("/api/snapshot", { headers: { Accept: "application/json" }, cache: "no-store" });
    if (!response.ok) throw new Error(`Snapshot request returned ${response.status}`);
    state.snapshot = await response.json();
    fillProjectFilter(state.snapshot.projects || []);
    fillStatusFilter(state.snapshot);
    render();
  } catch (error) {
    showError("Could not load the supplied snapshot. Check the local server output.");
    console.error("Mission Control snapshot load failed", error);
  }
}

$("search").addEventListener("input", (event) => { state.query = event.target.value.trim().toLowerCase(); if (state.snapshot) render(); });
$("project-filter").addEventListener("change", (event) => { state.project = event.target.value; if (state.snapshot) render(); });
$("status-filter").addEventListener("change", (event) => { state.status = event.target.value; if (state.snapshot) render(); });
$("clear-filters").addEventListener("click", () => {
  $("search").value = "";
  $("project-filter").value = "";
  $("status-filter").value = "";
  state.query = ""; state.project = ""; state.status = "";
  if (state.snapshot) render();
});

init();
