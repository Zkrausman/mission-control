# FLEET-599 · Offline parser checks

On Linux with Go 1.26.8, both commands passed against base
`18b9351ddb4c2592accaa397477e596b8319401f` plus the two test files.
The full run passed all ten packages, reusing the focused package results.
The runs shared the heavy-test lock, used two Go workers and placed temporary
build files on disk.

```sh
export GOFLAGS=-buildvcs=false GOTMPDIR="$HOME/.cache/gotmp" GOMAXPROCS=2
flock /tmp/zack-gelt-heavy-tests.lock go test -p 2 -race ./internal/dashboard/... ./internal/geltfleet/...
flock /tmp/zack-gelt-heavy-tests.lock go test -p 2 -race ./...
```

The new Unix tests use temporary synthetic files. The queue test calls
`WithQueueView` in memory at `GET /api/queue-view`. The fleet tests call
`ReadBounded` and `Read`. Both accept valid JSON padded to 4 MiB and reject
one extra byte, final symlinks and FIFOs. Queue JSON retains the halt flag,
replaces an unrecognized reason and clears the reason on resume.

The fleet projection rejects future expected times and future bars. An
observation at yesterday’s UTC midnight passes the freshness boundary.
One second earlier sets `Stale` even with a producer label of `current`.

**Queue limitation.** Missing and zero generation times yield `unavailable`.
For valid timestamps in 2000 and 2100 the existing handler returns the
original `generated_at` without a freshness classification. The tests guard
against restamping or a false fresh claim. Explicit stale or unknown
classification for these queue observations remains unimplemented.

To see the missing classification directly, run the focused command above
with `-run '^TestQueueViewObservationTime$' -v` before the package paths.
The test identifies the exact unchanged v1 projection for both dates and
logs the contract gap. A green suite does not establish queue age handling.
