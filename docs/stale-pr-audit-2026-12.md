# Mission Control draft audit, December 2026

Compared the four draft heads below with default branch `master` at
`a4a0b24b7989b9ab355093f734b60fb865e6cbe4`. Drafts #32–34 target
#31’s branch, so their individual changes exclude the shared work.
Line numbers refer to the indicated draft or that master commit unless
marked “this PR”. Static paths start at `internal/dashboard/static/`.
Closure recommendations apply to the old branches only. No PR was closed.

## #31 — RECOMMEND_CLOSE_OBSOLETE

At `08b067c`, `snapshot-age.js:5–18` combines timestamp age and refresh
state, and `app.js:834` updates labels every five seconds. Master loads
the fleet dashboard instead of that age module (`index.html:26–38`).
`fleet-dashboard-model.js:20–30` distinguishes generation and read times,
and `fleet-dashboard.js:251–259` recomputes ages. This is partial overlap.
Legacy labels still use separate calculations (`app.js:586–587,671,722–723`).
In the preview, master’s `frontend/src/Portfolio.tsx:108,119,129` still
stores local project choices without the draft’s shared reset on project
removal (same file at `08b067c:22–27,117,128,138`). Retain that scenario
for preview work. Reapplying the old labels, filters and theme together
would exceed a surgical guard.

## #32 — RECOMMEND_CLOSE_OBSOLETE

At `011a2c7`, `docs/gelt-health-v1.schema.json:6–13` requires a separate
`gelt-health/v1` control and journal feed. Master’s FLEET-556 projection
uses forward and replay exports (`internal/geltfleet/view.go:73–84`).
It does not implement the old feed. The reusable file protection is
already present. Compare draft `internal/gelthealth/open_linux.go:10–15`
with master `internal/geltfleet/open_unix.go:10–15` for identical
no-follow, nonblocking and close-on-exec flags. Master also checks file
identity, type and size and bounds the read (`internal/geltfleet/file.go:26–51`).
No second reader or input is needed.

## #33 — RECOMMEND_CLOSE_OBSOLETE

Master’s `connectivity.js:9–20,33` sets a deadline but calls
`response.json()` without a client byte cap. At `0e94a90`,
`connectivity.js:12–44,59` counts streamed bytes before parsing, cancels
unfinished reads and sets a 7 MiB default and 1 KiB health limit.
`app.js:875,898` adds a 64 KiB metrics limit and changes timeout handling.
Master still locks on metrics abort (`app.js:917,940`). The draft combines
two policies. Port the byte limit separately with stream cancellation
tests before reconsidering lock behavior (draft
`tests/connectivity.test.cjs:21–43`, `tests/metrics-connectivity.test.cjs:53–94`).
A header-only check would miss responses without a declared length.
The cap remains outstanding.

## #34 — SALVAGED_IN_THIS_PR

Master validates approval pages in `internal/dashboard/decision.go:27,53–54`
and `app.js:371–372`, but `fleet-timeline.js:9` forwards the supplied value
and `app.js:741` checks only its presence. Adapted `9d6c6b1`
(`fleet-timeline.js:4,10,41`, `app.js:349–351,695–696`) to the current
decision disclosure. This PR shares the GitHub pull request and Actions
run rule across collection and both renderers (`fleet-timeline.js:4,10,41`,
`app.js:371–373,742–743`). `tests/fleet-timeline.test.cjs:21–27` covers
both supported page types, an unrelated host and a GitHub issue.
