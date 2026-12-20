---
title: Mission Control repository delivery harness
ticket: FLEET-504
---

The root guide, ticket-delivery skill and three repository-scoped role descriptors
adopt single-writer implementation and one fresh blind review. Role descriptions
do not establish a sandbox or change global tool permissions. No provider
integration, runtime behavior, service configuration, or access change is made.

The new PR-only CI job runs Git fixture tests and checks the proposed commit range.
It flags test deletion or rename, newly added Go/Node/Python test-skip forms, and
new dependency names in Go and Node manifests. Version updates and unchanged
backlog remain out of scope. It is a focused textual guard, not proof of runtime
safety and not a replacement for review.

An approved exception is the exact emitted JSON line in
`.github/diff-approvals`, introduced in a separately reviewed base change.
Each entry binds the rule, path, pre/post Git object IDs and dependency if present.
Proposed-change markers cannot approve themselves. Remove spent entries.

Local checks: `python3 scripts/test_diff_guard.py`, committed-diff check,
`go test -race ./...`, build, vet, embedded Node tests, and temporary deployment and
private-service fixtures. Hosted CI, independent review, merge and real deployment
are separate and are not implied by this document.
