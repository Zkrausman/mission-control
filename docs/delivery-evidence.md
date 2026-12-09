# Proposed next milestone · Delivery evidence and harness friction

**Status:** opt-in Linux file-reader and fixed no-store read-only API candidate. No installed PWA, coordination, or deployment change. The loader is disabled unless explicitly configured.

Mission Control may eventually display **only explicitly supplied aggregate
observations** about delivery progress and harness friction, alongside the
existing cooperative reservation and measured resource-pressure panel.
The aim is to reason about actual wait, repeated checks and evidence coverage,
not to score people, infer productivity, or mandate a workflow.

## Local contract

- [Structural JSON Schema](delivery-evidence-v1.schema.json)
- [Synthetic fixture](../fixtures/delivery-evidence-demo.json)
- Standard-library typed Go decoder: `internal/deliveryevidence`

One operator-selected regular local file is supported on Linux, disabled by default.
The exporter (outside Mission Control) owns deduplication, classification,
comparison, and aggregation from authorized local observations. Mission Control
will not discover files, read conversations, invoke a harness or tool, receive
raw event streams, contact providers, retrieve account tokens, or submit work.
There is no project, person, model, provider, job, thread or run identifier,
hash, path, prompt, response text, credential, command, URL or arbitrary label
in this contract. The single aggregate cohort is documented by the exporter
outside this file, not identified on the dashboard.

The decoder bounds the UTF-8 document to 16 KiB and nesting to eight levels;
rejects unknown, mis-cased or duplicate members, trailing values, arrays,
invalid types, and ambiguous/inconsistent counts. Count/sample fields are
nonnegative integers at most 1,000,000; summed integer values are at most
2^53−1 so they are exact in a browser. The structural schema cannot express
all cross-field constraints; the Go decoder is authoritative for those.
The only strings are the exact version and RFC3339 timestamps.

| Field | Meaning |
|---|---|
| `schema` | Exact `delivery-evidence/v1` |
| `synthetic` | Optional boolean; must be true for synthetic evidence |
| `generated_at` | Export time, not evidence time |
| `window.start`, `window.end` | Half-open common reporting window, start < end ≤ generated_at, at most 31 days |
| `work` | Distinct observed work items: completion, stalls and measured elapsed time |
| `milestones` | Distinct observed milestones and evidenced completions |
| `verification` | Observed check attempts, comparable repeat coverage and measured verification duration |
| `responses` | Explicitly observed and assessed task responses, including receipt-only classifications |
| `token_usage` | Actual reported token counts with independent coverage by metric |

All groups and aggregate fields are nullable/optional. Missing or null means
**unknown**. A reported zero is a measured count of zero, not a default.
A known subset count may not exceed a known parent count, even when an
intermediate denominator is absent. Do not assume missing input is an empty
window or that the observed cohort is the entire engineering fleet.

## Definitions and coverage

All counts refer to the same supplied window. A producer is responsible for
avoiding overlapping or duplicate units; Mission Control does not infer or
combine independent cohorts. For work and milestones, count distinct units
locally and count each unit once per metric even when several observations
occurred in the window.

| Aggregate | Definition |
|---|---|
| `work.observed_items` | Distinct work items with a supplied observation within the window |
| `work.completed_items` | Subset with an evidenced completion **in** the window, not inferred from an acknowledgement |
| `work.stalled_items` | Subset with an explicitly evidenced stall in the window; may overlap completions |
| `work.elapsed.samples`, `total_ms` | Distinct completed items with comparable explicit start/end pairs wholly inside the window, sum of their measured elapsed milliseconds |
| `milestones.observed`, `completed` | Distinct observed milestones and subset with evidenced completion within the window |
| `verification.observed_checks`, `completed_checks` | Distinct check attempts observed in the window and subset with evidenced completion |
| `verification.repeat_eligible_checks` | Observed attempts classified with sufficient evidence to compare a prior comparable check within the window; no prior comparable check or missing comparison evidence is not eligible |
| `verification.unchanged_head_repeat_checks` | Eligible later attempt known to have the same exact head, check identity and relevant execution inputs/settings as a prior attempt; compare locally, export counts only |
| `verification.duration.samples`, `total_ms` | Completed checks with explicit comparable start/end pairs wholly inside the window; sum of those elapsed milliseconds |
| `responses.observed_responses` | Explicitly supplied task-response observations within the window |
| `responses.assessed_responses` | Subset with an explicit delivery-evidence disposition supplied by an authorized reviewer/exporter |
| `responses.receipt_only_responses` | Assessed subset explicitly classified as acknowledgement/receipt without the requested delivery evidence; **not inferred** from response length, wording, or a missing artifact |
| `token_usage.observed_invocations` | Distinct explicitly observed invocations; neither guessed nor inferred from responses |
| `token_usage.input`, `output`, `total` | Independent pairs of `samples` (invocations with the corresponding actual reported count) and `total_tokens` (sum of exactly those reported values). The total metric requires an actual reported total. |

