"use strict";
(() => {
  const card = document.getElementById("gelt-fleet");
  const text = (tag, value, style = "") => {
    const el = document.createElement(tag);
    el.className = style;
    el.textContent = value;
    return el;
  };
  const counts = values => Object.entries(values || {}).map(([name, n]) => n + " " + name).join(" · ");
  function render(view) {
    if (view.State !== "ready") {
      card.textContent = "Gelt Fleet: " + (view.State === "disconnected" ? "Not connected" : "Unavailable (invalid snapshot)");
      return;
    }
    const heading = text("div", "", "gelt-heading");
    heading.append(text("h3", "Gelt Fleet"), text("span", view.Mode, "fleet-chip"));
    for (const label of [view.Stale && "STALE", view.Gap && "GAP", view.Counts?.halted && "HALTED"]) {
      if (label) heading.append(text("span", label, "fleet-chip tone-warn"));
    }
    const age = view.Age ? view.Age + " ago" : "Unavailable";
    const figures = text("div", "", "gelt-figures");
    function metric(label, value) {
      const block = document.createElement("div");
      block.append(text("span", label), text("strong", value || "Unavailable"));
      figures.append(block);
    }
    metric("Shadow equity · USD", view.Equity);
    metric("Worst strategy drawdown", view.WorstDrawdown && view.WorstDrawdown + "%");
    card.replaceChildren(heading, text("p", "Local export · Oldest observation " + age), figures,
      text("p", "Portfolio drawdown unavailable"),
      text("p", "Stages · " + (counts(view.Stages) || "Unavailable")));
    if (view.Counts) card.append(text("p", "Book status · " + counts(view.Counts)));
    card.append(text("p", view.Events ? "Latest transitions" : "Transitions unavailable"));
    for (const event of view.Events || []) card.append(text("div", event, "gelt-event"));
  }
  let request = 0;
  async function refresh() {
    const id = ++request;
    try {
      const response = await fetch("/api/gelt-fleet", {cache:"no-store", redirect:"error"});
      if (!response.ok) throw new Error();
      const view = await response.json();
      if (id === request) render(view);
    } catch {
      if (id === request) card.textContent = "Gelt Fleet: Unavailable";
    }
  }
  document.getElementById("refresh").addEventListener("click", refresh);
  refresh();
  setInterval(() => { if (!document.hidden) refresh(); }, 60000);
  document.addEventListener("visibilitychange", () => { if (!document.hidden) refresh(); });
})();
