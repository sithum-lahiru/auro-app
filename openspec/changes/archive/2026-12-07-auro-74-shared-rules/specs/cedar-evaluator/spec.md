## ADDED Requirements

### Requirement: A rule may be held by several policies

The loader SHALL accept a rule held by two or more active policies as one rule, parsed and checked once, and SHALL refuse the ruleset when two rows with the same key carry different text, naming the rule. A decision that a shared rule wins SHALL list one match per in-scope policy holding it, custom policies before Auro defaults, then by policy key, and its reason SHALL name the first.

#### Scenario: a shared forbid decides once and names both policies

- **GIVEN** the seed, plus a custom policy `northwind-vendor-agents` with no scope that also holds `case-files-stay-in-the-agency`
- **WHEN** `vendor_agent:applicant-helper`, acting for `person:maya.chen`, calls `tool:case-system.send-case-file`
- **THEN** the result is `RESULT_DENY`, `forbidden`, winning `case-files-stay-in-the-agency` in `northwind-access`, `matched` holds that rule once for `northwind-access` and once for `northwind-vendor-agents`, and the reason reads "Blocked by case-files-stay-in-the-agency in northwind-access: A case file is never sent outside the agency."

#### Scenario: a custom policy is named before an Auro default

- **GIVEN** the seed, plus a custom policy `northwind-models` with no scope that holds Auro's `model-approval`
- **WHEN** `person:maya.chen` invokes `model:model-x` with data class `phi`
- **THEN** the result is `RESULT_DENY`, winning `model-approval` in `northwind-models`, and `matched` lists it for `northwind-models`, then `approved-models`

#### Scenario: a shared rule with two texts is refused

- **GIVEN** a ruleset whose two rows for `case-files-stay-in-the-agency` carry different `@rule` sentences
- **WHEN** the ruleset is built
- **THEN** it is refused with an error wrapping `ErrRefused` that names `case-files-stay-in-the-agency`

### Requirement: A policy decides only within its scope

A rule SHALL take part in a side's evaluation only when an active policy holding it is in scope for that side: every kind in its scope has a matching value, or it has no scope. `principal_type`, `principal` and `group` SHALL match the side's principal, its groups as resolved for the call; `resource` the request's resource or its system (a route sees the requested model, every other rule the routed one); `data_class` a class the call carries. The stricter side SHALL still win.

#### Scenario: an out-of-scope forbid doesn't decide

- **GIVEN** the seed, plus `northwind-vendor-agents` scoped to `principal_type: vendor_agent`, holding a new forbid `no-model-x` on `invoke` of `model:model-x`, in no other policy
- **WHEN** `agent:intake-agent` invokes `model:model-x` with `internal`
- **THEN** the result is `RESULT_ALLOW`, winning `intake-agent-uses-models`

#### Scenario: an in-scope forbid decides

- **GIVEN** the same ruleset
- **WHEN** `vendor_agent:m365-copilot`, acting for `person:maya.chen`, invokes `model:model-x` with `internal`
- **THEN** the result is `RESULT_DENY`, `forbidden`, winning `no-model-x` in `northwind-vendor-agents`

#### Scenario: a group scope follows the token's claims (unit test)

- **GIVEN** the seed, plus a policy scoped to `group: finance-leads`, the seed's registered group, holding a forbid `finance-leads-no-model-x` on `invoke` of `model:model-x`
- **WHEN** `Evaluate` decides `person:maya.chen` invoking `model:model-x` with `internal` from the gateway, with `HasActorGroups` set, once with a token whose group claims map to no registered group and once with claims that map to `finance-leads`
- **THEN** the first is `RESULT_ALLOW`, `allowed`, winning `staff-use-models`, and the second is `RESULT_DENY`, `forbidden`, winning `finance-leads-no-model-x`

#### Scenario: a resource scope covers its system's tools

- **GIVEN** the seed, plus a policy scoped to `resource: system:case-system` holding a forbid `no-case-tools` on `call`
- **WHEN** `agent:intake-agent` calls `tool:case-system.update-case`, and `agent:intake-agent` invokes `model:model-x` with `internal`
- **THEN** the first is `RESULT_DENY`, `forbidden`, winning `no-case-tools`, and the second is `RESULT_ALLOW`, winning `intake-agent-uses-models`

#### Scenario: a resource scope follows a route

- **GIVEN** the seed, plus a policy scoped to `resource: model:model-y` holding a forbid on `invoke`
- **WHEN** `agent:intake-agent` invokes `model:model-x` with `pii`
- **THEN** the request routes to `model-y` and the result is `RESULT_DENY`, `forbidden`, winning that forbid

#### Scenario: a route sees the requested model

- **GIVEN** the seed, with `approved-models` scoped to `resource: model:model-x`
- **WHEN** `agent:intake-agent` invokes `model:model-x` with `pii`
- **THEN** the result is `RESULT_ALLOW`, `routed`, to `model:model-y`, winning `pii-to-approved-model`: the route is in scope on the requested model, and `model-approval` is not in scope on `model-y`

#### Scenario: the demo decides as before

- **GIVEN** the seed, whose starter is scoped to `agent` and `vendor_agent`
- **WHEN** `authorizer -cases demo/northwind/cases.yaml` runs
- **THEN** every case passes, unchanged

#### Scenario: cached sets answer as a fresh build (unit test)

- **GIVEN** a snapshot that has evaluated requests in each scope combination
- **WHEN** each request is evaluated again, and against a newly built snapshot
- **THEN** every decision is equal

### Requirement: The ruleset build refuses an unknown scope

Building the snapshot SHALL refuse the whole ruleset when a policy's scope row has an unknown kind, a `target_value` that isn't a principal type or data class, or a `target_id` that resolves to no principal, group or resource the snapshot holds, such as a retired one, naming the policy.

#### Scenario: an unknown scope value is refused

- **GIVEN** the seed, with a `privacy-act-starter` scope row added in turn: `principal_type` `robot`; `data_class` `pi`; and a `group`, a `principal` and a `resource` whose `target_id` resolves to no registered row
- **WHEN** `authorizer -cases demo/northwind/cases.yaml` runs against each
- **THEN** each exits 1 with nothing on stdout, and stderr names `privacy-act-starter`

#### Scenario: an unknown scope kind is refused (unit test)

- **GIVEN** a hand-built `Source` whose scope row has kind `team`, which `registry.policy_scope`'s CHECK keeps out of the registry
- **WHEN** it is built
- **THEN** it is refused with an error wrapping `ErrRefused` that names the policy