A measured duration is not necessarily CPU time or a mutually exclusive span.
Overlapping work/checks can make the sum exceed wall-clock reporting time;
do not subtract verification from work elapsed, add them together as billable
time, or interpret repeat checks as wasted time. Round measured nonnegative
intervals down to whole milliseconds consistently. Each interval must fit
inside the window, so the sum is bounded by measured samples × window length.

Each duration/token pair with a known sum must also have a known **positive**
sample count. Zero samples with an unknown sum means no measured values,
not zero time or zero token consumption. A positive sample count with
measured zero is valid; a known sample count with unknown sum is partial.
Display denominators, coverage, and unknown values rather than extrapolating.
Token totals are actual provider/harness reported counts only: no estimates,
model charges, inferred totals, or summing separately reported input/output
metrics with unknown or different coverage. Do not add cached or reasoning
subcounts or deduce missing values.

The exporter may report all groups as unknown. There is no required
minimum count, success threshold, quality score, automatic work priority,
or incentive to pad evidence. A repeated unchanged-head verification may
be required by an independent reviewer or process and is not presumed waste.

## Freshness and future UI

On read, reject export timestamps more than five minutes ahead of the reader.
A future timestamp within that allowance remains unknown until current.
A window ending more than 24 hours ago is stale regardless of re-export;
a stale observation remains visible as historical with its window and coverage,
never as current readiness.

After integration acceptance, use a **single optional read-only resource
control desk panel**, not a new coordination engine.

- Existing coordination status continues to show the recorded heavy-slot holder (active job and
  its supplied label, not a person identity), queue and lease expiry; a stale or expired lease remains
  held until manually resolved. Do not invent ownership from aggregate data.
- Keep measured memory availability, CPU/PSI, swap, disk and tmpfs pressure
  separate from history. Their sampling/freshness semantics do not change.
- Show elapsed and verification time as observed sums with sample counts
  and coverage. Where both parts are known, show a sample mean for measured
  durations only (not full-cohort or wall time). Show milestone completions,
  stalls, assessed receipt-only responses and unchanged-head repeats with
  their respective denominators (no percent when denominator is unknown/zero).
- Show token input/output/direct total separately, each with coverage and
  explicit unknowns. No costs, predictions, goals, or rankings.
- A disabled input, invalid/unavailable input, and ready but partial/stale
  observation remain distinct. Keep the reporting window and export timestamp
  visible; no raw input or filename in responses or browser storage.

## Explicit local use

```sh
mission-control serve --snapshot fixtures/demo.json --delivery-evidence fixtures/delivery-evidence-demo.json
```

For a new intentional managed Linux install, use `local init --snapshot FILE
--delivery-evidence FILE` with the appropriate private state directory and
existing authority configuration. No runtime HTTP path selector exists.
Other operating systems report a configured file unavailable rather than use
a less strict reader. The exporter should atomically replace the same
regular file. `GET /api/delivery-evidence` returns only `state`, `read_at`,
`freshness`, validated `snapshot` if ready, and a generic reason otherwise.
Invalid replacements never overwrite the fleet snapshot.

## Integration / acceptance sequence

1. Finish React parity, independent reviews and private browser/PWA acceptance.
2. Add only an explicit optional file-loader path using bounded regular-file
   reads and a typed no-store GET view, behind the existing exact authority
   guard. No raw bytes/path in API output. Require atomic producer replacement;
   invalid replacements return generic unavailable, not an invented zero or
   silently mislabeled last-good. The endpoint and explicit opt-in file loader are now implemented in the runtime candidate; installation remains gated.
3. Render the aggregate panel in the existing React resource desk; preserve
   foreground privacy checks, reduced motion, mobile layout and read-only
   boundaries. Explicit refresh only; no telemetry polling.
4. Run focused contract and presentation tests, independent delta review,
   hosted exact-head CI, then verify the authorized private desktop/mobile
   entry points in the exclusive slot. Keep optional private input local and
   never include it in fixtures, logs, public source, or artifacts.

The milestone explicitly excludes raw evidence collection, workflow mandates,
automatic scheduling, approval submissions, remote commands, and publication
or deployment of local data.
