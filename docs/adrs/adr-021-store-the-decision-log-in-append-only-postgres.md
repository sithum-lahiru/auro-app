# ADR-021: Store the Decision Log in Append-Only Postgres

## Status

Accepted

## Date

2026-10-30

## Decision

The decision log is an append-only Postgres table. This answers pack ADR 03.

- `internal/decisionlog` is the one package that writes to it. Connect sends observed events through the Auro API (ADR-005).
- From Sprint 3, each record is hash-chained to the previous one (V-001), and a nightly archive goes to write-once storage.

### Writes for the demo

- The gateway path writes synchronously.
- The hook answers first, then writes through a bounded in-memory queue, because ADR-023 keeps the database off its hot path.

A crash can lose a queued hook record, so this is a recorded demo shortcut. Three routine cases can too, and each is logged (AURO-18): the database refuses the row for its data, the drain at shutdown runs out of time, or a restart clears a record whose write never succeeds. Before V-001, we decide how every path reaches one ordered writer. Group commit is the leading option, because the pilot's 50 requests per second is normally well within Postgres's range and it loses nothing on a crash. It would need an exception to ADR-023.

## Rationale

Postgres is already in the stack, it's easy to operate, and it needs no new component in client installs. ClickHouse can come later if volume needs it.

## Consequences

- Querying the log is plain SQL.
- The demo can lose a hook record in a crash, when the database refuses its row, when the drain at shutdown times out, or when a restart clears a stuck write. Each breaks "no unlogged path" until it's fixed.
- A hash chain needs one ordered writer, which limits write throughput.
- Very high volume may need a different store.
- `decisions.model_response` is a second append-only table, written by `internal/decisionlog`, with the model that served each model call the Authorizer allowed at the gateway, because the decision's own row is written before the response and can't change (AURO-336).

## Alternatives Considered

- Local durable spool: not chosen for now, because it needs a persistent disk per pod.
- A message broker: rejected for the MVP (ADR-027).
