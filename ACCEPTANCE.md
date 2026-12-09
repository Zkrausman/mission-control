# M4 local acceptance evidence

All records in the demonstration and larger test snapshot were synthetic. The
browser was headless Chrome, operating only against the local loopback server.

- Desktop (1440 × 1100) and narrow mobile (390 × 1100) rendered successfully; inspected screenshots.
- Browser acceptance: explicit synthetic label, matrix rows, attention count, project drilldown, historical passing result shown as current-head unknown, status filtering, history expansion, keyboard skip link, mobile page overflow containment, and scrollable record tables.
- Refresh failure: invalid replacement retained the previous snapshot and marked it stale. Restoring valid data and refreshing recovered the view.
- Reduced-motion preference was emulated for the refresh/recovery and maximum-sized fixture tests. The bundled Anime.js API was present.
- Standard-library Go race tests, build and vet, snapshot validation, and JavaScript syntax checking passed.

Single-machine timings (not performance guarantees):

| Measurement | Result |
|---|---:|
| Go revision interpretation, 250 evidence records | 17.9 µs/op |
| Browser demo JS render, 3 projects / 15 records | 6.1 ms |
| Browser bounded fixture JS render, 50 projects / 750 records | 31.2 ms |
| Twelve project-filter JS renders, bounded fixture | 0.7 ms median; 9.2 ms max |

Browser measurements cover the view's DOM construction and JavaScript, not
network, layout, paint, animation playback or end-to-end latency. The larger
fixture used five evidence records, five reviews and five tasks per project.
It did not stress the maximum history length or assistive technology; these
remain follow-up qualification work.


## M5–M9 acceptance

- M5: combined two explicit synthetic input files using the CLI and browser; project provenance and source age rendered at desktop and mobile widths. Live unauthenticated import of the public Mission Control repository validated.
- M6: three supplied milestones and prerequisite edges rendered at desktop/mobile widths; timeline, history and dependency validation passed.
- M7: browser acknowledgement/restore survived page reload; exact-head failure filtering and mobile overflow containment passed. Node regression covers disappearing and reappearing issues after HEAD changes.
- M8: opt-in local Linux endpoint and browser panel accepted CPU, RAM and root filesystem readings; supported DRM GPU busy was unavailable on the test host and displayed unknown. Default-disabled endpoint verified. No actual local metrics are included in fixtures or screenshots.
- M9: browser verified save/reload/load/delete, compact layout, panel visibility, navigation to hidden sections, search shortcut and mobile overflow containment.
- Bounded M9 stress fixture: five independently valid input files with 50 projects, 250 evidence records, 250 reviews, 250 tasks, 100 milestones and 25 history events per task/milestone (8,750 events). The dependency map capped visible edges at 100 and closed history rendered no event rows until expansion; 25 events were available when expanded.

Single-machine headless Chrome timings: 52.7 ms initial JavaScript render,
median 1.65 ms and max 16.2 ms over twelve project filter interactions. These
measure DOM construction and JavaScript only, excluding network, layout,
paint and animation playback.

## M10 private reverse proxy

Race tests, build, vet and Node tests passed. Authority validation covers
exact opt-in hostname/port matching, malformed configuration and request
authorities, default loopback behavior, local TCP peer checks, and ignored
forwarded headers. A temporary loopback HTTP reverse proxy preserved a
generic configured authority and served the actual synthetic dashboard/API.
Headless Chrome rendered the dashboard through that proxy at desktop and
mobile widths. Tailscale Serve command syntax was checked against installed
CLI help and its official documentation. No Tailscale configuration, access
policy, certificate or phone connection was changed or exercised.

## M11 owner decision inbox

Validated all four explicit observation states, required rationale and scope,
bounded records/IDs and exact official GitHub page link shapes. A local
synthetic browser test displayed all four states, one operator-supplied
public PR page link, no submission controls, status filtering, keyboard
navigation and mobile overflow containment. The official link was not
opened or used to submit anything. Go race/build/vet and Node tests passed.

## M12 Linux PSI and paging

Lightweight Go/Node checks ran before a single browser session; the race suite
ran after stopping the browser. On the local Linux endpoint, CPU, memory and
I/O some PSI windows were available. The second comparable sample provided
swap-in, swap-out and major-fault deltas; first-sample deltas were unknown.
The browser rendered three real trend charts, verified CPU full remains
undefined, showed comparable paging deltas, suppressed stale advisory status
under a simulated elapsed browser clock, and contained mobile overflow.
Parser tests cover malformed PSI, counter resets, missing samples, interval
and history bounds, disabled metrics, and unknown/caution/low advisory cases.
Actual host values are not committed or included in public screenshots.

