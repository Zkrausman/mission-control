# Gelt Fleet on Overview

The existing Mission Control serve command accepts an optional local file.

```sh
mission-control serve --snapshot fixtures/demo.json --gelt-fleet-snapshot fleet.forward.json
```

Use a trusted directory and an atomically replaced regular file. The final component cannot be a symlink. Unix uses O_NOFOLLOW and nonblocking open. Other platforms reject configured files. Unix readers check file identity before reading and enforce a 4 MiB limit. An unset or missing file shows **Not connected**. A rejected file shows **Unavailable (invalid snapshot)**. The optional file is never a startup dependency.

GET /api/gelt-fleet uses the dashboard authority guard and no-store headers. Overview reads it on load, refresh, return to the page and once a minute while visible. Only fixed labels, counts, formatted numbers and UTC transition times reach the card. No IDs, reasons, paths, links or raw payloads are exposed. No producer, account or service is contacted. The flag applies to serve only. This change does not configure the installed dashboard.

## Reading the card

- The LIVE-FORWARD badge identifies the file format. A local file, including a mock, cannot establish that a feed is live. The forward contract is gelt.shadowfleet.forward.v1 from Gelt #348. Book status counts are separate from lifecycle stages, which this export omits.
- REPLAY accepts gelt.synthetic.replay.v1 with shadow Fleet rows or synthetic books lifecycle rows. The former exports replay as its stage and null transitions. The latter can supply dated transitions. Only the newest three are shown, using known stage names. No standalone lifecycle snapshot or inferred transition history is used.
- Age uses the oldest supplied book bar or qualified replay sample, independent of file modification time. STALE marks observations older than yesterday's UTC daily bar or producer-reported stale data. GAP reflects reported gaps or bars behind the expected forward bar. A gap can leave the sum spanning different dates.
- Shadow equity sums the last supplied book equities exactly before rounding to cents. A halted or unobserved book suppresses totals. Individual historical maximum drawdowns cannot establish a portfolio drawdown without synchronized history. The card shows the worst individual percentage separately. Books-only replay lacks marked equity.
- The projection accepts up to 128 strategies and 256 decimal digits per rational operand. Unknown metadata is ignored. Strings from the input never become HTML.
