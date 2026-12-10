# Optional sanitized Gelt health summary

Mission Control can read one explicitly selected `gelt-health/v1` JSON file.
The feed is disabled by default. Mission Control does not locate Gelt files,
read Gelt journals or control files, run a Gelt command, contact a provider,
or perform a trading or journal action. An exporter outside Mission Control
must supply the sanitized summary.

- [Structural JSON Schema](gelt-health-v1.schema.json)
- [Synthetic demonstration](../fixtures/gelt-health-demo.json)

The contract allows only recorded control status, journal health and fixed
aggregate counts. Provenance is explicit and fixed: the control values are a
caller-supplied recorded local control snapshot; journal status counts are
caller-supplied analytical aggregates. Mission Control does not authenticate
either source or its author. These observations do not establish live account,
broker, risk, or trading readiness.

The summary contains no P&L, positions, plan or symbol names, row IDs, hashes,
paths, credentials, raw journal content, free-form labels, or action controls.
Only fixed status enums, timestamps, booleans and bounded integer counts are
accepted. Missing or null counts remain unknown; zero is a measured zero.
Counts are never inferred. The journal must be marked unavailable, missing,
or invalid without counts when its source cannot be summarized safely.

The importer rejects duplicate, unknown or mis-cased JSON members; input over
32 KiB; nesting over eight levels; unsupported provenance; inconsistent status
totals; and timestamps more than five minutes ahead. An export or available
control/journal observation older than 24 hours marks the feed stale. Invalid replacement files produce a generic
unavailable view; file names and raw bytes never appear in the API response.

Use an explicit file with direct serve:

```sh
mission-control serve --snapshot fixtures/demo.json --gelt-health ./gelt-health.json
```

For a managed Linux install, pass `--gelt-health FILE` to `local init`. The
configured path is stored only in the private local config. The API is a
same-authority, no-store `GET /api/gelt-health` endpoint with no path selector.
The connected dashboard reads the typed summary once on entry and discards it
on disconnect, hide, or page exit; neither service worker stores the data.
The synthetic fixture is for tests and previews only.
