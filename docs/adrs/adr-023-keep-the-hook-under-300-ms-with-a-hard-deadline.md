# ADR-023: Keep the Hook Under 300 ms, with a Hard Deadline

## Status

Accepted

## Date

2026-10-30

## Decision

The Copilot Studio endpoint answers in under 300 ms at p95. This extends pack ADR 12 with a hard deadline.

- **Hard deadline:** the handler has a 700 to 800 ms timeout. When it fires, it returns our own failure answer as an explicit HTTP 200.
- **Nothing slow on the path:** policy and signing keys are preloaded, and connections stay warm. It never calls Graph, Purview, a model or the database while answering.
- **Tolerant decoding:** unknown fields and API versions are accepted. Real payloads captured in Sprint 0 are committed as fixtures.
- **Replies:** both allow and block are HTTP 200. Any other status triggers the environment's error behaviour.
- **One stable hostname:** the federated credential embeds the exact URL. `hook.<domain>` points at DAE during Sprint 1 and moves to UAT by DNS at the Thu 26 Nov cut, so nothing changes on Microsoft's side.
- **Measurement:** DAE is in Europe, so we measure Auro's own time there. End-to-end numbers come from UAT.

## Rationale

Microsoft waits under one second, including network and TLS, and then applies the environment's setting, which defaults to Allow. The target leaves margin. The deadline means a slow check still gets our answer instead of Microsoft's default.

## Consequences

- Policy must be in memory, so every replica has to pick up changes (ADR-027).
- The hook can't do slow checks, such as large attachment analysis, without a size cap.
- OpenFGA is database-backed, so relationship checks on this path are measured in A-007.
- The DNS move on Thu 26 Nov is a planned step, and it leaves one day before the first rehearsal.
