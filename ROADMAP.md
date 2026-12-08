# Roadmap

## M1 · Local snapshot dashboard

Delivered: typed bounded JSON snapshot, synthetic fixture, loopback-only read-only dashboard, strict validation, stale and unknown evidence states, filtering, CLI validation and serving, and deterministic tests.

## M2 · Read-only GitHub metadata adapter

Implemented locally as an opt-in adapter that reads bounded project, workflow, and open pull request review metadata from explicitly named public GitHub repositories. It is unauthenticated and read-only, avoids repository-content crawling, and records source and observation time. Live GitHub endpoint acceptance remains unverified.

## M3 · Owner-supplied task evidence and history

Implemented: owner-supplied chronological task history with provenance, shared JSON view, exact SHA evidence interpretation, and bounded reload with stale last-good retention. The owner maintains the input history.

## M4 · Accessibility and performance polish

Implemented: improved typography, keyboard focus, skip navigation, responsive tables, visible refresh state, and expandable task history. Further assistive technology and large-snapshot benchmarking remain follow-up work.
