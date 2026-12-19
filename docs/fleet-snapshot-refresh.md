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
