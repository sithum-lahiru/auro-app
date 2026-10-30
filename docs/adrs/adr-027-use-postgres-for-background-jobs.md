# ADR-027: Use Postgres for Background Jobs

## Status

Accepted

## Date

2026-10-30

## Decision

Background work runs on a Postgres jobs table, behind one Go package, `internal/jobs`. There is no separate message broker for the demo or the MVP.

| Work | How it runs |
|---|---|
| Approval notifications and expiry | Jobs, saved in the same transaction as the approval |
| Connect sync, with retries and the audit re-check | Jobs, started through the Auro API |
| Evidence pack generation | A job |
| New policy reaching every Authorizer | Replicas check the policy version, or use `LISTEN/NOTIFY` |
| SIEM export | Each consumer reads the decision log and keeps its place |

Decisions stay synchronous. A queue never sits between a request and its answer.

The demo needs none of this yet: it uses the hook's bounded queue, direct calls to the Teams bot with retries, and a simple Connect loop.

We reconsider a broker if sustained volume outgrows Postgres, or if consumers need replay that a saved position can't provide.

## Rationale

Clients run Auro themselves, so a broker would be one more stateful service to secure, back up, patch and explain, against an install target of under a day. An approval and its notification can save in one transaction, where a broker would need an outbox table for the same guarantee. A broker also doesn't help when Postgres is down, because Auro can't record decisions anyway.

## Consequences

- Clients have one less component to run.
- Putting all job code in one package keeps a later move to a broker contained.
- Postgres carries both data and queue load, which we haven't load-tested.
- Python workers depend on the Auro API.

## Alternatives Considered

- NATS JetStream: the first option if we ever need a broker, not yet evaluated.
- Azure Service Bus: rejected, because it ties us to Azure.
- Redis with BullMQ, as in OS: rejected, because Auro's workers are Go and Python.
