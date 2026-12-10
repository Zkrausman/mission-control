# Mission Control

Mission Control is a local-first, read-only engineering operations cockpit. It brings project delivery signals, exact-head CI and test evidence, reviews, owner-supplied task history, and the work that needs attention into one responsive view.

Optional data source: [generic knowledge usage aggregates](docs/knowledge-usage.md).

![Mission Control cockpit showing explicitly labeled synthetic projects, an exact-head evidence matrix, an attention inbox, disabled system pressure panel, and project provenance](docs/cockpit-demo.png)

*Screenshot of the bundled synthetic demonstration with local metrics disabled. No real project or account data is shown.*

[React/Material migration preview and parity gates](frontend/README.md) (isolated; the installed dashboard is unchanged).

The dashboard accepts one explicitly supplied JSON snapshot. It does not discover repositories, run commands, connect to accounts, or send snapshot contents anywhere. An optional CLI command imports bounded metadata from explicitly named public GitHub repositories. The dashboard itself remains local.

Optional managed Linux feature: [cooperative resource coordination and private job history](docs/resource-coordination.md).

## Run the synthetic demo

Requires Go 1.26 or newer.

```sh
go run ./cmd/mission-control validate --snapshot fixtures/demo.json
go run ./cmd/mission-control serve --snapshot fixtures/demo.json
```

