# FLEET-623 · Headless Chrome startup

Only the wait for Chrome to announce its DevTools port increases from
10 to 30 seconds. The five-second render check stays in place. Chrome
starts with background networking and extensions disabled. Its copy of
the environment omits `DBUS_SESSION_BUS_ADDRESS`.

## Verification

```sh
export GOFLAGS=-buildvcs=false GOTMPDIR="$HOME/.cache/gotmp" GOMAXPROCS=2
flock /tmp/zack-gelt-heavy-tests.lock go test -p 2 -race ./cmd/mission-control -run TestQueueViewMobileAssets -count=3 -v
```

All three consecutive race-enabled runs passed locally in 1.01 s, 0.94 s
and 0.91 s (3.891 s for the package). Each run launched the synthetic
`--queue-only` browser fixture at 1280×900 and 390×844. These times cover
the whole test. Three passes do not establish a long-term flake rate.
