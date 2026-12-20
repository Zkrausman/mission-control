---
name: ticket-delivery
description: One-pass repository delivery for scoped Mission Control changes.
---

# Ticket delivery

1. Assign one writer. Freeze scope, expected behavior and regressions. Keep owner-controlled actions separate from implementation.
2. Test the actual entry point using synthetic snapshots and temporary fixtures. Run the applicable existing CI checks, `git diff --check`, and `git status --short`; list gaps rather than treating unrun checks as passed.
3. Send only the frozen spec and complete patch to one fresh read-only reviewer using the [review packet](references/review-packet.md). Use `gpt-6-luna` (max) for routine work or `gpt-6.2-sol` (high) for access, privacy or data-boundary changes.
4. On PASS, verify exact-source local checks and hosted CI. On REAL BUG, reproduce it, fix only the reported problem with the same writer and rerun focused regression checks. Record the reviewed SHA and correction separately; no second review. STATUS: BLOCKED means stop with the exact missing proof.
5. Record base, head, tree, review outcome, checks, and mergeability in the PR. Stop if evidence is stale, scope changes or checks fail. No merge or deployment without the appropriate authority.
