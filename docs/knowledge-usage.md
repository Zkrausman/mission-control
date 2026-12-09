# Optional knowledge-provider usage aggregates

Mission Control accepts one explicit local `knowledge-usage/v1` JSON
snapshot as an optional, independent data source. No provider is executed
or contacted and no event ingestion, indexing, account access or file
discovery is added. The input must already contain aggregate observations
assembled by an authorized exporter. This feature is disabled by default.

- [Structural JSON Schema](knowledge-usage-v1.schema.json)
- [Explicitly synthetic example](../fixtures/knowledge-usage-demo.json)

The Go importer additionally enforces exact member spelling, no duplicate
members, maximum 64 KiB input and 12 levels of nesting, distinct numeric
provider slots 1–16, count and timestamp consistency, and cross-count
invariants below. Unknown or malformed input does not replace the fleet
snapshot or expose raw input or filenames. Only the validated typed
aggregate view is emitted.

## Input contract

| Field | Meaning |
|---|---|
| `schema` | Required exact string `knowledge-usage/v1`. |
| `synthetic` | Optional demo marker. Set true for synthetic data. |
| `generated_at` | Required RFC3339 export timestamp. |
| `window.start`, `window.end` | Common reporting interval, end after start, no longer than 366 days; end cannot follow export timestamp. |
| `providers` | One to sixteen distinct generic numeric slots. The mapping to actual services stays with the operator, not in the file. |
| `providers[].observed_at` | Optional evidence collection timestamp, at or after window end and no later than export. Missing means unknown observation age. |
| `providers[].searches` | Counts of provider search operations in fixed modes: lexical (keyword/token), semantic (meaning), hybrid (combined), other (explicitly counted unmapped mode). |
| `providers[].reviewed` | Counts of reviewed decision groups, defined below. |
| `providers[].latency_p95_ms` | Optional reported search latency percentile in milliseconds, finite and 0–600,000. Not recomputed or averaged across providers. |
| `providers[].latency_samples` | Optional measured search latency sample count. Zero is valid only without a p95. Cannot exceed known search total. |
| `reviewed_across_providers` | Optional exporter-deduplicated reviewed-group counts covering all slots in the same window. Never inferred by adding per-provider unique groups. |

All count fields are nonnegative integers at most 1,000,000,000.
Absent or JSON null count/latency fields are unknown, not zero. Null or
absent count objects mean all their fields are unknown. A reported zero is
a measured zero. The exporter must assign each search operation to one
mode. Displayed provider-operation totals require each constituent mode
to be known; the cross-provider mode sum requires complete slot coverage.
They do not represent distinct user searches.

### Review groups

`unique_decision_groups` counts unique groups that were actually reviewed,
deduplicated by the exporter within the reporting window and provider slot.
`supported`, `partial`, and `unsupported` are mutually exclusive review
classifications, and when all are known must partition the known unique
count. A partial classification cannot sum above a known unique count.
`reviewed_misses` and `reused_decision_groups` count explicitly reviewed
groups with retrieval misses or observed reuse, respectively. These subsets
may overlap each other or the support classes; neither is inferred from
another count. Each must not exceed the known unique group count.

For the optional cross-provider aggregate, the exporter must deduplicate
all included provider groups and explicitly classify the union. Its known
unique count cannot be smaller than any supplied per-provider count or
greater than their sum when all are known. If cross-provider deduplication
is unavailable, omit the aggregate or its unavailable fields. Mission
Control will not invent a global unique-group total.

Do not supply any vendor or project names, query content, document
identifiers, hashes, credentials, paths, raw events, or arbitrary labels.
The schema contains no string identity field other than the version and
validated timestamps. Use numeric slots and aggregate measurements only.

## Local setup

Direct serve with the bundled synthetic example:

```sh
mission-control serve --snapshot fixtures/demo.json --knowledge-usage fixtures/knowledge-usage-demo.json
```

For an intentional new managed Linux deployment, use its existing
`local init` command with the optional `--knowledge-usage FILE` flag.
The operator-supplied path is normalized once and stored only in the
private local config; omitting the flag leaves the existing behavior
disabled. This is not an automatic update to a running deployment.
The exporter should atomically replace the selected regular file after
validating its contents. The app reads only that explicit path, never
writes it, and exposes no path selector over HTTP.

The read-only `GET /api/knowledge-usage` response has `state`
(`disabled`, `unavailable`, or `ready`), `read_at`, and `freshness`
(`unknown`, `stale`, or `fresh`). A ready view has the typed
`snapshot`; disabled/unavailable views have a generic reason and no
snapshot. A reporting window ending more than 24 hours ago is stale even
if it was re-exported recently. An export timestamp ahead of the reader
clock is unknown (more than five minutes ahead is invalid). Provider age
is unknown when its timestamp is missing. Stale observations are marked,
not interpreted as current. The dashboard reads once when connected and
only refreshes on explicit request; its local freshness display advances
with elapsed time. It never caches observations offline.

## Acceptance evidence

Focused Go tests cover schema validation (including duplicate/unknown
members, count and window consistency, deduplication bounds and invalid
replacement), bounded regular-file reads and no-write/no-path export
semantics, no-store GET-only API behavior and inherited HTTP authority
checking. Focused JS tests cover incomplete coverage, no inferred
deduplication, zero versus unknown, and timestamp-accurate stale states.
All temporary tests use disk-backed project-local storage. Full race,
browser acceptance, full builds and deployment are deferred to the
assigned exclusive slot; hosted CI runs the broader suite.
