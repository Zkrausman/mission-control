# Project visibility observations

Project snapshots may include an optional repository visibility observation:

| Field | Values | Meaning |
|---|---|---|
| `visibility` | `public`, `private`, `unknown` | The observed repository visibility. |
| `visibility_observed_at` | RFC 3339 timestamp | When that visibility was observed. |
| `visibility_source` | `github_public_api`, `owner_supplied` | Which approved source supplied the state. |

All three fields must be present together. A legacy project with none of them
remains **Unknown**; the dashboard does not infer visibility from a project
name, URL, or missing repository. Unsupported or stale metadata is never
presented as a current state. Stale observations are labeled “Last observed”
with their source and timestamp.

The unauthenticated GitHub metadata reader accepts only an explicit public
repository response. Private visibility can be supplied by the owner in a
local snapshot; the dashboard renders its source category without publishing
private repository identifiers or source text.

CI and test rows continue to show their own supplied status, observation age,
and provenance. They do not establish repository visibility.
