# ADR-036: Serve a US Model for Internal and Public Data on the Demo

## Status

Accepted

## Date

2026-12-03

## Context

ADR-010 puts the demo's models in Canada East, as Standard deployments, and until now UAT has served no model from anywhere else. `model-x`'s OpenAI key is a placeholder there. ADR-020 notes there is no Canadian Claude, so Claude is for non-personal data only. The CMHC build on Fri 18 Dec needs Claude as one of the governed models (AURO-210).

## Decision

The demo may serve one model hosted outside Canada, through its provider's own API, pinned to one fixed version. Today it's Claude Sonnet 5.5, `claude-sonnet-5-5`, as Northwind's Model C (`model-c`). DAE, which holds the same fictional data, may serve it too.

- It's approved for `internal` and `public` data only. A call labelled `pii` is moved to Model Y in Canada East by the existing `pii-to-approved-model` rule.
- Its key is a Coolify secret variable, on `auro-uat` and on `auro-dae`, as ADR-010 holds the demo's secrets. Each has a copy in Vaultwarden. It never goes in the repo, a ticket or a log.
- The gateway sends the pinned version, so a provider update can't change the model under its name. A new version moves the gateway config, the seed and the approved list together.

This amends ADR-010 for the demo and DAE only. Client production keeps ADR-010's Canada East deployments, and ADR-020's Key Vault for providers without Entra auth.

## Rationale

A client that already uses Claude expects to see it governed. The `pii` route keeps personal information on a Canadian model whenever the caller says what a call holds, the same guarantee Model X has had since AURO-18. Writing the exception down, with its limits, is better than a demo that quietly differs from ADR-010.

## Consequences

- The route depends on the caller's label, its `x-auro-data-classes` header, and Auro doesn't read the prompt. An unlabelled prompt that holds personal information would reach the provider in the US, so the demo and DAE send Model C only Northwind's fictional data.
- The provider sees the prompts it's sent, in the US.
- Each key is a secret to rotate.
- DAE has held a real Anthropic key since AURO-8. Model C gets its rows there only when DAE's database is rebuilt, which needs the tech lead's go-ahead. Until then, a call to `model-c` on DAE gets 403 `unknown_resource`. From then on, its calls reach the provider with Northwind's fictional data only.
- The pinned version retires on the provider's schedule, as Claude Sonnet 4.5 did on 30 Nov 2026. Model C's calls then fail until the gateway config, the seed and the approved list move to a new version together.
- The provider refuses some Chat Completions fields that clients send, such as a non-default `temperature` or a forced `tool_choice`, and the caller gets its 400 (AURO-210's live check).
