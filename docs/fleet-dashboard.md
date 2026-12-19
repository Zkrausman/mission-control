# Fleet dashboard

FLEET-490 reorganizes the existing dashboard into Overview, Inbox, Activity and System. The interface uses the existing read-only snapshot, local metrics and friction endpoints. Friction dispositions remain in the local workflow.

## Evidence

- Service cards show observed work status and source age. CI requires a fresh project head and fresh exact-head evidence.
- Active Services counts projects with fresh in-progress work. Unclassified projects are shown as incomplete coverage.
- PR counts describe supplied observations. Merges use the UTC day.
- Attention combines returned untriaged friction rows with observed, unacknowledged blockers and pending decisions. The snapshot has no exhaustive blocker coverage, so the combined count is qualified with `+`.
- System Health describes fresh local headroom observations and snapshot freshness. Missing or stale evidence remains unavailable or stale.
- Historical records and optional panels remain available in collapsed sections. Existing fragment links and browser preferences continue to work.

## Synthetic acceptance

Run the focused checks from the repository root.

```sh
node --test tests/fleet-dashboard.test.cjs tests/mobile-nav.test.cjs tests/friction-inbox.test.cjs
go test ./internal/dashboard -run '^TestFleetDashboardEntryPoint$' -count=1
node tests/fleet-dashboard-browser.cjs
```

The browser check uses a local Chrome installation and synthetic fixtures. Set `CHROME_BIN` if Chrome is installed elsewhere. Screenshots are written to a temporary directory or to `DASHBOARD_SCREENSHOT_DIR` when set. The check covers 1280px and 390px layouts, keyboard navigation, disclosures, filtering, incomplete and paginated friction, and disconnection.
