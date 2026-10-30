# ADR-022: Store Metadata, Not Content, in the Decision Log

## Status

Accepted

## Date

2026-10-30

## Decision

The decision log stores metadata by default: who, what, rule, policy, model, outcome and hashes. Prompt text is stored only where a policy says so, redacted and encrypted. This extends pack ADR 10.

**Hook entries** have an explicit rule. They keep findings, field names, the recipient domain and hashes, never raw text. They also keep Microsoft's join keys: `x-ms-correlation-id`, `conversationId`, `planId`, `planStepId` and `toolDefinition.id`.

**Traces** follow the same rule. Langfuse must not become a store of prompt content.

**Exception:** the Sprint 0 hook test logs raw payloads, on the demo tenant only, to capture fixtures. That logging doesn't reach the product.

## Rationale

Auro's own log must not become a store of personal information. The hook needs the explicit rule because its payload is full of personal information, and the interaction export excludes Copilot Studio agents. That makes the hook log the agent's only record, so it's tempting to keep everything.

## Consequences

- A leak of the log exposes far less.
- Investigators get findings and hashes, then use the join keys to reach Microsoft's transcripts.
- Trace capture needs configuring, and it has to be checked when B-004 lands.
- Some questions can't be answered from Auro's log alone.
