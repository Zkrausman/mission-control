"use strict";
const test = require("node:test");
const assert = require("node:assert/strict");
const api = import("../internal/dashboard/static/queue-alerts.js");
const demo = require("../frontend/fixtures/synthetic-extras.json")["/api/queue-view"];
const legacy = {schema: demo.schema};
const healthy = {...legacy, quota_paused: false, unmanaged_rotate_now_count: 0,
  stale_executing_tickets_count: 0, upper_mgmt_context_tokens: 299999, upper_mgmt_compact_due: false};

test("both overviews use only the four reconciler signals", async () => {
  const {queueAlerts} = await api;
  const expected = [
    {tone:"bad", label:"Quota paused"},
    {tone:"warn", label:"Rotate 2 unmanaged directories · 55M+ tokens"},
    {tone:"warn", label:"1 stale executing ticket"},
    {tone:"warn", label:"Coordinator compaction due · 300,000 tokens"}
  ];
  assert.deepEqual(queueAlerts(demo), expected);
  for (const view of [legacy, healthy, {state:"unset"}, {...demo, schema:"other"},
    {...healthy, upper_mgmt_context_tokens:300000}, {...legacy, quota_paused:"true",
      unmanaged_rotate_now_count:"2", stale_executing_tickets_count:-1, upper_mgmt_compact_due:1}]) {
    assert.deepEqual(queueAlerts(view), []);
  }
  for (const [i, change] of [
    {quota_paused:true}, {unmanaged_rotate_now_count:2}, {stale_executing_tickets_count:1},
    {upper_mgmt_context_tokens:300000, upper_mgmt_compact_due:true}
  ].entries()) {
    const active = {...healthy, ...change};
    for (const view of [healthy, active, healthy, active, legacy]) {
      assert.deepEqual(queueAlerts(view), view === active ? [expected[i]] : []);
    }
  }
});

test("partial producers never need to supply token usage to raise a flag", async () => {
  const {queueAlerts} = await api;
  assert.deepEqual(queueAlerts({...legacy, upper_mgmt_compact_due:true, unmanaged_rotate_now_count:1,
    stale_executing_tickets_count:2}).map(a=>a.label), [
    "Rotate 1 unmanaged directory · 55M+ tokens", "2 stale executing tickets", "Coordinator compaction due"
  ]);
});
