# ADR-025: Build a Custom Teams Bot for Approvals

## Status

Accepted

## Date

2026-10-30

## Decision

Approvals reach people through a custom Teams bot using Adaptive Card 1.5 `Action.Execute`. It's a thin Python service on `microsoft-teams-apps` (ADR-005), registered as a single-tenant Azure Bot on the free tier.

- The bot checks each invoke's issuer, audience, signing keys and `serviceUrl`.
- Each approval is bound to its intended approver, because cards can be forwarded.
- It records the approver's identity, the card data, a server timestamp and a hash of the claims.

## Overrides

- Ticket T-005: Teams only for now, built in Python, not Go.

## Rationale

Teams connector webhooks were retired in May 2026, and the Graph Approvals API is beta and delegated-only. A custom bot is the only option where Auro both sends the request and receives the decision with a signed approver identity.

## Consequences

- Scene 4 depends on an admin upload that takes hours to appear, so it goes in at least a day before rehearsal.
- There's no Emulator or Dev Tunnels support for single-tenant bots, so testing happens in Teams against the demo tenant.
- The messaging endpoint needs a public address, on DAE and then on UAT.
- Other channels, such as Slack, would each be another notifier.

## Alternatives Considered

- Power Automate: not chosen, because it gives us less control over the approver's identity.
- A Go bot: rejected (ADR-005).
