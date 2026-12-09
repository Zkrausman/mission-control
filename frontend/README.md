# Mission Control React migration preview

This is an isolated, non-serving migration slice. It is **not** the installed
dashboard, has no Go route, does not modify the legacy HTML/JS or PWA, and
must not be copied over the live static assets before parity and acceptance.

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

## Slice 1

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
strict nonce-based policy before serving the bundle. No service worker is
registered by the preview. The existing PWA, cache allowlist, no-store
responses and offline data purge remain untouched.

Before cutover, verify all old panels and owner workflows, keyboard and
focus behavior, reduced motion, contrast, mobile/desktop layout, actual
private HTTPS access, cache exclusion, disconnect/reconnect, handset
installability and performance in the exclusive acceptance slot.

## Verification and budgets

The focused pure-model tests run without third-party installation
(`node --test frontend/tests/model.test.mjs`). Hosted preview CI runs
locked dependency install (scripts disabled), type checking, tests,
production bundle and budget verification; it uploads a public-safe static
preview artifact, with no operator data. JS aggregate budget is 800 KiB
raw / 240 KiB gzip and CSS is 120 KiB raw / 30 KiB gzip across all emitted
chunks. Production assets must not include the synthetic view fixture.
Record actual mobile/render timings during later browser acceptance.

No local dependency tree, production bundle, browser automation, race suite
or deployment was performed for this slice.
