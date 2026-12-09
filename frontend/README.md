# Mission Control React migration preview

This is an isolated migration candidate. It is **not** the installed
dashboard, does not modify the legacy root HTML/JS or PWA, and must not be
copied over the live static assets before integrated parity and acceptance.
A production artifact may be explicitly staged into the isolated Go
`/react-preview/` route; no build or staging occurs automatically at runtime.

## Stack and reproducibility

Exact direct dependencies and their transitive resolution are pinned in
`package.json` and `package-lock.json`. Node 24 is used for the preview.

| Dependency | Pin | License |
|---|---:|---|
| React and React DOM | 19.3.1 | MIT |
| Material UI (core only) | 9.6.0 | MIT |
| Vite | 8.4.2 | MIT |
| Vite React plugin | 6.3.1 | MIT |
| TypeScript | 7.0.2 | Apache-2.0 |
| Emotion cache/react/styled | 11.14.0 / 11.14.0 / 11.14.1 | MIT |
| Anime.js | 4.2.2 | MIT |

React 19.3 and Vite 8 are stable releases ([React release](https://react.dev/blog/2026/09/09/react-19-3),
[Vite release](https://vite.dev/blog/announcing-vite8.html)); Material UI
9 is the stable major ([support](https://mui.com/material-ui/getting-started/support/)).
Exact pins and peer compatibility were checked against the public npm
registry before lockfile resolution. The preview uses open-source core
packages only, not paid components, services, fonts or CDNs.

## Preview coverage

- Responsive Material layout with original Mission Control color tokens,
  tabular metrics, a dark/light theme switch and accessible focus targets.
- Supplied project and evidence counts, exact-head status matrix, and
  filterable CI/test observations with source references.
- Current vs historical vs unverified revision interpretations, distinct
  reported status, skip/neutral/pending/unknown states, timestamps and
  stale snapshot status. No evidence is not passing readiness.
- Same-origin GET-only `/api/view` contract, bounded UTF-8 response read,
  no-store, five-second deadline, request cancellation and generation
  guards. Offline/hide/pagehide discards the displayed private model;
  reconnect/resume requires a fresh read. Filters are transient.
- Purposeful short Anime.js stat reveal, disabled/cancelled when reduced
  motion is preferred.

The preview also includes (see the [product bug-bash matrix](BUG-BASH.md)):

- Attention inbox with reason/project filters and bounded browser-local opaque acknowledgement,
  project drilldown, owner decision observations and history, dependency lanes,
  reported delivery analytics and chronological timeline.
- Read-only optional metrics, cooperative reservations and job history, memory
  capacity and PSI, and generic knowledge aggregate slots. No provider is
  contacted and no reservation or approval is submitted.
- Compact layout and optional panel visibility persist as display preferences.
  Up to ten named evidence and attention-filter views stay in the visible session; all private
  selections are discarded on disconnect or hide.
- Installable preview shell with a separate `/react-preview/` manifest,
  scoped worker, safe-area layout, normal 192/512 icons and generic offline
  unavailable page. The worker never persists private observations.

The migration preview announces its limited scope. The supplied-data
mode reads the existing API at the same origin; there is deliberately no
development proxy or public listener. The standalone development server
without an API reports unavailable. To see explicitly synthetic data
during an authorized local browser slot:

```sh
cd frontend
npm ci --ignore-scripts --no-audit --no-fund
npm run dev:demo
```

Demo mode is labeled and never contacts the API; production mode does
not bundle the fixture. Do not use the development server as a deployment.
The installed Go/PWA dashboard remains the owner/engineer entry point.

### Staged same-origin candidate (exclusive acceptance slot only)

The hosted React workflow builds the production artifact, validates size and
synthetic exclusion, stages it into Go's static embed and runs focused in-memory
handler tests against the actual artifact. The local acceptance procedure is
reserved for the assigned exclusive slot in a clean isolated checkout:

```sh
cd frontend
npm ci --ignore-scripts --no-audit --no-fund
npm run build
npm run budget
node scripts/stage-preview.mjs
cd ..
MC_TEST_PREVIEW_EMBED=1 go test -p 1 ./internal/dashboard -run '^(TestEmbeddedReactPreviewWhenStaged|TestReactPreviewServedAlongsideRoot)$'
```

Stage only from a clean production build; the script refuses overwrite and
allows only fixed generic assets and bounded bundle file names. The generated
directory is ignored and never committed. The Go route returns unavailable
when the artifact was not staged. It serves no directory listing or runtime
file path, no-store HTML and assets, a per-response style nonce for Emotion,
and the same outer HTTP authority guard. The legacy root PWA CSP and worker
are unchanged. The actual browser must verify CSP/Emotion, offline/reconnect,
mobile layout, and private HTTPS installation before any delivery cutover.

The candidate adds fleet-level review/task/milestone views, paginated evidence
and queue, lazy history DOM, session attention-filter preferences, real
recorded lifecycle times, and a prospective read-only delivery-evidence card
against the separately reviewed `delivery-evidence/v1` contract (#21).
The delivery endpoint/file loader is not enabled here; the card honestly
reports unavailable on the present backend and uses only synthetic input in
the demo. Integration follows the contract milestone after parity.

## Iterative parity gates

| Slice | Coverage before any cutover |
|---|---|
| 1: foundation | Overview and exact-head evidence, theme, privacy lifecycle, accessible navigation; static hosted preview only |
| 2: portfolio | Mission map, task and milestone histories, dependency coverage, evidence drilldown, attention and acknowledgement semantics |
| 3: intelligence | Delivery analytics and fleet timeline, decisions and source links; no fabricated counts or approval controls |
| 4: workstation | Local resource pressure, saved views and layout semantics; incorporate independently reviewed privacy, memory, coordination and knowledge-provider changes once available |
| 5: integration | Same-origin Go asset serving under the existing authority guard, private PWA manifest and generic data-free offline behavior, exact API and visual/accessibility parity |

The eventual Go integration must preserve loopback and exact proxy authority
checks and existing API behavior, including any merged foreground connection
validation. Emotion uses a dedicated cache with an optional per-response
style nonce (`meta[name="mc-style-nonce"]`) integration point. Do not weaken
CSP with broad inline-script/style allowances; validate MUI/Emotion with a
strict nonce-based policy before serving the bundle. The preview worker registers only when the artifact is served in the exact
`/react-preview/` scope on a secure origin. It caches only its generic
offline HTML, CSS and icon, never private API data or the legacy root
worker's cache. A Go route is now source-tested and hosted staged-artifact-tested, but no private HTTPS preview deployment exists yet.
The installed PWA, root manifest, cache allowlist, no-store responses and
offline data purge remain untouched. Integration must also carry #15's
passive `/api/health` endpoint and #16–18's optional API contracts.

Before cutover, verify all old panels and owner workflows, keyboard and
focus behavior, reduced motion, contrast, mobile/desktop layout, actual
private HTTPS access, cache exclusion, disconnect/reconnect, handset
installability and performance in the exclusive acceptance slot.

## Relay visual adoption

See [Relay visual adoption](RELAY.md) for the approved palettes, shared appearance controls, font notices, and the separate post-adoption browser acceptance gate.

## Verification and budgets

The focused pure-model tests run without third-party installation
(`node --test frontend/tests/*.test.mjs`). Hosted preview CI runs
locked dependency install (scripts disabled), type checking, tests,
production bundle and budget verification; it uploads a public-safe static
preview artifact, with no operator data. JS aggregate budget is 800 KiB
raw / 240 KiB gzip and CSS is 120 KiB raw / 30 KiB gzip across all emitted
chunks. Production assets must not include the synthetic view or optional-observation fixtures.
Record actual mobile/render timings during later browser acceptance.

No local dependency tree, production bundle, browser automation, race suite
or deployment was performed for these slices. Source and fixture tests are not
proof of browser installability or root-PWA parity; those remain gated.
