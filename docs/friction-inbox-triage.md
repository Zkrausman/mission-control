# Friction inbox triage

The private friction inbox reads the existing append-only local report file through the owner-authorized `GET /api/friction-reports` route. The **Needs triage** view is the default. **All / History** includes records with dispositions. The browser has no disposition or source-file write controls. Both views use the same bounded, sanitized report reader and are not cached by the service worker.

Disposition records live in a separate owner-private sidecar in managed Mission Control state. Missing or unknown records remain in triage. A corrupt or unavailable sidecar does not hide reports; the response is marked partial. A tracked issue is still an open source report and is not presented as fixed.

## Dispositions

The sidecar uses version 1 JSON. Each report ID may appear once.

| Value | Required fields | Meaning in the dashboard |
|---|---|---|
| `tracked_in_linear` | `reference` is a FLEET issue key; `verified` is `true` | Tracked in Linear; the source report remains open until a verified fix is recorded |
| `resolved` | `reference` is a merged Mission Control commit SHA or pull request URL; `verified` is `true` | An operator verified the fix is merged |
| `duplicate` | Optional `reference` is a FLEET issue key or report ID | Duplicate of the referenced item, when supplied |
| `no_action_needed` | No reference; `verified` omitted or `false` | Operator reviewed the report and decided no action is needed |

`verified` is an operator attestation. The importer validates field shape and consistency; it does not contact Linear, GitHub, or another service to verify the claim. Review the underlying evidence before marking an item tracked or resolved. Do not use a Linear issue key as proof of a fix.

An existing verified `tracked_in_linear` record may transition to `resolved` only with a verified merged-fix reference. Other changes to an existing disposition are conflicts; records cannot be downgraded or relabeled through import.

Illustrative synthetic input:

```json
{
  "version": 1,
  "dispositions": [
    {
      "report_id": "fr-00000001",
      "disposition": "tracked_in_linear",
      "reference": "FLEET-999999",
      "verified": true
    }
  ]
}
```

## Local import

Use a vetted owner-private disposition file. The command requires an initialized managed local Mission Control state directory. Keep the input file owner-only (`0600`) and avoid symlinked paths.

```sh
mission-control local import-dispositions --file /path/to/vetted-dispositions.json --dry-run
mission-control local import-dispositions --file /path/to/vetted-dispositions.json
```

The preview prints new, updated, and unchanged counts only and never writes. Preview and apply validate the merged ledger against the same record-count and serialized-size limits, so a combined over-limit ledger is rejected before the sidecar changes. An apply atomically replaces only `friction-dispositions.json` in the private Mission Control state directory and leaves the append-only reports file untouched. Re-importing an identical record is a no-op. A conflicting transition for an existing report ID or any invalid record rejects the entire import without changing the sidecar. The CLI holds the existing managed-state lock across the sidecar read/merge/write, so concurrent imports serialize. The command does not log report text or IDs.

The dashboard performs only GET requests for these views. It does not write dispositions or source reports. Treat the report IDs and the sidecar as private local data; do not commit real disposition files, report identifiers, or report contents.

## Bounds and incomplete input

The reader limits the source to 2 MiB, 2,000 lines, and 16 KiB per line; each response contains at most 100 reports. Triage filtering and the sidecar join happen before that 100-report page limit, so an older untriaged report can still appear when newer reports have dispositions. Cursor pagination keeps both views bounded. Malformed lines and lines omitted beyond the 2,000-line scan limit are labeled partial. A file over the byte limit or a source that cannot be read is labeled unavailable. Neither state should be read as a complete triage count or an empty inbox.

The proposed whole-source SQLite migration and recovery procedure is documented in [Friction inbox SQLite migration](friction-inbox-migration.md). The migration reader is separate from these UI limits; the legacy JSONL reader remains active until an explicit successful cutover.
