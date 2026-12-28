// The reconciler decides which directories need rotation and when to compact.
// Token counts give context only, including for partially upgraded producers.
export function queueAlerts(view) {
  const alerts = [];
  if (view?.schema !== "fleet.runtime_queue_view.v1") return alerts;
  const rotate = view.unmanaged_rotate_now_count;
  const stale = view.stale_executing_tickets_count;
  const tokens = view.upper_mgmt_context_tokens;
  if (view.quota_paused === true) {
    alerts.push({tone: "bad", label: "Quota paused"});
  }
  if (Number.isSafeInteger(rotate) && rotate > 0) {
    alerts.push({tone: "warn", label: `Rotate ${rotate} unmanaged ${rotate === 1 ? "directory" : "directories"} · 55M+ tokens`});
  }
  if (Number.isSafeInteger(stale) && stale > 0) {
    alerts.push({tone: "warn", label: `${stale} stale executing ${stale === 1 ? "ticket" : "tickets"}`});
  }
  if (view.upper_mgmt_compact_due === true) {
    const usage = Number.isSafeInteger(tokens) && tokens >= 0 ? " · " + tokens.toLocaleString("en-US") + " tokens" : "";
    alerts.push({tone: "warn", label: "Coordinator compaction due" + usage});
  }
  return alerts;
}