## M13 local deployment kit

A temporary synthetic state directory verified private file permissions,
binary checksum pinning and tamper rejection, initial validation, atomic
replacement, invalid candidate retention, and rollback including recovery
from an invalid active snapshot. The isolated Linux CLI smoke exercised
init, start, idempotent start, status, live HTTP refresh, replacement,
rollback, stop and restart with the original snapshot retained. No system
service, global configuration, Tailscale setting or public listener is
created by the kit. The same isolated smoke runs in CI.

Initial PR CI exposed a shutdown-time EOF while polling the control socket.
Stop now waits for release of the worker lifetime lock after acknowledging
the fixed stop request. A focused regression reproduces the closing-socket
transition, and the isolated restart smoke was rerun after the correction.

## M14 live mission map

A separate synthetic local browser session rendered nine explicitly supplied
nodes and three declared prerequisite edges. The browser exercised milestone
and CI detail selection, source and freshness labels, reduced motion and
mobile map containment. Missing exact-head CI remains unknown, and hidden
edges are counted rather than inferred. Node tests cover bounded pagination,
declared-only edges and historical CI status.

## M15 delivery analytics

Synthetic browser acceptance showed two dated supplied merges, a 3.0-hour
median review wait from two timestamp pairs and a rounded five-minute median
CI queue wait from two timestamp pairs. Selecting the project with absent
lifecycle timing showed zero dated supplied merges (one undated merge)
and Unknown for both wait medians. Historical CI outcomes
remain distinct from exact-head readiness, and mobile viewport containment
passed. Tests cover date offsets, missing pairs, reversed/future dates,
unknown states, repeated blocking episodes, and undated mission map evidence.

## M16 fleet timeline

A separate synthetic browser session displayed 21 supplied observations,
including milestone/task history, exact-head and historical reported
failures, decisions and merge events; two dates remained unknown. Project/type
filters and search work locally. The failure/decision filters checked
reported current vs historical context, all four decision states, unknown
dates, and existing official page link rendering using temporary synthetic
references. Links were not opened or used for actions. Reduced motion
disabled timeline animation, mobile viewport containment passed, and all
three new panels displayed explicit synthetic-demo labels. Tests cover
chronological offsets, fractional timestamps, absent dates, pagination and
no duplicated current state when history is supplied.
A count-limit synthetic model with 9,350 events yielded 25 visible entries
in a local Node run (approximately 28 ms for collection, sorting and
pagination; not a mobile benchmark). The deterministic test asserts the
page bound rather than machine-dependent latency.

## M17 private PWA

Chromium over a separate synthetic loopback server reported no manifest or
installability errors, an active service worker, and a three-resource cache:
the generic offline HTML, its stylesheet and icon. The mobile viewport
contained both views. The active document dropped its private DOM and model
under simulated offline and failed snapshot refresh; a direct API read failed
rather than returning a cached response. Stopping the isolated server verified
generic fallback navigation with no snapshot, metrics or decisions; its Retry
link restored the online dashboard after restart. Browser migration of a
synthetic legacy acknowledgement preserved the preference as an opaque
SHA-256 fingerprint and removed the old raw key. No real records were stored
or displayed by the offline fallback. Go tests verify manifest fields, PNG
dimensions, cache headers, iOS icon and offline document; Node tests verify
the worker's allowlist, navigation and API exclusion, and fingerprints.

## Defensive privacy follow-up (source audit)

Focused, sequential single-package Go tests cover the same managed loader
on every refresh, rejecting nonprivate file/directory permissions without
replacing the last validated observation, recovery after a valid private
replacement, and a data-free no-store health handler with no snapshot or
metrics access. Added deterministic JS coverage for health scheduling,
request deadlines, stop/cancellation, legacy raw preference consumption
and exclusion of health responses from the PWA cache, to be exercised by
hosted CI. Local race/build/browser/JS-unit suites are intentionally deferred
to the assigned heavy slot; no live deployment or tailnet policy changes.

## Workstation resource visibility

Focused local Go and JS tests cover aggregate memory byte conversion,
invalid/missing/zero counters, swap absence, Linux tmpfs versus ramfs and
non-RAM-backed filesystems, capacity bounds, measured warning precedence,
missing PSI and stale-advice suppression. Tests use disk-backed
project-local temporary storage. No browser automation, local race suite,
full build or live deployment was performed in this resource slot. Live
host capacity values are not included in fixtures or tracked files.
