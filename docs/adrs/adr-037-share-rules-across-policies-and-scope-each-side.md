# ADR-037: Share Rules Across Policies, and Scope Each Side

## Status

Accepted

## Date

2026-12-07

## Context

ADR-029 compiled each pack on its own, one file per pack, and ADR-031 made the pack a rule was loaded from its policy, so a rule belonged to exactly one policy. A client then can't reuse one of Auro's rules in a policy of its own without copying the rule under a new key, and the copy drifts. `registry.policy_scope` already held each policy's scope, but nothing on the request path read it. AURO-74's plan, `auro-74-shared-rules`, has the detail.

## Decision

- **A rule is a file, and a policy is a list of rules.** A policy repo holds `rules/<key>.cedar`, exactly one Cedar policy whose `@id` is the file name, and `policies/<key>.yaml`, which names its rules in order with a version and an optional scope. Auro's defaults are one repo at `packs/`. A client's repo pins the defaults it applies in `defaults.yaml`, and a client policy can name an Auro rule by key.
- **A rule two policies hold is parsed once and decides once.** It's one row in `registry.rule` and one Cedar policy in the snapshot, whatever number of policies hold it.
- **A policy runs only for the requests in its scope.** A scope lists keys by kind: `principal_type`, `principal`, `group`, `resource` and `data_class`. Values within a kind are OR'd, and kinds are AND'd. A policy with no scope is always in scope. A rule takes part when at least one policy that holds it is in scope. `data_class` matches a class the call carries, not the classes a resource is declared to hold, so a rule that must catch both says so in its own condition.
- **Scope is worked out for each side.** The actor and the person it acts for are each checked against their own principal and groups. A route rule sees the requested model, and every other rule sees the model after the route. So a policy scoped to the `finance-leads` group doesn't apply to an agent acting for a finance lead. It applies to the finance lead's own side, and the stricter side wins (ADR-031).
- **A match names each in-scope policy that holds the rule.** A client's own policy comes first, then Auro's defaults, each in key order. The reason names the first: "Blocked by case-files-stay-in-the-agency in northwind-access". The proto's `Match {rule, policy}` already carries this, so the decision log's `matched` holds one entry per rule and policy, and a count of rules counts distinct keys.
- **A scope that names nothing refuses the ruleset.** An unknown kind, or a key the snapshot doesn't hold, refuses the ruleset: apply builds first and fails, and a replica that meets one keeps its last good rules (ADR-031). It is never dropped, because a policy that loses a scope row runs for everyone.
- **The snapshot caches the Cedar sets for each combination of in-scope policies.** There are three, for routes, the deciding rules and gates. It builds them on the first request that needs it, and a rebuild discards the cache. The snapshot log lists each policy, with its version, rule count and scope (any person masked as `principal=person`), the number of shared rules, and how many combinations the snapshot it replaces had cached.

This amends ADR-029's "one file per pack" and ADR-031's "the pack a policy was loaded from is its policy" and "a rule belongs to exactly one pack". Stricter wins, pending and routing don't change.

## Overrides

Pack ADR 15, in part. Auro's defaults are never auto-upgraded, and a client's copy of one still records its `base_version`. But a rule a client policy names by key is not a copy: it follows Auro's text, so a change to that rule reaches the client's policy on upgrade. That was accepted for the MVP in plan review on 2 Dec, with Auro's rule changes in the release notes. The ADR on how defaults ship should settle whether a referenced rule gets a pin.

## Rationale

- **Rules by key.** A shared rule is one text, one hash and one reviewer's reading. A copy under a new key is two rules that drift.
- **Scope per side.** If an agent were scoped by the person it acts for, a policy written for people would run against the agent, and one written for agents could miss it. Checking each side on its own principal keeps ADR-031's rule: an agent acting for a person never gets more than either would alone.
- **Refuse, don't drop.** A narrower scope only removes rules, so a scope row that vanishes widens the policy, and one that names nothing silently removes its forbids. Both have to be loud.
- **Lazy sets.** The number of combinations depends on the registry's scopes, not on traffic. The seed has three policies and so at most eight combinations. A cold first request pays about 20 µs on a laptop, well inside ADR-029's 50 ms.

## Consequences

- A client policy that names an Auro rule takes any change to its text. Auro's rule changes go in the release notes, and a `packs/**` change can't list a client's policies.
- A policy scoped too narrowly drops a forbid without any error. The case table (ADR-026) is the guard.
- The cache has no cap. Many `principal`-scoped policies could reach hundreds of sets. The snapshot log reports its size, and a cap is a later ticket.
- Anything that reads `matched` must count distinct rules.
- The decision log doesn't yet record a policy's version (AURO-224).

## Alternatives Considered

- One file per pack, as today: rejected, because a client can only reuse a rule by copying it.
- Scoping a delegated request by the person alone: rejected, for the reason above.
- Building every combination's set when the snapshot is built: rejected for now. The number is exponential in the number of policies, and most combinations are never met.
