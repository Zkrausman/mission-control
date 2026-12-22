# Offline resilience checks

Run from the repository root with temporary space on disk.

```sh
go test -p 2 ./...
go test -p 2 ./internal/dashboard -run '^$' -fuzz '^FuzzOfflineSnapshot$' -fuzztime=5s -parallel=2
node --test tests/pwa.test.cjs
```

- **SQLite** — `TestFrictionBackupRestore` migrates synthetic reports in
  private temporary directories. It uses SQLite `VACUUM INTO` with a
  committed edit, including a separate WAL fixture, then copies the backup
  and matching identity marker into a new directory. The managed reader
  still requires DELETE journaling. Source, backup and restore must each
  have mode 0600, pass `integrity_check`, retain the edit and contain nine
  metadata rows, two reports and one disposition. This drill adds no
  operator command and makes no claim about recovery of installed data.
- **Snapshot paths** — Supply a regular file in a trusted directory.
  The dashboard now refuses a final symlink. On Unix it also opens with
  `O_NOFOLLOW` and `O_NONBLOCK`. All platforms compare file identity
  before reading. An atomic replacement during open can require a retry.
  Parent directories remain the operator’s responsibility.
- **Parsing** — The dashboard fuzz target caps each input at 8 KiB.
  File tests use dashboard and synthetic fleet JSON, with valid controls,
  truncation, invalid UTF-8, one byte over the limit and final symlinks.
  Linear refresh runs against an in-memory transport with the repository
  fixture, incomplete JSON, an invalid trailing byte and an oversized
  response. The latter cases must leave the projection stale.
- **Offline fallback** — The worker test simulates HTTP errors and a lost
  connection. Only the generic offline page, stylesheet and icon belong
  in the cache. API and write requests bypass the worker. The page offers
  a retry link and contains no form, script or private snapshot.
