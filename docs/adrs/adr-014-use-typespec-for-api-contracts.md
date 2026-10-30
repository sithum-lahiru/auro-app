# ADR-014: Use TypeSpec for API Contracts

## Status

Accepted

## Date

2026-10-30

## Decision

TypeSpec is the source for the Auro API and shared schemas from the start. It emits OpenAPI and JSON Schema, and both are committed.

- **In scope:** the Auro API used by the console, CLI and Python services, plus the decision record and policy YAML shapes.
- **Out of scope:** contracts we don't own, such as `ext_authz`, the OpenAI-compatible surface and MCP. Our `.proto` is separate (ADR-004).

| Consumer | Generator |
|---|---|
| Go | `oapi-codegen` |
| Console | Orval: model, client and MSW mocks |
| Python | `datamodel-code-generator` |

CI regenerates everything and fails on any difference, so reviewers can read plain YAML and consumers never need the TypeSpec toolchain.

## Rationale

The console and API are built by different people at the same time. A shared contract with generated mocks lets the console proceed before the API is ready. One definition of the decision record keeps Go, Python and TypeScript from drifting apart. Type B OS already uses TypeSpec, so the team has a working example.

## Consequences

- Types are shared across three languages.
- Setup takes one or two days, with the first contract kept small.
- Generated files can conflict in cherry-picks, so they're regenerated and never merged by hand.
- Developers learn one more language, though it reads like TypeScript.

## Alternatives Considered

- Hand-written OpenAPI: rejected, because a second source of truth would drift and we would migrate later anyway.
