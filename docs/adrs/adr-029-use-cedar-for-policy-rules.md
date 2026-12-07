# ADR-029: Use Cedar for Policy Rules

## Status

Accepted

## Date

2026-11-04

## Context

The Authorizer evaluates every pack rule on the request path. When packs disagree, the stricter rule must win, and the Authorizer has 50 ms at p95 for the decision and redaction together. Spike AURO-72 (A-007) modelled the Privacy Act starter, the Approved models baseline, a residency rule and an agent ownership rule in Cedar and in OpenFGA with CEL conditions, then ran both against the same 38 cases. The [spike and its findings](https://github.com/Type-B-Digital/auro/tree/AURO-72/sabesan/Policy-Engine-Spike/spikes/policy-engine) are on their own branch, and they never merge.

## Decision

The Authorizer evaluates policy rules with Cedar, using cedar-go in process. This answers pack ADRs 01 and 09.

- **One rule is one policy.** Each pack rule compiles to a Cedar policy with an `@id`, and each pack compiles on its own.
- **Restrictions are forbids.** In Cedar, any matching forbid beats every permit, so stricter-wins needs no code of ours.
- **Pending is a marked forbid.** A forbid annotated `@outcome("pending")` asks for approval (ADR-024). The Authorizer evaluates these forbids after the rest, and only for requests the rest allow.
- **Unknown names deny first.** A call naming a principal, a person acted for or a resource that isn't registered is denied before Cedar is asked, with a reason such as "unknown data_source: shadow-db". "Any person" in a rule means any registered person.
- **Errors deny.** Cedar skips a policy whose condition errors, so the Authorizer reads Cedar's diagnostics and denies on any error.
- **Delegation is the Authorizer's job.** An agent acting for a person is evaluated as the agent and as the person, and the stricter decision wins. Rules never handle it.
- **The schema guards the rules.** Policies and entities are validated against a Cedar schema at load and in CI. A rule that matches no `auro test-policy` case also fails CI.
- **Decisions name their rule.** The IDs of the deciding policies go in the decision record's rule field (ADR-022).

Relationships, such as group membership and an agent's owner, are Cedar entities too, so Auro has no separate relationship store (ADR-004).

## Rationale

| | Cedar | OpenFGA with CEL |
|---|---|---|
| Stricter-wins | Built in | No deny: rules become chained `but not` exclusions, plus a naming convention for pending |
| A fact left out | The schema rejects a resource with no classification, and a rule covers its whole type | A rule applies only to objects that carry its rule tuples. A missing tuple is valid, and it fails open. The ownership rule needed a switch tuple on every object, and each owner recorded twice, because OpenFGA can't ask whether an agent has any owner |
| Rule in the decision log | Cedar names the deciding policy | Check returns only true or false |
| p95, one decision | 14 µs | 2.1 ms embedded, 7.3 ms over HTTP backed by Postgres |
| Modules pulled in | 3 | 63 when embedded |
| A compliance officer's review | One file per pack, one statement per rule | A model shared by every pack, conditions and rule tuples |

Both engines gave the same answer in all 38 cases. 37 are right. Both allow personal information sent to a model for marketing, which no rule covers yet (see Consequences). Deleting a rule or misclassifying a resource let requests through in both, so review and the case table remain the guard against those slips.

## Consequences

- Schema parsing and validation come from cedar-go's `x/exp` packages, which have no semver promise. We pin cedar-go and test each upgrade.
- Cedar's symbolic analysis exists only in Rust. CI catches conflicts with schema validation, the case table and rule coverage, not proofs.
- Every replica holds the entities in memory. Their size and reload time at client scale are untested (ADR-027).
- Pending and delegation are our conventions, so they need their own tests.
- Cedar's load errors can be vague, for example naming no attribute, so `auro test-policy` should report them clearly.
- The YAML policy ADR compiles rules to Cedar.
- Still open: what a model call's purpose is checked against, since models have no purpose list. The options are the calling agent's registered purposes, purposes carried from the source data, or one list of purposes allowed with models. It's a product rule, not an engine question.
- In the spike, residency sits in the Approved models baseline and ownership in its own pack. Ownership probably belongs in a base pack every client gets, and residency may later cover tools and storage too.
- ADR-037 amends "one file per pack": a rule is its own file, a policy lists rules by key, and a rule can sit in several policies. Stricter wins doesn't change.

## Alternatives Considered

- OpenFGA with CEL conditions: rejected. It is fast enough, but it has no deny. A rule left out of the tuples fails open without warning. Packs edit the same relation chains, so they can't compile separately, and a check can't say which rule decided.
