# Mission Control

![Mission Control compass mark](internal/dashboard/static/icons/icon-192.png)

**A local-first, read-only dashboard for explicitly supplied engineering delivery evidence.** Mission Control puts project health, exact-head CI and test observations, review status, owner tasks, milestones, and recent activity in one responsive view.

**Project status:** pre-release. No public release is published from this repository.

## Try the synthetic demo

Requires Go 1.26 or newer.

```sh
go run ./cmd/mission-control validate --snapshot fixtures/demo.json
go run ./cmd/mission-control serve --snapshot fixtures/demo.json
```

Open [http://127.0.0.1:8080](http://127.0.0.1:8080). The bundled fixture is synthetic. To view your own exported data, pass its path explicitly:

```sh
go run ./cmd/mission-control validate --snapshot ./delivery-snapshot.json
go run ./cmd/mission-control serve --snapshot ./delivery-snapshot.json
```

Use sanitized, generic records; do not put credentials, private paths, or sensitive project details in a snapshot. Direct `serve` mode reads its configured files without rewriting them; managed local mode has a separate explicit, validated replace and rollback workflow.

Optionally add `--queue-view FILE` to `serve` for a read-only `fleet.runtime_queue_view.v1` snapshot in Overview. The dashboard reads a regular file of at most 4 MiB on refresh and omits filenames and private annotations. When disabled or unavailable, the queue links to the existing Linear ticket sequence. Queue observations never change ticket eligibility.

## What it does

- Shows reported outcomes alongside their source, timestamp, freshness, and relationship to the supplied project head. Missing or unverified evidence stays unknown.
- Organizes supplied tasks, decisions, milestone history and declared prerequisites, and review/CI observations for human inspection.
- When configured behind the owner-authorized local Tailscale Serve proxy, provides a private friction inbox with read-only triage and history views; reviewed dispositions live in a separate local sidecar.
- Can import bounded metadata from explicitly named **public** GitHub repositories with the optional `github-snapshot` command. That command is unauthenticated and read-only; the dashboard itself does not contact GitHub.
- Offers opt-in local features for aggregate system pressure, knowledge-usage data, cooperative resource coordination, and an explicitly selected sanitized Gelt health summary. Each feature has a separate local setup and data boundary.

## Data and safety boundaries

The default server listens on loopback. It reads only the local input paths you explicitly provide, validates bounded JSON, and serves the embedded dashboard and its read-only APIs. It does not discover repositories or accounts, run checks, submit approvals, dispatch work, or send your local snapshots anywhere. Readings and acknowledgements describe supplied or local observations; they are not independent verification or upstream actions.

The optional GitHub importer makes bounded public read requests only for the repositories you name. Optional local metrics and aggregate files are disabled unless explicitly enabled. Mission Control is not an offline data store: the installable shell does not cache project observations.

## Documentation

| Start here | Covers |
|---|---|
| [Documentation map](docs/index.md) | Repository guides, schemas, and feature status |
| [Mission Control wiki](https://github.com/Zkrausman/mission-control/wiki) | Getting started, architecture, privacy, operations, and contributing |
| [Fleet snapshot refresh](docs/fleet-snapshot-refresh.md) | Reviewed owner-run collection, replacement and rollback |
| [Knowledge-usage contract](docs/knowledge-usage.md) | Optional aggregate input, validation, freshness, and local setup |
| [Resource coordination](docs/resource-coordination.md) | Managed Linux ledger and read-only dashboard view |
| [Friction inbox triage](docs/friction-inbox-triage.md) | Private triage/history views and local disposition import |
| [Delivery-evidence contract](docs/delivery-evidence.md) | Optional Linux aggregate reader/API; dashboard presentation is not included |
| [Sanitized Gelt health guide](docs/gelt-health.md) | Optional bounded control and journal aggregates; no raw journal or action controls |
| [React migration preview](frontend/README.md) | Isolated candidate; not the installed dashboard |
| [Third-party notices](THIRD_PARTY.md) | Bundled asset notices |

## License

Original Mission Control code is licensed under the [MIT License](LICENSE). Bundled third-party assets retain their own license terms and notices; see [third-party notices](THIRD_PARTY.md).
