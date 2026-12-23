# Documentation map

Use the [README](../README.md) for the product summary and synthetic quickstart. The [Mission Control wiki](https://github.com/Zkrausman/mission-control/wiki) carries the longer guides for architecture, privacy, operations, and contributions.

## Repository guides

| Guide | Scope and status |
|---|---|
| [Fleet snapshot refresh](fleet-snapshot-refresh.md) | Reviewed owner-run collection, replacement and rollback |
| [Sanitized Gelt health](gelt-health.md) | Implemented optional bounded `gelt-health/v1` summary; disabled by default, no raw journal or action controls |
| [Knowledge-usage aggregates](knowledge-usage.md) | Implemented optional local input; disabled by default |
| [Resource coordination](resource-coordination.md) | Implemented managed Linux ledger and read-only dashboard view; records manual observations and never dispatches jobs |
| [Friction inbox triage](friction-inbox-triage.md) | Implemented private read-only triage and history views with a separate local disposition sidecar |
| [Friction inbox SQLite migration](friction-inbox-migration.md) | Migration, private system service, ongoing sync and rollback replay |
| [Delivery evidence](delivery-evidence.md) | Implemented optional Linux file reader and no-store API; no dashboard panel is included |
| [React migration preview](../frontend/README.md) | Isolated preview candidate; the installed Go dashboard remains in use |
| [Approved icon asset](mission-control-icon.md) | Existing compass/radar artwork and asset references |
| [Third-party notices](../THIRD_PARTY.md) | Licenses for bundled third-party assets |

## Data examples

- [`fixtures/demo.json`](../fixtures/demo.json) is the synthetic fleet snapshot used by the quickstart.
- [`fixtures/knowledge-usage-demo.json`](../fixtures/knowledge-usage-demo.json) is an explicitly synthetic aggregate example.
- [`fixtures/delivery-evidence-demo.json`](../fixtures/delivery-evidence-demo.json) is an explicitly synthetic aggregate example.
- [`fixtures/gelt-health-demo.json`](../fixtures/gelt-health-demo.json) is an explicitly synthetic health summary.

The fixture files are examples only. Use validated, sanitized observations that you explicitly export for your own local run.
