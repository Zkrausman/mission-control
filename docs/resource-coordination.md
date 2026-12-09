# Local cooperative resource coordination

The managed Linux deployment can optionally keep a private, persistent
coordination ledger alongside its explicitly supplied snapshot. It is
disabled until the local operator initializes it. The browser and
`GET /api/coordination` only read observations, under the existing loopback
and exact proxy authority checks; direct `serve` reports coordination
unavailable/not initialized. No HTTP mutation endpoint or execution
surface is added.

Use the pinned local binary and generic job names. The following commands
are examples of **manual observations**, not workflow dispatch:

```sh
mission-control coordination init
mission-control coordination enqueue --id demo-suite --label "Synthetic suite" --requested-mib 4096
mission-control coordination reserve --id demo-suite --lease-minutes 30
mission-control coordination start --id demo-suite
mission-control coordination renew --id demo-suite --lease-minutes 30
mission-control coordination finish --id demo-suite --outcome completed
mission-control coordination status
```

`--state-dir` selects an existing owner-private managed directory. The
ledger and coordination lock are owner-held 0600 files in that 0700
directory. Writes are serialized, validated, synced and atomically
replaced. Status reads never create state. The ledger retains up to 100
records and 16 observations per record, with room reserved for a final
outcome; it refuses additional work at the limit rather than dropping
history. When changing local binary versions, preserve the private ledger
with the existing private state/backup; no automatic deletion or migration
of the ledger is performed.

The first pending request is FIFO-eligible when no reservation is held.
Only one reservation or observed running job can hold the cooperative
slot. A stale lease remains held: the operator must confirm the job's
state before renewing or recording a terminal outcome. Cancel
a queued or reserved request with `coordination cancel --id ID`; for an
observed running job, record `completed`, `failed`, or `cancelled` with
`finish` only after independently confirming the outcome. These verbs
record observations; they do not run, pause, terminate, approve or
dispatch anything. Requested memory is an explicit estimate, not a
measurement or an enforced allocation.

The dashboard displays read time, ledger update time, stale lease
warnings, pending requests and terminal history (paged). Memory context
uses only the existing opt-in local PSI and comparable swap-paging
observations. Some/full 10-second pressure of at least 5%/1% is caution,
and 20%/5% is critical; measured paging is caution. Missing or stale
pressure readings are unknown, and no warning state authorizes work.
The ledger and metric responses are not cached offline. Refresh is a
read-only request; the panel does not poll job state in the background.

## Acceptance evidence

Focused single-package tests cover persistent private ledger reads and
atomic mutations, no writes on status, bounded job/event counts and final
outcome capacity, FIFO reservation and explicit handling of expired leases,
invalid/private-permission rejection, cooperative lock contention, and the
read-only no-store endpoint with the existing HTTP authority boundary.
Focused JS tests cover stale/unknown lease projections and measured PSI
warning states, missing readings, and paging. Local temporary files are
disk-backed and project-local. No live service, process, browser, race or
full build was run in this resource slot.
