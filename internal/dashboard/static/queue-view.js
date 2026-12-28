import {queueAlerts} from "./queue-alerts.js";
(() => {
  const panel = document.getElementById("queue-view");
  function element(tag, text, style = "") {
    const el = document.createElement(tag);
    el.textContent = text;
    el.className = style;
    return el;
  }
  const badge = (label, tone = "neutral") => element("span", label, "fleet-chip tone-" + tone);
  const words = value => value.replaceAll("_", " ");

  function fallback(message) {
    const link = element("a", "Linear snapshot · Ticket sequence");
    link.href = "#ticket-sequence";
    panel.replaceChildren("Merge queue · " + message + " · Using ", link);
  }
  function render(view) {
    if (view.schema !== "fleet.runtime_queue_view.v1") {
      fallback(view.state === "unset" ? "Runtime view disabled" : "Runtime view unavailable");
      return;
    }
    const heading = element("div", "", "queue-row");
    heading.append(element("h3", "Merge queue"), badge(view.mode),
      badge(view.ready_unblocked_count + " ready and unblocked"));
    const observed = element("time", "Reconciler snapshot · " + new Date(view.generated_at).toLocaleString());
    observed.dateTime = view.generated_at;
    panel.replaceChildren(heading, observed);
    const alerts = queueAlerts(view);
    if (alerts.length) {
      const row = element("div", "", "queue-row");
      row.setAttribute("role", "status");
      row.setAttribute("aria-label", "Queue alerts");
      row.append(...alerts.map(({label, tone}) => badge(label, tone)));
      panel.append(row);
    }
    if (view.merge_queue_halted) {
      const alert = element("p", "Merge queue halted · " + view.halt_reason, "tone-bad");
      alert.setAttribute("role", "alert");
      panel.append(alert);
    }
    if (!view.open_prs.length) panel.append(element("p", "No open PRs reported"));
    for (const pr of view.open_prs) {
      const row = element("div", "", "queue-row");
      row.append(element("strong", pr.repo.split("/")[1] + " #" + pr.pr),
        badge(pr.ci_green ? "CI green" : "CI not green", pr.ci_green ? "good" : "warn"),
        badge("Bot · " + words(pr.bot), pr.bot === "findings" ? "bad" : "neutral"),
        badge("Paths · " + words(pr.path_check), pr.path_check === "ok" ? "good" : "warn"));
      panel.append(row);
    }
  }
  let request = 0;
  async function refresh() {
    const id = ++request;
    try {
      const response = await fetch("/api/queue-view", {cache:"no-store", redirect:"error"});
      if (!response.ok) throw new Error();
      const view = await response.json();
      if (request === id) render(view);
    } catch {
      if (request === id) fallback("Runtime view unavailable");
    }
  }
  document.getElementById("refresh").addEventListener("click", refresh);
  document.addEventListener("visibilitychange", () => { if (!document.hidden) refresh(); });
  setInterval(() => { if (!document.hidden) refresh(); }, 60000);
  refresh();
})();
