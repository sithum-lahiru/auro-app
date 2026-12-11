## MODIFIED Requirements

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

- **GIVEN** the seed, with `pii-to-approved-model` taken out of `northwind-access` and held instead by a new policy `northwind-routes` scoped to `resource: model:model-x`, and `approved-models` scoped to `resource: model:model-x`
- **WHEN** `agent:intake-agent` invokes `model:model-x` with `pii`
- **THEN** the result is `RESULT_ALLOW`, `routed`, to `model:model-y`, winning `pii-to-approved-model` in `northwind-routes`: the route is in scope on the requested model, and `model-approval` is not in scope on `model-y`

#### Scenario: the demo decides as before

- **GIVEN** the seed, whose starter is scoped to `agent` and `vendor_agent`
- **WHEN** `authorizer -cases demo/northwind/cases.yaml` runs
- **THEN** every case passes, unchanged

#### Scenario: cached sets answer as a fresh build (unit test)

- **GIVEN** a snapshot that has evaluated requests in each scope combination
- **WHEN** each request is evaluated again, and against a newly built snapshot
- **THEN** every decision is equal


## ADDED Requirements

### Requirement: A client's route decides in the client's policy

A route written in a client's repo SHALL decide as the client's policy, and the reason SHALL name that rule and that policy. A client that applies Auro's defaults and writes no route SHALL have a request carrying a data class its model isn't approved for denied by `model-approval`, with that rule's reason.

#### Scenario: personal information routes to an approved Canadian model

- **GIVEN** the seed
- **WHEN** `agent:intake-agent` invokes `model:model-x` with `pii`
- **THEN** the result is `RESULT_ALLOW`, `routed`, to `model:model-y`, winning `pii-to-approved-model` in `northwind-access`, and the reason is `Routed by pii-to-approved-model in northwind-access: Personal information goes to a model approved for it.`

#### Scenario: a client with no route (unit test)

- **GIVEN** the seeded registry, with a snapshot built from `packs/` alone, which applies every default, plus a permit for `agent:intake-agent` to invoke any model, and a model `model-k` registered with residency `CA` and approved for `internal` and `public` only
- **WHEN** `agent:intake-agent` invokes `model:model-k` with `pii`
- **THEN** the result is `RESULT_DENY`, `forbidden`, winning `model-approval` in `approved-models`, the only rule that matches, and the reason starts `Blocked by model-approval in approved-models: `

### Requirement: Auro's defaults keep personal information in Canada

`pii-stays-in-canada` SHALL be held by `approved-models`, so every client that applies that default has personal information to a model hosted outside Canada denied, whether or not it writes a route.

#### Scenario: personal information to a model hosted elsewhere

- **GIVEN** the seed, plus a model `model-u` registered with residency `US` and approved for `internal`, `public` and `pii`
- **WHEN** `agent:intake-agent` invokes `model:model-u` with `pii`
- **THEN** the result is `RESULT_DENY`, `forbidden`, winning `pii-stays-in-canada` in `approved-models`, and the reason starts `Blocked by pii-stays-in-canada in approved-models: `

#### Scenario: a client with no route sends personal information abroad (unit test)

- **GIVEN** the seeded registry, with a snapshot built from `packs/` alone, which applies every default, plus a permit for `agent:intake-agent` to invoke any model, and a model `model-u` registered with residency `US` and approved for `internal`, `public` and `pii`
- **WHEN** `agent:intake-agent` invokes `model:model-u` with `pii`
- **THEN** the result is `RESULT_DENY`, `forbidden`, winning `pii-stays-in-canada` in `approved-models`

### Requirement: A grant on a system's tools names them

A grant to call a client's tools SHALL name each tool it allows, so a tool registered in the same system later is `no_permit` until a grant names it. Northwind's three case-tool grants SHALL name `case-system.search-cases` and `case-system.update-case`.

#### Scenario: a new tool in the case system

- **GIVEN** the seed, plus a tool `case-system.close-case` registered in `system:case-system`
- **WHEN** `agent:intake-agent` calls `tool:case-system.close-case`, and `vendor_agent:applicant-helper`, acting for `person:maya.chen`, calls it
- **THEN** each is `RESULT_DENY`, `no_permit`

#### Scenario: the named tools still decide as before

- **GIVEN** the seed
- **WHEN** `authorizer -cases demo/northwind/cases.yaml` runs
- **THEN** every case passes, unchanged, including `search-cases` allowed by `intake-agent-uses-case-tools`, `update-case` pending under `case-updates-need-approval`, and `send-case-file` forbidden by `case-files-stay-in-the-agency`
