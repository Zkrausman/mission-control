# Fleet snapshot refresh

The dashboard reads the managed snapshot. Refresh rereads that file and cannot
make its data newer. The header shows the snapshot generation time separately
from the last read time. Missing or stale project evidence remains unknown or
stale. The private health and friction endpoints are independent.

## Owner-run refresh

From the reviewed Mission Control checkout, use the existing authorized
GitHub CLI session and supply the three approved repository mappings. Replace
the placeholders locally. The default state directory is the existing managed
local state. If the service uses another managed directory, pass
`--state-dir DIRECTORY` after `refresh-snapshot`.

```sh
go run ./cmd/mission-control local refresh-snapshot \
  --project 'Gelt=OWNER/GELT_REPOSITORY' \
  --project 'Brain=OWNER/BRAIN_REPOSITORY' \
  --project 'Mission Control=OWNER/MISSION_CONTROL_REPOSITORY'
```

The command reads only explicit GitHub metadata routes. It verifies each
repository identity, collects bounded head, workflow, pull request and review
observations, and preserves existing fleet signals and the PaperDesk projection.
It never contacts PaperDesk. Private repository links and unused provider text
are omitted. Source timestamps remain unchanged for retained observations.

The candidate is validated and shown on the private terminal for review.
Typing `publish` installs those exact bytes through the existing local
replacement and rollback checkpoint. Any other answer cancels. A changed
active snapshot during review, invalid candidate, or failed required read
leaves the active snapshot untouched. Diagnostics omit raw provider responses.
No schedule, credential, service or ingress configuration is changed.

For a read-only preview, add `--preview`. Its output can contain existing
private fleet signals and must remain local. After publishing, press Refresh
once. To restore the previous validated snapshot, run the existing
`go run ./cmd/mission-control local rollback` with the same state directory
and refresh again.

## Acceptance

The [synthetic baseline](../fixtures/fleet-refresh-baseline.json) uses the
reported old generation time. The targeted Go acceptance test exercises the
real managed replacement and dashboard read path, including a reread, a
reviewed replacement, a failed collection and rollback. The browser fixture
checks stale, unavailable and replacement states at desktop and mobile widths.

### Optional Linear ticket sequence

On Linux, preview a Linear-only refresh from the reviewed checkout with the
managed state directory. Keep the output private. Only this explicit command
reads `LINEAR_API_KEY` from its environment. Use a read-only personal key
with access to all FLEET tickets and blockers. Never put it in a flag, the
dashboard service, a snapshot or a log.

```sh
go run ./cmd/mission-control local refresh-linear --state-dir DIRECTORY --preview
```

After the dashboard binary supports these fields, omit `--preview` to review
a new candidate and type `publish` to install it with the same rollback and
concurrent-change checks as above. Refresh the dashboard to reread it.
No polling, Linear changes or service restart occur. This preserves the outer
`generated_at` timestamp. Refresh GitHub separately if those facts are old.

The fixed GraphQL query requests open FLEET issues plus issues completed
in the last seven days. Completion is a Linear state, not proof of a GitHub
merge. The feed preserves status names and `updatedAt`, marks completed
rows with `completed: true` and omits closed blockers. Only open rows appear
in Pele. Archived issues are outside this view.

`linear.linear_status` is `ok` on success, `unconfigured` without a key,
or `stale` on failed or incomplete reads. Both degraded states retain the
last observation time and rows if available and disable copying. No history
means an unknown age and no tickets. The command refuses to mix provider
data with a synthetic baseline. Never publish an unreviewed candidate.

Reads stop at 45 seconds, 16 pages of up to 20 issues, 1 MiB per response
and 250 total tickets. Truncated label or incoming relation lists (over 32)
fail the entire refresh. Transport failures, HTTP 429 and 5xx get at most
three attempts per page with exponential backoff and jitter. Retry-After
delays over 30 seconds end the refresh. Provider error bodies stay private.

The reviewed snapshot may include one fleet-wide `linear` observation.
The existing GitHub refresh preserves its original timestamp. It cannot
fetch, update or certify Linear data. Both Overview and the staged React
preview use the same read-only view. Example synthetic field:

```json
"linear": {
  "observed_at": "2026-12-18T12:00:00Z",
  "complete": true,
  "tickets": [
    {"id":"FLEET-513","title":"Prepare","status":"Ready for Dev","labels":[],"parentId":"","blockedBy":[]},
    {"id":"FLEET-515","title":"Follow up","status":"Todo","labels":[],"parentId":"FLEET-513","blockedBy":["FLEET-513"]}
  ]
}
```

Supply up to 250 tickets total. Use FLEET identifiers, the current status,
all labels and only **open** blocker IDs. Parentage is context, never an
implicit blocker. Mark owner gates with Needs-Human in status or labels.
Set complete only for a complete observation including relation pages.
Leave it false for partial or failed collection. Do not include private paths,
credentials or raw provider responses.

A missing or stale clock (24 hours), failed refresh, missing labels or
blockers, unresolved edge, cycle or unavailable diagram suppresses copying
across the whole batch. Arrows run from blocker to dependent. The list
preserves titles as plain text. Herbert’s batch includes only unblocked
tickets in `Ready for Dev` without owner gates. Backlog and In Review tickets
remain visible even when unblocked. Only ticket IDs enter the clipboard alongside
a reminder to recheck Linear and owner approval. This view grants no authority.