Open [http://127.0.0.1:8080](http://127.0.0.1:8080). The server binds only to a loopback IP. Pass another explicit snapshot path to view your own exported data:

```sh
go run ./cmd/mission-control validate --snapshot ./delivery-snapshot.json
go run ./cmd/mission-control serve --snapshot ./delivery-snapshot.json --addr 127.0.0.1:8090
```

Each input is a regular file capped at 1 MiB. The server loads it at startup. Refresh snapshot rereads only that configured file, once per request with a one-second cooldown and one read in flight. Invalid or missing replacements leave the last validated snapshot visible and marked stale. Replace the input atomically; the server never writes it. The web server exposes only the embedded dashboard and the supplied snapshot API. It does not serve arbitrary files or execute programs.

## M5 · Multiple explicit health inputs

Pass `--snapshot` up to five times to combine owner-supplied local project observations and separately exported public GitHub metadata. For example:

```sh
go run ./cmd/mission-control serve --snapshot ./delivery-snapshot.json --snapshot ./github-snapshot.json
```

Each input must validate independently, project and record IDs must be unique across inputs, and synthetic and non-synthetic data cannot be mixed. The combined limits remain 50 projects and 250 records per collection. The oldest supplied generation time determines combined snapshot age; a missing timestamp remains unknown. Project-level `observed_at` and `provenance` are optional and shown separately from individual check timestamps. GitHub project observations are timestamped when the public branch reference was read. Refresh rereads the same bounded input list, retaining all previous valid observations if any input fails. The server does not request GitHub or transmit local snapshots.

## M2 · Public GitHub metadata

The optional `github-snapshot` command fetches public repository metadata, the default-branch head SHA, up to 10 recent workflow runs, up to 10 open pull requests, and up to 100 reviews for each returned pull request. It accepts only explicitly supplied `OWNER/NAME` values, up to five repositories per call. It makes bounded `GET` requests to `api.github.com`, sends no authorization header, refuses private or unavailable repositories, does not follow redirects, and never reads repository files or writes to GitHub. Responses are capped at 256 KiB each. Snapshot JSON is written to standard output for you to save or pipe explicitly:

```sh
go run ./cmd/mission-control github-snapshot --repository Zkrausman/mission-control > github-snapshot.json
go run ./cmd/mission-control validate --snapshot github-snapshot.json
go run ./cmd/mission-control serve --snapshot github-snapshot.json
```

This adapter is read-only and unauthenticated. Its automated tests use synthetic JSON fixtures and an in-memory HTTP transport. A separate live smoke check successfully imported an actual public snapshot from this repository and validated it. GitHub public rate limits apply; the adapter does not retry or request account access.

## Snapshot format

See [`fixtures/demo.json`](fixtures/demo.json) for a complete synthetic example. Version 1 includes four original collections: `projects`, `evidence`, `reviews`, and `tasks`. Each record has a stable generic ID, project ID, explicit status, and provenance (`source`, plus an optional reference). Evidence kinds are `ci` and `test`; evidence statuses are `passed`, `failed`, `running`, `pending`, `skipped`, `neutral`, `cancelled`, and `unknown`; review statuses are `approved`, `changes_requested`, `pending`, and `unknown`; task statuses are `open`, `in_progress`, `stalled`, `awaiting_owner`, `done`, and `unknown`. Timestamps use RFC3339. Missing observation timestamps or explicit `unknown` statuses stay visible as unknown. Evidence older than 24 hours is labeled stale by the browser; this age is a display rule, not a claim about whether a check is still valid.

The decoder rejects unknown JSON fields, duplicate IDs, invalid statuses or references, malformed or future timestamps, absolute filesystem paths, credential-like strings, oversized files, and collections beyond 50 projects or 250 records of each other type. Keep supplied records generic and remove private project names, paths, credentials, and other sensitive details before importing. The synthetic fixture contains no live telemetry. The Go implementation has no third-party dependencies. The local browser bundle includes Anime.js 4.2.2 (MIT), pinned to the official npm release and served from embedded assets. See [third-party notices](THIRD_PARTY.md).

## M3 · Evidence and history

A project may supply a full 40-character lowercase `head_sha`; a CI or test record may supply the SHA it actually checked. The view shows the reported outcome separately from the head status. Historical or unverified evidence always has unknown current-head status even when its reported result passed. A matching outcome is a per-record observation, not a merge or release decision.

Task records may include up to 25 owner-supplied history events in strictly increasing timestamp order. Each records a status, RFC3339 timestamp, provenance and optional note. The latest event must match the current status, update timestamp and provenance. No private chat or task-system data is discovered. The dashboard shows all task statuses and the summary counts only stalled and awaiting-owner tasks. History is supplied by the owner rather than synthesized or automatically persisted.

`GET /api/view` is the versioned JSON representation used by the human view, including the input snapshot, revision interpretation, refresh state, last attempt and last good timestamps, and stale flag. `GET /api/view?refresh=1` requests one bounded reload. `GET /api/snapshot` returns the last validated input alone for compatibility. An unchanged or old snapshot remains stale according to its own generated timestamp.

## M4 · Operations cockpit

The overview shows an exact-head health matrix, attention queue of explicitly failed checks, requested changes and blocked/awaiting-owner tasks, recent timestamped observations, project cards and a source/freshness drilldown. The synthetic demo is marked explicitly. Source links are limited to GitHub workflow run and pull request references; all other provenance remains text. Animations run on snapshot load or refresh only and respect reduced-motion preferences. The dashboard uses local static assets and does not contact a CDN.

## M6 · Delivery milestones and dependencies

A snapshot can also provide up to 100 `milestones`, each with a stable ID, project ID, title, status, observation timestamp, optional RFC3339 due date, provenance, up to 25 history events and up to 12 explicit prerequisite IDs (`depends_on`). Dependencies must refer to other milestones in the same validated input, cannot repeat or form cycles, and are never inferred. The latest history event must match the current observation. Milestones are ordered by their supplied due dates and have expandable delivery history. The map draws declared prerequisite arrows, displaying at most 100 edges at once and indicating when more exist.

The operator maintains the persistent input file; Mission Control neither creates milestones nor writes history. A later refresh reads the updated file, while restarting the server restores the observations already stored in that file.

## M7 · Local attention inbox

The inbox distinguishes current-head failures, owner decisions, stalled work, requested review changes and timestamped observations older than 24 hours. Unknown timestamps are not called stale. Filter by reason or project. Acknowledgements are retained in this browser only (up to 500 issue identities), and can be restored with **Show acknowledged**. A changed observation timestamp or revision is a new issue; an issue removed by a successfully loaded snapshot loses its acknowledgement if it later returns. No upstream status is changed, and acknowledgements are never sent to the server or GitHub.

## M8 · Opt-in local system pressure

The dashboard can sample aggregate local OS resource pressure without process inspection, command execution or system changes:

```sh
go run ./cmd/mission-control serve --snapshot fixtures/demo.json --system-metrics
```

Metrics are disabled by default and served only through the local `/api/system-metrics` endpoint. On Linux, CPU busy uses deltas of aggregate counters, RAM used uses total minus available memory, root-disk pressure uses total minus available filesystem capacity, and GPU busy is the mean of readable supported DRM device busy counters (at most eight indices). Unsupported or unavailable values remain unknown. A second sample is needed for CPU; samples are cached for two seconds. The reported GPU value covers readable supported devices only. Other operating systems report unavailable values. The panel explicitly labels real local OS samples even when the project snapshot is synthetic; metrics are never written to the project snapshot or transmitted by Mission Control.

## M9 · Saved views and keyboard navigation

The **Saved views & layout** panel provides comfortable or compact density, optional visibility controls for the system pressure, project cards, recent observations, stall trends and milestones panels, and up to ten named views containing the selected layout, record filters and inbox filters. Display layout preferences are stored on the current browser. Named views, including names, search terms and project filters, now remain only in the currently connected document; deleting a view or resetting the layout does not change any project data. Loading a saved filter that is absent from the current input falls back to all.

Use `/` to focus record search, or `Alt+Shift+1` through `Alt+Shift+9` to navigate the sidebar sections. Shortcuts avoid form controls and ordinary Tab navigation remains available. Navigating to a hidden section reveals it. Closed task and milestone histories create their event elements only when expanded to bound initial DOM work.

## M10 · Private phone access via Tailscale Serve

The default listener and HTTP authority checks remain loopback-only. To use a trusted **local reverse proxy**, explicitly allow its exact lowercase DNS hostname and port. Up to five distinct authorities may be specified. Wildcards, URL schemes, paths, credentials, IP address authorities, shorthand names and missing/invalid ports are rejected. Requests still need an exact matching Host authority and local TCP peer; forwarded headers are ignored. This is an authority check, not application authentication. The reverse proxy and your existing tailnet access policy must restrict access to the intended devices.

For a phone already on the same authorized tailnet, use a separate HTTPS port and substitute your actual device DNS name locally. The following names and ports are generic examples.

1. Inspect existing Serve mappings with `tailscale serve status`. Choose an unused HTTPS port, for example 8443. Do not replace an existing mapping.
2. Start Mission Control on its loopback HTTP port, allowlisting the exact HTTPS authority:

   ```sh
   go run ./cmd/mission-control serve --snapshot fixtures/demo.json --addr 127.0.0.1:8080 --proxy-authority mission-control.example.ts.net:8443
   ```

3. As the owner, if HTTPS Serve is already available under your tailnet policy, start just the selected private Serve mapping:

   ```sh
   tailscale serve --bg --https=8443 http://127.0.0.1:8080
   tailscale serve status
   ```

4. On the authorized phone, open `https://mission-control.example.ts.net:8443/` using your actual hostname. The HTTPS connection terminates at Tailscale Serve and the dashboard stays on loopback HTTP. Use the separate port even if another service uses 443.
5. To remove only this example mapping when finished, use `tailscale serve --https=8443 off` after checking that the mapping is yours.

Do not use Funnel, a public listener, or a wildcard authority. If Serve requests a permissions or tailnet HTTPS policy change, stop and let the tailnet owner decide. Mission Control does not configure Tailscale, change access policy, or add authentication. The setup commands follow the [official Tailscale Serve CLI reference](https://tailscale.com/docs/reference/tailscale-cli/serve).

## M11 · Owner decision inbox

The optional `decisions` collection supports up to 100 explicit owner asks. Each has a stable record ID, project ID, title, rationale, scope, observed status (`pending`, `approved`, `declined`, or `completed`), optional observation timestamp, and provenance. States describe the supplied observation only. The inbox never submits an approval, executes an action or infers an outcome.

An optional `approval_url` can link to an existing official GitHub pull request or Actions run supplied by the operator. Only the exact HTTPS page forms are accepted; query strings, fragments, other domains and arbitrary action URLs are rejected. Mission Control does not contact these URLs to confirm existence or authorization. The operator supplies the actual existing page, and any opening or approval occurs separately in the official interface. The synthetic fixture intentionally contains no approval links. Find the inbox through the sidebar or `Alt+Shift+9`.

## M12 · Linux pressure-stall trends and paging

The existing `--system-metrics` opt-in also enables read-only system-wide CPU, memory and I/O PSI. Kernel `some` and supported `full` percentages use the native 10/60/300-second windows. CPU full is undefined at the system level and is shown as unavailable. Each request reads only fixed bounded Linux aggregate files; no PSI triggers are registered or written.

Recent manual samples are retained only in memory (at most 30 points, ten minutes). Charts show actual sample times and break lines across missing values or gaps over 60 seconds. Swap pages in/out and major page faults are monotonic `/proc/vmstat` counter deltas across comparable samples no more than 60 seconds apart; first readings, unavailable counters and resets are unknown. A cached response is reused for two seconds. The browser labels readings stale after 15 seconds and never treats stale advice as current.

Heavy-job readiness is advisory only. Caution triggers on CPU some avg10 ≥20%, memory some ≥5%, I/O some ≥10%, memory full ≥1%, I/O full ≥2%, or observed swap activity. Missing required PSI or swap deltas yields unknown unless a known caution already applies. Low observed pressure is not a guarantee of capacity or permission to start work. No job is launched, queued or approved.

See [Linux kernel PSI documentation](https://docs.kernel.org/accounting/psi.html) for the definitions of the native stall windows.

## M13 · Durable local deployment kit (Linux)

The direct `serve` command remains available. For a restartable local deployment, initialize a private state directory from a validated snapshot and a binary built at a known checkout. The kit copies and SHA-256 pins that executable; it also records the source revision and whether the checkout was modified. All state stays outside the repository.

```sh
go build -trimpath -buildvcs=true -o ./mission-control ./cmd/mission-control
./mission-control local init --snapshot ./delivery-snapshot.json
```

The default directory is `~/.local/state/mission-control` (0700); `--state-dir` selects another private directory. Initialization refuses an existing directory. For an already-authorized private Serve mapping, add the exact `--proxy-authority` and fixed loopback `--addr` to the init command. Add `--system-metrics` only if desired. No Tailscale configuration is created or changed.

Use the pinned executable for subsequent operations:

```sh
~/.local/state/mission-control/mission-control local start
~/.local/state/mission-control/mission-control local status
~/.local/state/mission-control/mission-control local stop
```

Start launches only the verified pinned binary, detached from the current terminal, and waits for its private Unix control socket. Status reports running/stopped and the binary pin. Stop contacts that socket; it does not kill a process by a potentially reused PID or expose control over HTTP. The worker lock prevents duplicate instances. Logs are kept at `server.log` in the private directory. This is a manual restart kit; it does not install a system service or automatically restart after reboot.

To change observations safely:

```sh
~/.local/state/mission-control/mission-control local replace --snapshot ./next-snapshot.json
~/.local/state/mission-control/mission-control local rollback
```

Replacement validates before writing, preserves the previous validated bytes, then atomically renames a synced private snapshot. A rejected candidate does not change either snapshot. Rollback restores the previous valid snapshot (including when the active file is corrupt); the dashboard reads the new state on its next **Refresh snapshot** or restart. Every managed startup/refresh rechecks the private directory and the opened
file’s regular-file type, private mode and owner on Linux; only the same
validated loader is used. The server's in-memory last-good behavior is unchanged.

For an intentional binary version upgrade, build the desired clean revision, initialize a new explicit state directory using the last validated snapshot and desired loopback settings, stop the old worker, verify the new worker, and retain old state until accepted. The kit never performs an automatic binary or configuration upgrade.

## M14 · Live mission map

The map shows the loaded snapshot as interactive project lanes, supplied milestone nodes, and the latest dated CI/test observation (or one explicitly undated observation if all are undated) for each project. Select a node by mouse or keyboard (Enter/Space) to inspect its source, observation age, exact-head interpretation and explicitly named prerequisites. Dotted edges show project membership; solid arrows represent only declared milestone prerequisite relationships. No project dependency is inferred from names or activity. The map displays up to five projects per page and three milestone nodes per project, reporting omitted nodes and prerequisite edges. Full records remain available in the existing tables.

The map updates when the snapshot is refreshed; its short Anime.js reveal reflects the view update and is disabled under reduced motion. Missing observations remain unknown. It is a read-only map with no automatic dispatch or command actions.

## Checks

```sh
go test -race ./...
go build ./...
go vet ./...
node --test tests/*.test.cjs
go build -o /tmp/mission-control-test ./cmd/mission-control
python3 tests/local-deploy-smoke.py /tmp/mission-control-test  # Linux
```

The same Go checks run in GitHub Actions. See [local acceptance evidence](ACCEPTANCE.md) for browser and bounded-fixture results.

## M15 · Delivery analytics

Optional `pull_requests` (up to 250 per snapshot) contain unique record IDs,
project IDs, titles, explicit status (`open`, `merged`, `closed`, `unknown`),
provenance, and optional RFC3339 `opened_at`, `review_requested_at`,
`reviewed_at`, and `merged_at`. CI evidence may include explicit
`queued_at` and `started_at` timestamps. Missing timestamps do not imply
zero wait. The dashboard shows sample medians, dated supplied mergers,
reported CI/test outcome counts by UTC observation day, and recurring blocked
episodes in supplied task/milestone histories. Unknown observations never
establish a resumed episode. The public GitHub adapter does not claim to
provide complete historical PR or CI timing coverage; supply lifecycle
observations explicitly. All scope and provenance remain local.

## M16 · Fleet timeline

The chronological fleet timeline combines supplied milestone and task
histories, reported CI/test failures (including historical revisions),
owner decision observations, and dated or undated PR merges. It shows
newest first by actual timestamp, groups by UTC day, and separates unknown
dates. Project, type and text filters work locally; each page displays up
to 25 events with the matching total. Source references and validated
existing official GitHub page links accompany observations. These are
supplied evidence, not independent factual verification or a complete
activity feed. No approval actions, private chat ingestion, external
ledger, project-data background polling or work dispatch are introduced.

## M17 · Installable private web app

Open the existing private HTTPS Serve URL while your phone is connected to
the private tailnet (no Funnel). On Android, use Chrome's install option in
the browser menu or the dashboard's Install control when offered. On iPhone,
use Safari's Share menu to add the page to your Home Screen and enable
**Open as Web App** when offered. The icon opens the dashboard in standalone
mode. The [Android instructions](https://support.google.com/chrome/answer/9658361?co=GENIE.Platform%3DAndroid)
and [iPhone instructions](https://support.apple.com/guide/iphone/open-as-web-app-iphea86e5236/ios)
describe the platform controls; their labels can vary by version.

The app requires a working private connection. The service worker caches
only a generic unavailable document, its stylesheet and an icon. It never
caches the dashboard document, API responses, snapshots, metrics or decision
records; API responses remain `no-store`. Detected disconnection or a failed
snapshot request removes the live dashboard DOM and in-memory model. A visible
document also checks a data-free, no-store health response every 15 seconds,
with a five-second deadline; snapshot and metric reads have the same deadline.
No private observations are polled. Under normal foreground scheduling, an
unreachable server is detected within 20 seconds of the last successful
connection check. Browser suspension can delay timers; resumption requires
a new online load. Resuming
or restoring a private document requires a new online load. Retry after
reconnecting to Tailscale; a browser without service-worker support may
instead show its own connection error. Server-side last-good snapshot
semantics still apply when the server is online and explicitly reports a
failed input refresh. Browser-local display layout preferences remain local; named filter views are
session-only, and acknowledgement storage uses SHA-256 fingerprints rather
than raw observation IDs, timestamps or source references. Legacy raw view
and acknowledgement keys are removed on the next app document load even if
the snapshot cannot be loaded; prior named views are available for that
connected session only. Use **Clear local preferences** to remove this app’s
local preferences, or browser site-data settings if storage is unavailable. This is not a native app, store
publication, offline data product, or new authorization surface.

## M18 · Optional sanitized Gelt health

An explicitly selected `gelt-health/v1` summary can display caller-supplied
recorded local control state and caller-supplied analytical journal aggregates.
Mission Control reads only the selected bounded summary file; it does not find
Gelt files, inspect raw journals, run Gelt commands, or initiate an operational
action. The feed is disabled by default and uses fixed provenance labels.
It omits P&amp;L, positions, identifiers, raw journal content and free-form
values. Missing counts remain unknown; zero is shown as a measured zero.
Exports or available control/journal observations older than 24 hours are
shown as stale.

For direct serve, pass `--gelt-health FILE`; for a managed Linux installation,
pass `--gelt-health FILE` to `mission-control local init`. The file must be
produced outside Mission Control using the documented
[schema](docs/gelt-health-v1.schema.json). Details and a synthetic-only
example are in [the Gelt health feed guide](docs/gelt-health.md). The
no-store endpoint and both dashboard views discard observations when the
private dashboard is hidden or disconnected; the service worker never caches
the endpoint.

## Workstation resource visibility

When local metrics are explicitly enabled, the system-pressure section shows
Linux kernel-reported **MemAvailable** (bytes and fraction of MemTotal),
configured swap occupancy (SwapTotal minus SwapFree), and statfs capacity
for the filesystem containing `/tmp` when it is tmpfs. These are aggregate
observations, not process usage or an estimate of directory contents. Tmpfs
can use swap; its occupancy is not an independent physical-RAM budget. A
non-RAM-backed filesystem is non-applicable; ramfs has no bounded capacity
measurement. Unavailable or inconsistent readings are unknown; zero
available RAM or zero occupied configured swap is a real measured zero.
Memory PSI separately displays the measured 10-second some/full stall
percentages.

A conservative **measured headroom** advisory is distinct from authorization
or job scheduling. Available RAM at most 4 GiB or 15% and at most 1 GiB or
5% trigger caution and critical respectively. Swap occupancy at least 80%
triggers caution (not evidence of active swap paging). Tmpfs occupancy at
least 80% or 95% triggers caution or critical. Memory PSI some (full) avg10
at least 5% (1%) or 20% (5%) triggers caution or critical. Missing applicable
readings yield unknown unless another measured warning applies; known
unconfigured swap and non-RAM-backed temporary storage are non-applicable.
Stale samples suppress current headroom advice. These thresholds are
advisory only and do not authorize, schedule or run jobs.
