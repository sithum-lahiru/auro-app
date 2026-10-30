# ADR-024: Use Retry with an Approval Token

## Status

Accepted

## Date

2026-10-30

## Decision

When a rule requires approval, the Authorizer returns `pending` with an approval ID. A person approves or denies. The agent then retries with a single-use, expiring approval token. This answers pack ADR 04.

- Approvals run inside the registry binary.
- The approvals service doesn't know about channels. It hands requests to notifiers, and the Teams bot is the first (ADR-025).
- The console inbox can also approve, and it's the fallback if Teams fails.
- This applies to traffic through our gateway. Copilot Studio's hook has one second and can only allow or block, so it can't wait for an approval.

## Rationale

A retry works with any agent framework and holds no connection open while a person decides.

## Consequences

- Agents have to handle `pending` and retry.
- Approval tokens are security-sensitive, so this code is T2 and pairs with the tech lead.
- Holding the connection open with MCP elicitation can come later.
