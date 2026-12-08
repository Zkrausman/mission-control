# Roadmap

## M1 · Local snapshot dashboard

Delivered: typed bounded JSON snapshot, synthetic fixture, loopback-only read-only dashboard, strict validation, stale and unknown evidence states, filtering, CLI validation and serving, and deterministic tests.

## M2 · Read-only GitHub metadata adapter

Implemented locally as an opt-in adapter that reads bounded project, workflow, and open pull request review metadata from explicitly named public GitHub repositories. It is unauthenticated and read-only, avoids repository-content crawling, and records source and observation time. Live GitHub endpoint acceptance remains unverified.

## M3 · Owner-supplied task evidence and history

Allow task status evidence supplied by the owner and retain a local, inspectable history of changes. Preserve provenance and make missing or stale updates visible.

## M4 · Accessibility and performance polish

Improve keyboard and screen-reader workflows, validate color contrast and responsive behavior, and profile larger snapshots before setting performance budgets.
