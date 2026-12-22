# FLEET-607 · Offline feed and delivery evidence checks

The Linear tests use an in-memory transport and call `reader.refresh`.
Missing and null completion times stay absent. Invalid or future times,
duplicate IDs, truncated JSON and a response one byte over 1 MiB retain
the previous observation as stale and incomplete. A self-loop and cycles
of two or three issues preserve one direct blocker per issue. The feed
does no recursive scheduling. These checks cover ingestion only.

The delivery tests exercise `Decode` and, on Linux, `ReadView` on temporary
files. Missing or invalid input yields unavailable evidence, unknown
freshness and no partial snapshot. The 16 KiB boundary is inclusive.
An export five minutes ahead has unknown freshness. One nanosecond
further ahead fails validation.

## Local race results

Go 1.26.8 on linux/amd64, base `9e705f66242562270d1f283df54b9356538da761`
plus the two test files. Each command held `/tmp/zack-gelt-heavy-tests.lock`
with `GOFLAGS=-buildvcs=false`, `GOTMPDIR=$HOME/.cache/gotmp` and `GOMAXPROCS=2`.

```text
$ go test -p 2 -race ./internal/linearfeed/... ./internal/deliveryevidence/...
ok  	mission-control/internal/linearfeed	1.134s
ok  	mission-control/internal/deliveryevidence	1.025s

$ go test -p 2 -race ./...
ok  	mission-control/cmd/mission-control	(cached)
ok  	mission-control/internal/coordination	(cached)
ok  	mission-control/internal/dashboard	(cached)
ok  	mission-control/internal/deliveryevidence	(cached)
ok  	mission-control/internal/fleetrefresh	(cached)
ok  	mission-control/internal/geltfleet	(cached)
ok  	mission-control/internal/githubmeta	(cached)
ok  	mission-control/internal/knowledgeusage	(cached)
ok  	mission-control/internal/linearfeed	(cached)
ok  	mission-control/internal/localmetrics	(cached)

$ go test -p 2 -race -count=1 ./...
ok  	mission-control/cmd/mission-control	51.946s
ok  	mission-control/internal/coordination	1.217s
ok  	mission-control/internal/dashboard	1.436s
ok  	mission-control/internal/deliveryevidence	1.036s
ok  	mission-control/internal/fleetrefresh	1.017s
ok  	mission-control/internal/geltfleet	1.249s
ok  	mission-control/internal/githubmeta	1.024s
ok  	mission-control/internal/knowledgeusage	1.029s
ok  	mission-control/internal/linearfeed	1.157s
ok  	mission-control/internal/localmetrics	1.012s
```
