# Friction inbox SQLite migration and recovery

**Status:** implementation candidate. No live report or disposition data has
been migrated, and no systemd unit has been installed or enabled.

The legacy report file remains the append-only source. The v2 SQLite store
keeps the fields needed by the current inbox after the same redaction and
truncation applied by the existing reader; it does not copy source `meta` or
unrecognized fields. Stable report IDs and the source `open` status are kept.
Disposition rows remain separate from report rows, including dispositions for
IDs that have no matching report. No history row is fabricated from an
unmatched disposition.

## Preview and cutover

The migration scans the whole JSONL source. The UI's 2 MiB and 2,000-line
read limits do not apply. Individual lines have a 1 MiB safety limit; a line
over that limit rejects the transaction. Malformed lines are skipped and the
inbox stays partial. For repeated valid IDs, the last valid record in file
append order wins, regardless of its timestamp; the duplicate contributes to
the partial count. Invalid later lines do not replace a prior valid record.

The migration reads the current v1 disposition sidecar and merges it in the
same SQLite transaction. Identical entries are unchanged, a verified
`tracked_in_linear` to verified `resolved` transition is allowed, and other
conflicts reject the full transaction. Unmatched disposition IDs are retained
without adding a report. A same-schema database is validated and merged; it is
never recreated to resolve a conflict. Dry-run uses an in-memory SQLite copy
and does not create the persistent database or storage marker.

```sh
mission-control local migrate-friction --dry-run
```

For the first apply, stop the running worker before running the same command
without `--dry-run`. The CLI acquires the worker lifetime lock exclusively and
holds it through the store switch, so the managed or direct systemd entry point
cannot start against the old store during marker installation. The report file
is opened as a stable prefix. If it grows during the scan and the captured
prefix ends with an unterminated record, the SQLite transaction aborts without
advancing its checkpoint; after the append completes, retry migration for the
first cutover or sync for an already active SQLite store. If growth is
observed after a complete-line snapshot, the import commits only that prefix as
partial/pending, and the next explicit sync catches up. A later append is also
detected by the GET freshness check. The append-only report writer is not
paused by the worker lock. A missing or shortened source after it has been
imported fails closed.

The SQLite transaction commits before the database file is linked into place;
the private storage marker is then installed atomically. These filesystem steps
are not one atomic operation. A crash after the database link but before the
marker leaves an unmarked SQLite store, so the server fails closed instead of
selecting the legacy reader. Keep the worker stopped and rerun migration to
validate and reconcile the existing store with the current source and sidecar
before installing the marker. If that validation fails, preserve the store and
inputs and do not start the legacy reader. A marked but missing or corrupt
database is also unavailable; the server does not fall back to stale JSONL or
sidecar reads.

After cutover, the read-only GET compares the append-only source's current
size and modification time with the last imported checkpoint. If the source
has changed, the response sets `source_pending` and the inbox explains that
new or updated rows may be missing until `sync-friction` runs. If the source
is missing, shortened, or unsafe, the endpoint reports unavailable instead
of presenting old database rows as current. Each import also stores a private
SHA-256 checkpoint for the imported source prefix. A later sync verifies that
prefix and checks that every existing SQLite report still matches its parsed
source row before merging appended records; a replaced source or modified
report row rejects the transaction.

The original report writer continues appending JSONL. After later reports are
appended, sync them explicitly so they become durable SQLite rows:

```sh
mission-control local sync-friction --dry-run
mission-control local sync-friction
```

Sync is whole-source and idempotent. It preserves existing dispositions. The
existing disposition command keeps its interface and writes to SQLite when
the active storage marker selects SQLite:

```sh
mission-control local import-dispositions --file /path/to/vetted-dispositions.json --dry-run
mission-control local import-dispositions --file /path/to/vetted-dispositions.json
```

These local commands report aggregate counts only. The browser continues to
use the same owner-authorized GET route, sanitization, no-store headers and
loopback listener. It gains no write route. Tailscale Serve configuration,
the owner identity check and the no-Funnel boundary are unchanged.

## Rollback and replay

Stop the worker first. The apply command acquires the worker lifetime lock
exclusively through replay and the storage-mode switch. Preview the current
SQLite dispositions, then replay them atomically to the legacy sidecar and
replace the SQLite marker with an explicit `legacy` marker only after the
sidecar is durable. Keeping that mode marker and SQLite checkpoint prevents a
missing SQLite marker from silently selecting a stale sidecar. Preview and apply also check
that the append-only source continues the imported prefix and that the legacy
reader can represent every current report without partial results. If those
checks fail, the marker remains and SQLite stays active:

```sh
mission-control local rollback-friction-store
mission-control local rollback-friction-store --apply
```

The SQLite database is retained as a checkpoint. Restore the prior pinned
binary, config and service unit only after the replay command succeeds. The
older reader then uses the unchanged append-only report file and the replayed
sidecar. If replay fails, the SQLite marker remains and the SQLite store stays
active. A later cutover can re-import the current append-only source and the
replayed sidecar; conflicts still fail closed.

## Private systemd user unit

[`deploy/systemd/mission-control.service.example`](../deploy/systemd/mission-control.service.example)
is a user-service template. Render `@REVISION@` and `@BINARY_SHA256@` from the
exact initialized managed state, and `@STORE_ID@` from the exact SQLite marker.
The `serve-private` entry point checks those pins against the state config,
binary, marker and database, requires a clean known revision, and opens the
store read-only. It does not run migration or create a database at boot. It
keeps the configured loopback address and waits for the configured tailnet
identity before serving; systemd sends SIGTERM for graceful shutdown.

Install or enable the unit only after the exact migration, rollback path and
unit have been independently reviewed and preflighted. A systemd user service
starts when the user's manager starts. Starting it at boot while the user is
logged out requires user lingering; enabling lingering is a separate host
setting and was not changed for this candidate. Do not change Tailscale Serve,
ACLs or Funnel as part of this procedure.

## Acceptance boundary

Synthetic tests cover full-source import beyond the legacy UI limits,
append-order duplicate handling, transaction interruption and retry,
idempotent import, a conflicting valid store, concurrent report sync and
disposition import, restart/reopen reads, rollback replay, unmatched
dispositions and the GET-only sanitized response. These tests do not migrate
live owner data, verify phone rendering, install or enable systemd, or prove a
host reboot. Those remain separate post-review operational checks.
