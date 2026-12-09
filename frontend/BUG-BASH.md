# React cutover — two-round product bug-bash

A checked pure-model or source contract is not browser acceptance. Run against
the exact candidate revision; record each finding with expected and actual
behavior, evidence, severity, and an independent delta-review disposition.
Use only generic synthetic fixtures publicly. No exploit reproduction or
private account access. No live replacement until all cutover blockers close.

## Round 1 — functional and contract (lightweight + hosted CI)

| User flow | Evidence / acceptance | Current status |
|---|---|---|
| Fleet overview, exact head | New head never inherits old green; pending/skipped/neutral distinct; missing evidence remains unknown | Focused model tests |
| Attention, local acknowledgement | Failure, stalled, owner ask, review and stale distinct; revision/timestamp change invalidates acknowledgement; max 500 opaque digests; restore and clear | Focused derivation and preference tests; browser state cycle outstanding |
| Project detail | Inspect all supplied reviews, tasks, event history, decisions and official source links; no approval control | Source verified; browser navigation outstanding |
| Milestone map | Show only declared prerequisites with bounded lanes; omitted nodes explicitly noted; no inference | Focused dependency test; bounded SVG arrows and node inspector implemented; visual parity outstanding |
| Analytics / timeline | Comparable lifecycle pairs only; absent duration unknown; recurring blockers rely on histories; ordered timestamps including undated | Focused model tests; visual review outstanding |
| Resources | Explicit local sample, unavailable versus zero, capacity and PSI, stale warnings never imply clearance | Focused parser/warning tests and reviewed capacity contract; browser state cycle outstanding |
| Coordination | Disabled/unknown honest, FIFO ordering, single held slot, overdue lease never released, terminal history; no execution | Focused fixture test and independent backend review; recorded lifecycle timing and queue pagination covered; integrated API acceptance outstanding |
| Knowledge aggregates | Strict schema, nullable versus measured zero, complete mode coverage only; union supplied explicitly, no provider identity/raw records | Focused fixture test and independent backend review; explicit operator input checked independently: invalid input fails closed; producer must supply schema-valid replacement (no private detail in repo) |
| Layout / named views | Density and allowlisted panel IDs only persist; names/filters remain session-only; restore hidden panels via nav | Focused preference normalization; independent delta review; saved attention and evidence filter reconciliation tested; browser parity outstanding |
| Privacy lifecycle | GET-only same-origin no-store, response bounds/deadline; hide/offline/pagehide and passive health failure discard private UI; no API cache | Source review and worker contract tests; browser lifecycle outstanding |
| Delivery evidence contract | Separate versioned schema (#21), explicit coverage/null, measured elapsed and direct tokens only; no inferred rates or ownership | Focused model/fixture tests; runtime optional loader/API deferred |
| Public artifact | Synthetic marker excluded from production output; Go API unchanged; exact-head hosted typecheck, tests, build, budgets | Hosted CI required at each head |

**Round 1 initiated:** source/contract and focused fixture checks in the current candidate; hosted CI stages the generic build and verifies in-memory HTTP serving. Findings are tracked independently from private input.

Round 1 remediation uses normal forward commits or small independently reviewed
PRs. Re-run focused ordinary tests and exact-head hosted CI after each delta.
Retain a separate integration gate for #15–18; the preview does not implement
their backend routes.

## Round 2 — exclusive browser acceptance (not yet authorized)

Use the exact candidate on an isolated private loopback server with the
explicit authority allowlist, then the existing authorized private HTTPS
route at final integration. No changes to Tailscale, system settings, or
public exposure.

| User flow | Acceptance evidence |
|---|---|
| Desktop cockpit, mobile phone | Screenshots at large and small widths; no viewport overflow except intentional scrollable tables; safe-area layout; readable contrast |
| Keyboard / accessibility | Tab and focus order, skip link, navigation to hidden/revealed section, search, project drilldown, acknowledgement, screen-reader names, reduced motion |
| Resource and knowledge | Disabled, partial, stale, fresh, zero and unknown fixtures; explicit refresh transitions; compare typed server output with panels |
| Device installation | Manifest fetched, 192/512 maskable icons, standalone launch, mobile viewport, Android/iOS install guidance; actual handset installation reported separately |
| Offline and re-entry | Generic shell only; no private model rendered on offline/hide/pagehide/failed health; recover only on fresh authorized read; inspect allowed cache contents as ordinary functional verification |
| PWA transition | Scoped preview worker and legacy root worker do not interfere; integrated root scope retains private launch URL, metadata and offline-safe semantics |
| Delivery parity | Walk every legacy section and named view, attention filter, milestone dependency, decision and timeline workflow; resolve ordinary user-visible regressions |
| Performance | Record candidate bundle budget, desktop and mobile render/interaction timings, bounded initial DOM; stagger heavier tests and browser acceptance |

Round 2 is a blocking cutover gate. Record unverified physical handset
behavior explicitly. Closing source/CI findings does not satisfy this gate.
