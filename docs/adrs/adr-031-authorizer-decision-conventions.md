# ADR-031: Authorizer Decision Conventions

## Status

Accepted

## Date

2026-11-05

## Context

ADR-029 chose Cedar and fixed pending as a marked forbid. It left open how a route is written, how a decision names its rule, how replicas pick up a new apply, where a vendor's label becomes a data class, who decides a pending rule, where the person an agent acts for comes from, and whether any check may go unrecorded. Every caller of the Authorizer and every pack needs those answers. The detail is in AURO-89's plan, the decision contract.

## Decision

- **A route is a forbid marked `@outcome("route")`, with `@route_to("<model key>")`.** It's scoped to `invoke` on a `model`. The Authorizer applies route rules first: one target moves the request to that model, and two different targets deny. Then every other rule, and the pending forbids after them, run against the model the request now names. On the hook and Connect, which can't send a call elsewhere, a matching route denies as `forbidden`, naming the route rule.
- **A policy's `@id` is its rule's key.** It equals `registry.rule.key` character for character, and `@rule` holds the plain-language line. The pack a policy was loaded from is its policy. Apply stores each policy's whole Cedar source in `registry.rule.condition`, so a replica rebuilds every pack from `registry` alone.
- **Each entry in a decision's `matched` names the rule and says, in `on_behalf_of`, whether it matched the person the actor acts for.** When an agent acts for a person, both are checked, and `matched` holds the deciding rules from both.
- **Replicas reload a whole snapshot per apply.** Apply runs `pg_notify('auro_apply', '<apply id>')` in its transaction. Each replica listens, and also polls the latest applied row every 30 seconds, rebuilding when it changes. The same poll rebuilds at least every 5 minutes, so membership learned at sign-in reaches hook and Connect decisions, which carry no token. A replica builds a new snapshot of rules and entities and swaps it in at once. Every decision records the apply it used. A rebuild that fails keeps the last good snapshot and logs `policy.reload_failed`. Past 15 minutes without a good rebuild, the replica logs `policy.snapshot_stale` for an alert. Past 24 hours it stops serving, and every `Decide` returns `unavailable`.
- **The Authorizer maps labels to data classes.** A way in passes the labels it saw, by vendor key, account and id. The Authorizer maps them through `registry.label_mapping`, and a label with no mapping denies.
- **A pending rule names its approvers and expiry.** A forbid marked `@outcome("pending")` carries `@approvers("<group key>")` and `@expires("<duration>")`. The approval's pool is that group's members when it opens, and it waits that long.
- **The person acted for comes only from authentication.** Each way in sets it from what it authenticated: the vendor's authenticated request on the hook, the vendor's compliance API on Connect, and the token's delegation claim on the gateway. Never from a header, a body or anything the agent writes.
- **One check records nothing: `Preview`.** It answers as `Decide` would, delegation included, but writes no decision row, opens no approval, uses no token and inserts no observed principal. It refuses a request that carries an approval token, and any way in but the gateway. A preview never lets anything happen: a caller acts only on `Decide`'s answer, so every act has a record. It's Go only, not in `auro.authorizer.v1`, so only code inside the Authorizer process can call it, as AURO-25 does to filter a `tools/list`.
- **A rule names a data class as `data_class::"pii"`.** The schema makes data classes an enum, and the loader refuses a member the enum doesn't hold, which cedar-go doesn't yet check.

This amends ADR-009, which said adapters map a vendor field such as a label ID onto data classes. Adapters now pass the label, and the Authorizer maps it. It also amends `docs/data-model.md`: `registry.rule.condition` holds each policy's Cedar source, `matched` entries carry `on_behalf_of`, and an approval's pool and expiry come from the rule's annotations.

## Rationale

- **Route first.** The seed's scene 3 records personal information meant for Model X as allowed and routed to Model Y, with only the route rule matched. That's only true if the route runs before the rule that denies Model X. Every rule still runs against the target, so a routed request is denied whenever the rules deny it on the target model.
- **No route where it can't happen.** The hook and Connect can't send a call to another model. On the hook an allow would let the call reach the original model, and on either the record would show a route that never happened.
- **`@id` as the key.** Cedar names the deciding policies by id. A map from key to row fills the decision record, and the registry's unique key already stops two packs claiming one rule.
- **Snapshot and notify.** ADR-023 keeps policy in memory, and ADR-027 names version checks or `LISTEN/NOTIFY`. Postgres sends a notification only when its transaction commits, and the poll covers a dropped connection. A whole snapshot means no decision sees half of two applies.
- **Labels in the Authorizer.** Which label means `pii` is declared policy (`docs/data-model.md`). The hooks binary has no database role and holds no copy of the rules, and the Authorizer already holds the mapping in memory.
- **Snapshot limits.** A healthy replica rebuilds every 5 minutes, so 15 minutes means repeated failures. A day-old ruleset is worse than an outage someone notices.
- **Approvers in the rule.** `registry.rule` has no column for them, and the rule is what a reviewer reads.
- **Delegation from authentication.** The stricter of the agent's and the person's answers wins, so an agent that could name the person could name a more privileged one.
- **The data-class enum.** A misspelled data class in a forbid never matches, which fails open.
- **`Preview` apart from `Decide`.** Every `Decide` is recorded (ADR-021). Filtering a list through `Decide` would write a row per tool and open an approval per pending tool. A separate method, reachable only in process, keeps that promise whole.

## Consequences

- Pack authors need to know a route rule isn't checked against the original model's forbids, only the target's, and that on the hook and Connect it blocks.
- A rule belongs to exactly one pack. ADR-037 amends this: a rule can sit in several policies, and each runs only for the requests in its scope. Stricter wins doesn't change.
- A replica can serve an older ruleset for up to 30 seconds if its notification is lost, and its records say so. One that can't rebuild keeps enforcing its last good rules, so a newly applied rule may not bite there for up to 24 hours, with an alert after 15 minutes. After that it stops serving.
- Every pending rule needs a group of approvers, declared in the same apply or an earlier one.
- A client must map every label its tenant uses, or requests carrying it are denied.
- The snapshot's size and rebuild time at client scale are untested (ADR-029).
- `Preview` and `Decide` must evaluate the same way, or a listed tool is denied on its call. D-002 builds both on one evaluation.

## Alternatives Considered

- A route as a permit with a target, or chosen in Go from the model approvals: rejected, because the rule would no longer say where data goes.
- `@id` as a UUID, or as `<pack>.<rule>`: rejected. A UUID can't be reviewed, and a prefix would rename every seeded rule.
- Polling alone, or `LISTEN` alone: rejected, for slowness and for silent drops.
- Columns on `registry.rule` for approvers and expiry: rejected for now, because they need a migration first.
- Mapping labels in each adapter: rejected, for the reasons above.
- A request field that turns recording off, instead of `Preview`: rejected, because any caller over gRPC could set it.
