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
checks fail before replay, the marker remains and SQLite stays active:

```sh
mission-control local rollback-friction-store
mission-control local rollback-friction-store --apply
```

The SQLite database is retained as a checkpoint. Restore the prior pinned
binary, config and service unit only after the replay command succeeds. The
older reader then uses the unchanged append-only report file and the replayed
sidecar. A write or directory sync failure may occur after a rename. If replay
or marker installation reports an error, keep the worker stopped, inspect the
marker and validate both stores and the replayed sidecar before choosing a
reader. Do not assume the marker stayed unchanged. A later cutover can re-import the current append-only source and the
replayed sidecar; conflicts still fail closed.

## Private system service and ongoing sync

[`deploy/systemd/mission-control.service.example`](../deploy/systemd/mission-control.service.example)
is a system unit that runs as the unprivileged owner. It starts at
`multi-user.target` without user lingering. Render `@OWNER_USER@`,
`@OWNER_HOME@`, `@STATE_DIR@`, `@PROXY_AUTHORITY@`, `@REVISION@`,
`@BINARY_SHA256@` and `@STORE_ID@` from the approved owner, exact initialized
release and SQLite marker. Use absolute paths without whitespace or systemd
specifier characters. The authority is the single exact configured tailnet
hostname and port; the listener is pinned to `127.0.0.1:8080`.

`serve-private` checks the release, binary, store, address and authority pins,
rejects root for automatic sync, and waits for the existing tailnet identity.
It never migrates or creates a store at startup. The dashboard remains GET only.
The service syncs the already provisioned SQLite store on startup and checks
source metadata every five seconds. A changed source triggers the existing
whole-source transaction; a full validation also runs every five minutes.
The inbox is unavailable during a sync or after a failure, and retries use
5, 10, 20, then at most 30 seconds of backoff, checked on the polling tick.
Concurrent appends or SQLite contention can require another retry. Visibility
therefore takes the next poll plus the scan/transaction time under normal
conditions, and longer on retry or an overloaded host. A missing source or
invalid prefix fails closed. No report or disposition source is rewritten.
Local disposition imports remain explicit and serialize with SQLite writes.
The visible, unlocked inbox checks the first page of the GET endpoint every
15 seconds. Loaded later pages are labeled as previously loaded and require
Refresh to update; changes confined to those pages are not detected. If a
report detail has focus, is expanded, or the operator has loaded more pages,
it announces changed results and leaves the displayed page in place until
Refresh is selected. Hidden, offline and locked views stop polling and clear
their reports. Normal screen visibility adds up to one browser polling interval
after the server sync; background tabs and retries can take longer.

On startup the service opens only the pinned existing SQLite store read/write
to allow SQLite to recover a hot rollback journal before the read-only reader
opens it. A mismatched marker or store fails closed. This recovery never
creates or migrates a store.

### Installation and rollback (administrator action)

First validate the exact clean binary, config, marker, current source and
dispositions using the migration preview and the existing private rollback
checkpoint. Render the unit outside systemd and run `systemd-analyze verify`
on it. Keep the old binary, config and launch instructions privately. Only
after the reviewed migration and a successful preview, stop the old worker,
apply the migration if needed, and verify the new marker and complete counts.
Install the rendered unit as a root-owned system unit, reload the system
manager, then start it. Check the loopback listener, private Serve HTTPS,
owner-authorized inbox and current counts before enabling it for boot. Never
run two workers against the same state. No Tailscale, ACL, Funnel or lingering
changes are required.

If startup or verification fails, stop the new service and disable its boot
enablement if it was enabled. For a rollback to a legacy reader, run the
`rollback-friction-store` preview and `--apply` above while the worker is
stopped; restore the prior pinned binary/config and launch only after replay
succeeds. For a prior SQLite-capable release, retain the matching store and
marker and verify its pins before restarting. Keep the source and SQLite
checkpoint. A failed replay leaves SQLite authoritative; do not start a stale
legacy reader. Service downtime spans the stop, any required migration/replay,
and startup/readiness checks. Measure that window during the approved cutover;
it depends on the current source size and host load.

## Acceptance boundary

Synthetic tests cover full-source import beyond the legacy UI limits,
append-order duplicate handling, transaction interruption and retry,
idempotent import, a conflicting valid store, concurrent report sync and
disposition import, restart/reopen reads, rollback replay, unmatched
dispositions and the GET-only sanitized response. These tests do not migrate
live owner data, verify phone rendering, install or enable systemd, or prove a
host reboot. Those remain separate post-review operational checks.
