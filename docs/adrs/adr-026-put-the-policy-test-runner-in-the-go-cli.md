# ADR-026: Put the Policy Test Runner in the Go CLI

## Status

Accepted

## Date

2026-10-30

## Decision

`auro test-policy` is a Go command in the `auro` CLI, sharing its evaluator with the Authorizer. It runs the allow/deny cases in a policy repository, and CI uses it to fail on a broken rule.

It lands with L-001 in Sprint 2. Until then, the policy model's own tests cover the demo rules.

## Overrides

- Ticket D-005: no Python runner, and the ticket moves to Sprint 2 alongside L-001.

## Rationale

A test runner should evaluate rules with the same code that enforces them, or a test can pass while production denies. D-005 and L-001 overlapped, and Architecture section 13 already puts this command in the Go CLI.

## Consequences

- There is one evaluator to maintain.
- The demo has no policy CI gate.
- Policy repositories depend on the `auro` CLI in their CI.
