# Roadmap

**Planned after React parity and private acceptance:** optional local [delivery evidence and harness-friction aggregates](docs/delivery-evidence.md). Contract-first; no runtime collection, new workflow mandates, or deployment.

## M1 · Local snapshot dashboard

Delivered: typed bounded JSON snapshot, synthetic fixture, loopback-only read-only dashboard, strict validation, stale and unknown evidence states, filtering, CLI validation and serving, and deterministic tests.

## M2 · Read-only GitHub metadata adapter

Implemented locally as an opt-in adapter that reads bounded project, workflow, and open pull request review metadata from explicitly named public GitHub repositories. It is unauthenticated and read-only, avoids repository-content crawling, and records source and observation time. Live GitHub endpoint acceptance passed against the public Mission Control repository.

## M3 · Owner-supplied task evidence and history

Implemented: owner-supplied chronological task history with provenance, shared JSON view, exact SHA evidence interpretation, and bounded reload with stale last-good retention. The owner maintains the input history.

## M4 · Accessibility and performance polish

Implemented: cockpit overview with exact-head matrix, attention queue, recent observations and provenance drilldown; responsive tables, keyboard focus, skip navigation, expandable task history and reduced-motion-aware local animation. Further assistive technology qualification remains follow-up work.


## M5 · Explicit project health inputs

Implemented: bounded multi-snapshot loading, project observation provenance and age, atomic last-good refresh, and local-only HTTP authority.


## M6 · Milestone timeline and dependencies

Implemented: validated explicit milestones, chronological owner-supplied delivery history, due-date ordering, bounded prerequisite map and timeline observations persisted in the input snapshot.


## M7 · Attention inbox

Implemented: exact-head failed checks, stale observations, owner decisions, stalled milestones/tasks and review changes; reason/project filters and reversible browser-local acknowledgements with bounded storage.


## M8 · Local aggregate system pressure

Implemented: opt-in loopback CPU, RAM, supported DRM GPU busy and root filesystem pressure readings on Linux; bounded sampling/cache, source labels and unknown states. No process inspection or settings changes.


## M9 · Personalized workspace

Implemented: compact/comfortable layout, optional panel visibility, bounded named views stored locally, accessible navigation and keyboard shortcuts, and lazy history rendering.


## M10 · Private reverse proxy authority

Implemented: opt-in exact DNS hostname/port allowlist for trusted local reverse proxies, strict default loopback authority, no forwarded-header trust, and documented private Tailscale Serve deployment.


## M11 · Read-only owner decision inbox

Implemented: explicit bounded owner asks with rationale, scope, observed status and provenance, freshness, optional official approval-page links, and filtering. No decision submission, execution or inference.


## M12 · Linux stall and paging trends

Implemented: opt-in CPU/memory/I/O PSI windows and bounded in-memory sample history, comparable swap and major fault deltas, freshness/unknown handling and non-executing heavy-job advisory.


## M13 · Durable local deployment

Implemented: SHA-256-pinned local binary and private state directory, validated atomic snapshot replacement and previous-version rollback, detached loopback worker, private Unix control socket for start/status/stop, and isolated restart acceptance.


## M14 · Live mission map

Implemented: paged interactive project lanes, milestone and latest CI/test nodes, real prerequisite edges with visible coverage counts, evidence/provenance drilldown, reduced-motion-aware local animation and mobile scrolling.

## M15 · Delivery analytics

Implemented: bounded optional lifecycle evidence, coverage-aware median
review/CI queue waits, dated supplied merge counts, reported CI/test outcome
charts by UTC observation day, and repeated blocked episodes. No estimated
activity, inferred wait, or full-history claim.

## M16 · Fleet timeline

Implemented: chronological fleet observation history with UTC grouping,
unknown-date separation, exact-head failure context, provenance and
existing official links, local type/project/search filtering, bounded
pagination, responsive keyboard-accessible controls and reduced motion.

## M17 · Installable private PWA

Implemented: standalone manifest, normal PNG icons from owner-approved artwork,
iOS home-screen metadata, browser install guidance, generic offline fallback
only, no observation cache, and connected-document invalidation and reload.

## Workstation resource visibility

Implemented: measured Linux available RAM, swap occupancy and RAM-backed
temporary-filesystem capacity with explicit unavailable/non-applicable
states, memory PSI and fresh-only conservative headroom warnings.

## Queued · Cross-fleet correctness and reliability bug bash

Queued after the current milestones; not started. Review read-only dashboard
state, UI and data correctness across the supplied fleet. Use focused
deterministic regressions, safe fixes, independent review and exact
verification receipts. No deployment, vulnerability exploitation or
reproduction, offensive testing, paid spend or dependency changes. Coordinate
an exclusive supervisor slot before any heavy check. Report completed areas
and unresolved items.
