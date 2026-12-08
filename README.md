# Mission Control

Mission Control is a local-first, read-only dashboard for engineering delivery evidence. M1 accepts one explicitly supplied JSON snapshot containing generic project records, CI and test evidence, review status, and stalled or awaiting-owner tasks. The dashboard does not discover repositories, run commands, connect to accounts, or send snapshot contents anywhere.

## Run the synthetic demo

Requires Go 1.26 or newer.

```sh
go run ./cmd/mission-control validate --snapshot fixtures/demo.json
go run ./cmd/mission-control serve --snapshot fixtures/demo.json
```

Open [http://127.0.0.1:8080](http://127.0.0.1:8080). The server binds only to a loopback IP. Pass another explicit snapshot path to view your own exported data:

```sh
go run ./cmd/mission-control validate --snapshot ./delivery-snapshot.json
go run ./cmd/mission-control serve --snapshot ./delivery-snapshot.json --addr 127.0.0.1:8090
```

The path is read once at startup, capped at 1 MiB, and kept in memory for the lifetime of the process. The web server exposes only the embedded dashboard and the supplied snapshot API. It does not serve arbitrary files or execute programs.

## M2 · Public GitHub metadata

The optional `github-snapshot` command fetches public repository metadata, up to 10 recent workflow runs, up to 10 open pull requests, and up to 100 reviews for each returned pull request. It accepts only explicitly supplied `OWNER/NAME` values, up to five repositories per call. It makes bounded `GET` requests to `api.github.com`, sends no authorization header, refuses private or unavailable repositories, does not follow redirects, and never reads repository files or writes to GitHub. Responses are capped at 256 KiB each. Snapshot JSON is written to standard output for you to save or pipe explicitly:

```sh
go run ./cmd/mission-control github-snapshot --repository example/atlas-service > github-snapshot.json
go run ./cmd/mission-control validate --snapshot github-snapshot.json
go run ./cmd/mission-control serve --snapshot github-snapshot.json
```

This adapter is read-only and unauthenticated. Its tests use only synthetic JSON fixtures and an in-memory HTTP transport; no live GitHub endpoint was contacted during development.

## Snapshot format

See [`fixtures/demo.json`](fixtures/demo.json) for a complete synthetic example. Version 1 has four collections: `projects`, `evidence`, `reviews`, and `tasks`. Each record has a stable generic ID, project ID, explicit status, and provenance (`source`, plus an optional reference). Evidence kinds are `ci` and `test`; evidence statuses are `passed`, `failed`, `running`, and `unknown`; review statuses are `approved`, `changes_requested`, `pending`, and `unknown`; task statuses are `open`, `in_progress`, `stalled`, `awaiting_owner`, `done`, and `unknown`. Timestamps use RFC3339. Missing observation timestamps or explicit `unknown` statuses stay visible as unknown. Evidence older than 24 hours is labeled stale by the browser; this age is a display rule, not a claim about whether a check is still valid.

The decoder rejects unknown JSON fields, duplicate IDs, invalid statuses or references, malformed or future timestamps, absolute filesystem paths, credential-like strings, oversized files, and collections beyond 50 projects or 250 records of each other type. Keep supplied records generic and remove private project names, paths, credentials, and other sensitive details before importing. The synthetic fixture contains no live telemetry. The Go implementation has no third-party dependencies.

## Checks

```sh
go test -race ./...
go build ./...
go vet ./...
```

The same standard-library-only checks run in GitHub Actions.
