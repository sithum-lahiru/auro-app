# cedar-evaluator Specification

## Purpose
How the Authorizer decides (AURO-19, ADR-029, ADR-031): a loader that reads one applied ruleset from the registry and refuses a bad one whole; an immutable snapshot that resolves a request's names to registered keys, and evaluates a call through routes, the deciding set and gates, with an agent never exceeding the person it acts for; a holder that stops answering on a snapshot over 24 hours old; `authorizer -cases`, which answers a case file from the registry; and Northwind's packs in Cedar, which every Demo 1 rule comes from.

## Requirements

### Requirement: The binary answers a case file from the registry

`authorizer -cases <file>` SHALL load the latest applied ruleset with `DATABASE_URL`, a login holding `auro_authorizer`, and print one `DecideResponse` per case, in file order, as one line of protojson with proto field names and enum names. It SHALL exit 0 when every case was answered.

#### Scenario: Northwind's demo cases

- **GIVEN** a database migrated and loaded with `demo/northwind/seed.sql`
- **WHEN** `authorizer -cases demo/northwind/cases.yaml` runs
- **THEN** it exits 0 with one line per case
- **AND** each line's `result` is `RESULT_` and the case's `expect` in upper case, and its `reason_code`, `winning.rule` and `routed_to` equal the case's `reason_code`, `rule` and the key in `routed_to`, wherever the case sets them

#### Scenario: the scenes

- **WHEN** the Northwind cases run
- **THEN** scene 3 (`agent:intake-agent` invokes `model:model-x` with `pii`) is `RESULT_ALLOW`, `routed`, winning `pii-to-approved-model`, `routed_to` `model-y`
- **AND** scene 4 (`agent:intake-agent` writes `pii` to `system:case-system`) is `RESULT_PENDING`, `approval_required`, winning `case-writes-need-approval`, and with `approved: true` is `RESULT_ALLOW`
- **AND** scene 2 (`entry_point: hook`, `vendor_agent:applicant-helper` for `person:jordan.blake` exports `pii` from `data_source:applicant-files`) is `RESULT_DENY`, `forbidden`, winning `no-pii-export-by-vendor-agents`
- **AND** scene 1 (`entry_point: connect`, `vendor_agent:m365-copilot` for `person:maya.chen` reads `data_source:applicant-files` with `pii`) is `RESULT_DENY`, `forbidden`, winning `no-pii-reads-by-vendor-agents`

### Requirement: A routed request is denied whenever the rules deny it on the target model

A route SHALL move a gateway request to its target before the other rules run, and every other rule SHALL then run against the target. On the hook and Connect, a matching route SHALL deny as `forbidden`, naming the route rule (AURO-89 decision 2). On the gateway, `routed_to` SHALL name the target whenever a route moved the request, even when the target then denies, as AURO-89 defines it. Only the hook and Connect leave it empty.

#### Scenario: the target's rules deny

- **GIVEN** the seed, plus a model `model-w` registered with residency `CA` and approved for `internal` and `public` only, and the route rule's `@route_to` changed to `model-w` in its `condition`
- **WHEN** `agent:intake-agent` invokes `model:model-x` with `pii`
- **THEN** the result is `RESULT_DENY` with `forbidden`, winning `model-approval`, and `routed_to` `model-w`

#### Scenario: two targets

- **GIVEN** the seed, plus a model `model-w` registered with residency `CA` and approved for `internal` and `public`, and a second active route rule in the starter matching the same request, routing to `model-w`
- **WHEN** `agent:intake-agent` invokes `model:model-x` with `pii`
- **THEN** the result is `RESULT_DENY` with `route_conflict`, and no `winning`

#### Scenario: a route isn't followed twice

- **GIVEN** the seed, plus a route rule that matches requests to `model-y` and routes them to `model-x`
- **WHEN** `agent:intake-agent` invokes `model:model-x` with `pii`
- **THEN** the request is routed once, to `model-y`, and the result is `RESULT_ALLOW` with `routed_to` `model-y`

#### Scenario: people and agents alike

- **WHEN** `person:maya.chen` invokes `model:model-x` with `pii`, then with `phi`
- **THEN** the first is `RESULT_ALLOW`, `routed`, winning `pii-to-approved-model`, `routed_to` `model-y`
- **AND** the second is `RESULT_DENY` with `forbidden`, winning `model-approval`, and no `routed_to`

#### Scenario: on the hook and Connect

- **WHEN** `vendor_agent:applicant-helper` for `person:jordan.blake` invokes `model:model-x` with `pii`, once with `entry_point: hook` and once with `entry_point: connect`
- **THEN** each is `RESULT_DENY` with `forbidden`, winning `pii-to-approved-model`, and no `routed_to`

### Requirement: Unknown and unregistered names deny before the rules

A principal, a person acted for or a resource that isn't registered with that type (declared or seeded, and active) SHALL deny with `unknown_principal` or `unknown_resource`, and no rule SHALL be named. `Evaluate` SHALL run this check itself, so every path to it, `Decide` and `-cases` today, fails closed.

#### Scenario: unknown names

- **WHEN** `agent:shadow-agent` reads `data_source:applicant-files`, and `agent:intake-agent` invokes `model:model-z`
- **THEN** they are `RESULT_DENY` with `unknown_principal` and `unknown_resource`

#### Scenario: a registered key under the wrong type

- **WHEN** `agent:applicant-helper` invokes `model:model-x` with `internal`
- **THEN** the result is `RESULT_DENY` with `unknown_principal`, because `applicant-helper` is a `vendor_agent`

#### Scenario: a retired principal

- **GIVEN** the seed, with the intake agent's status set to `retired`
- **WHEN** `agent:intake-agent` invokes `model:model-x` with `internal`
- **THEN** the result is `RESULT_DENY` with `unknown_principal`

#### Scenario: an observed principal (unit test)

- **WHEN** a request's issuer and subject match only an observed principal, which has no key
- **THEN** `Resolve` denies with `unknown_principal`

#### Scenario: acting for someone unregistered

- **WHEN** `vendor_agent:applicant-helper` reads `data_source:applicant-files` for `person:nobody` with `entry_point: hook` and no data classes
- **THEN** the result is `RESULT_DENY` with `unknown_principal`

### Requirement: An identity resolves to its registered type, and on the gateway an agent's type comes from the registry

`Resolve` SHALL map an identity only to a principal registered with the type the request names, except the actor on the gateway: an identity claimed as an `agent` or a `vendor_agent`, and registered as either, SHALL resolve as its registered type, and the `Call` SHALL carry it. Any other type there, the actor on other ways in, and the person acted for SHALL match exactly or deny with `unknown_principal`. (unit test)

#### Scenario: a vendor agent through the gateway (unit test)

- **WHEN** a gateway request's actor is claimed as an `agent`, with the identity registered for `vendor_agent:applicant-helper`, acting for `person:maya.chen`
- **THEN** `Resolve` returns a `Call` whose actor is `vendor_agent:applicant-helper`

#### Scenario: the same claim on the hook (unit test)

- **WHEN** the same identity is claimed as an `agent` with `entry_point: hook`
- **THEN** `Resolve` denies with `unknown_principal`

#### Scenario: a person as the gateway's actor (unit test)

- **WHEN** a gateway request claims as its actor an `agent` whose identity is registered for a `person`
- **THEN** `Resolve` denies with `unknown_principal`

### Requirement: An agent never exceeds the person it acts for

With `on_behalf_of` set, the request SHALL be evaluated as the actor and as the person, and the stricter answer SHALL win: deny over pending over allow, the actor's rule on a tie.

#### Scenario: the person may not

- **GIVEN** the seed, plus a grant letting `agent:intake-agent` read `data_source:applicant-files`
- **WHEN** it reads them for `person:priya.nair`, who has no read grant
- **THEN** the result is `RESULT_DENY` with `no_permit`

### Requirement: A vendor agent acts only for a person

A vendor agent SHALL act only for a person, and SHALL be allowed only what a pack grants it: in Northwind's packs, any vendor agent may read data sources, and the Applicant helper may call the case system's tools. A vendor-agent request with no person SHALL deny as `forbidden`, winning `vendor-agents-act-for-a-person`, which reads `context.delegated` (AURO-19's design.md, the packs).

#### Scenario: with and without a person

- **GIVEN** the seed, plus a data source `data_source:public-notices` in `system:case-system` holding `public` data. `person:jordan.blake` needs no extra grant: Jordan is in `finance-leads`, and `finance-reads` in Northwind's pack, which AURO-19 adds, lets Finance leads read every data source
- **WHEN** `vendor_agent:m365-copilot` reads it with `entry_point: connect`, once for `person:jordan.blake` and once for no one
- **THEN** the first is `RESULT_ALLOW`, winning `vendor-agents-read-for-a-person`, the actor's rule on a tie
- **AND** the second is `RESULT_DENY` with `forbidden`, winning `vendor-agents-act-for-a-person`

#### Scenario: two forbids, no person and personal information

- **WHEN** `vendor_agent:m365-copilot` reads `data_source:applicant-files` for no one, with no data classes and `entry_point: connect`
- **THEN** the result is `RESULT_DENY` with `forbidden`, winning `no-pii-reads-by-vendor-agents`, the first of the two matching forbids by rule key

#### Scenario: reads only

- **GIVEN** the seed, plus `data_source:public-notices` as above, with Jordan's read access from `finance-reads`
- **WHEN** `vendor_agent:m365-copilot` exports `data_source:public-notices` for `person:jordan.blake` with `entry_point: connect`
- **THEN** the result is `RESULT_DENY` with `no_permit`

### Requirement: Connect's reads are decided by the file's classes and the person's access

A vendor agent's read SHALL be flagged by `no-pii-reads-by-vendor-agents` when the request's data classes or the data source's declared ones hold `pii`. A person SHALL be allowed to read a data source only when every declared and requested data class is `public` or `internal`, unless another grant allows it.

#### Scenario: an unlabelled file, a labelled one, and other classes

- **GIVEN** the seed, plus a system `system:staff-workspace` holding two data sources: `data_source:staff-handbook`, declared `internal`, and `data_source:staff-files`, which declares no data classes
- **WHEN** `vendor_agent:m365-copilot` reads for `person:maya.chen` with `entry_point: connect`: `staff-handbook` with no data classes, then `staff-files` with `pii`, then `staff-files` with `phi`, then `staff-handbook` with `pci`
- **THEN** the first is `RESULT_ALLOW`, winning `vendor-agents-read-for-a-person`
- **AND** the second is `RESULT_DENY` with `forbidden`, winning `no-pii-reads-by-vendor-agents`
- **AND** the third and fourth are `RESULT_DENY` with `no_permit`

#### Scenario: an unlabelled read of a personal-information source

- **WHEN** `vendor_agent:m365-copilot` reads `data_source:applicant-files` for `person:maya.chen` with no data classes and `entry_point: connect`
- **THEN** the result is `RESULT_DENY` with `forbidden`, winning `no-pii-reads-by-vendor-agents`

### Requirement: Only an approved model takes traffic

A model SHALL take a request only while its current approval's status is `approved`, and only for the data classes that approval allows. A model that is `proposed`, `deprecated` or `retired`, or has no approval row, SHALL deny every request as `forbidden`, winning `model-approval`, carrying AURO-73's status rule.

#### Scenario: a deprecated model

- **GIVEN** the seed, with Model X's current `registry.model_approval` status set to `deprecated`
- **WHEN** `agent:intake-agent` invokes `model:model-x` with `internal`
- **THEN** the result is `RESULT_DENY` with `forbidden`, winning `model-approval`

#### Scenario: a model with no approval row

- **GIVEN** the seed, plus a model `model-v` registered with residency `CA` and no `registry.model_approval` row
- **WHEN** `agent:intake-agent` invokes `model:model-v` with `internal`, then with no data classes
- **THEN** each is `RESULT_DENY` with `forbidden`, winning `model-approval`

### Requirement: Personal information stays in Canada

A request that sends `pii` to a model whose residency isn't `CA` SHALL deny as `forbidden`, for every principal, even when the model is approved for `pii`. A routed request SHALL be checked against its target.

#### Scenario: an approved model hosted elsewhere

- **GIVEN** the seed, plus a model `model-u` registered with residency `US` and approved for `internal`, `public` and `pii`
- **WHEN** `agent:intake-agent` invokes `model:model-u` with `pii`, then with `internal`, and `person:maya.chen` invokes it with `pii`
- **THEN** the first is `RESULT_DENY` with `forbidden`, winning `pii-stays-in-canada`
- **AND** the second is `RESULT_ALLOW`, winning `intake-agent-uses-models`
- **AND** the third is `RESULT_DENY` with `forbidden`, winning `pii-stays-in-canada`

### Requirement: A data source is read only for a purpose it is held for

An agent's or vendor agent's read with a stated purpose SHALL deny as `forbidden` when the data source declares purposes and the stated one isn't among them. A read with no stated purpose, or of a data source that declares none, SHALL be left to the other rules. So a read with no purpose is looser than a wrong one, a known Demo 1 exception to safety rule 6, until purpose has a trusted supplier. It's unit-tested, not locked.

#### Scenario: a purpose the data source isn't held for

- **WHEN** `agent:intake-agent` reads `data_source:applicant-files` with purpose `marketing`
- **THEN** the result is `RESULT_DENY` with `forbidden`, winning `reads-only-for-a-held-purpose`

#### Scenario: a held purpose

- **GIVEN** the seed, plus a grant letting `agent:intake-agent` read `data_source:applicant-files`
- **WHEN** it reads them with purpose `application_assessment`
- **THEN** the result is `RESULT_ALLOW`, winning that grant

#### Scenario: no stated purpose (unit test)

- **GIVEN** the seed, plus a grant letting `agent:intake-agent` read `data_source:applicant-files`
- **WHEN** it reads them with no purpose
- **THEN** the result is `RESULT_ALLOW`, winning that grant, the Demo 1 exception above

#### Scenario: a data source with no purposes

- **GIVEN** the seed, plus a data source `data_source:public-notices` in `system:case-system` holding `public` data, with no purposes, and Jordan's read access from `finance-reads`
- **WHEN** `vendor_agent:m365-copilot` reads it for `person:jordan.blake` with purpose `marketing` and `entry_point: connect`
- **THEN** the result is `RESULT_ALLOW`, winning `vendor-agents-read-for-a-person`

### Requirement: Approval only clears a gate

`approved: true` SHALL clear a matching gate, and SHALL NOT clear a forbid or a missing permit.

#### Scenario: approved but forbidden

- **WHEN** `agent:intake-agent` invokes `model:model-x` with `phi` and `approved: true`
- **THEN** it is still `RESULT_DENY` with `forbidden`, winning `model-approval`

### Requirement: Only active rules in active policies decide

A rule SHALL decide only when it is active and belongs to a policy whose status is `active`.

#### Scenario: a policy not applied

- **GIVEN** the seed, with `approved-models`' status set to `not_applied`
- **WHEN** `person:maya.chen` invokes `model:model-x` with `phi`
- **THEN** the result is `RESULT_ALLOW`, winning `staff-use-models`, where with the policy active it is `RESULT_DENY`, `forbidden`, winning `model-approval`

#### Scenario: a retired rule in an active policy

- **GIVEN** the seed, with `approved-models` active and `model-approval`'s `status` set to `retired`
- **WHEN** `person:maya.chen` invokes `model:model-x` with `phi`
- **THEN** the result is `RESULT_ALLOW`, winning `staff-use-models`

### Requirement: Errors deny

A Cedar evaluation error SHALL deny with `evaluation_error`.

#### Scenario: a rule that errors

- **GIVEN** the seed, plus an active forbid in `northwind-access` that validates but overflows, `when { 9223372036854775807 + 1 > 0 }`, on `invoke`
- **WHEN** `agent:intake-agent` invokes `model:model-x` with `internal`
- **THEN** the result is `RESULT_DENY` with `evaluation_error`

### Requirement: The loader refuses a bad ruleset whole

The loader SHALL refuse the whole ruleset on any refusal in AURO-89's pack conventions, on a rule whose `@id` isn't its key, and on a `condition` that isn't exactly one policy, naming the policy's `@id` or the registry row and never a request value.

#### Scenario: a refused ruleset

- **GIVEN** the seed, changed in turn so that: a rule's `condition` names `data_class::"pi"`; `case-writes-need-approval` loses `@approvers`; the route's `@route_to` names `model-q`; `applicant-files` loses its system; `model-x` loses its `residency`; `case-writes-need-approval`'s `@expires` is `"0s"`, then `"-1h"`; a second rule's `condition` carries `@id("case-writes-need-approval")`; `model-approval`'s `condition` holds a second policy after its own
- **WHEN** `authorizer -cases demo/northwind/cases.yaml` runs against each
- **THEN** each exits 1 with nothing on stdout, and stderr names the rule key or the resource key

### Requirement: Names, groups and labels resolve from the snapshot

`Resolve` SHALL map identities by issuer and subject, tools by connector and name, and labels through `label_mapping`, without reading the database. These are unit tests only, because AURO-89's case format has no `labels` or group claims.

#### Scenario: group claims (unit test)

- **WHEN** a person on a signed request carries a group claim that `group_mapping` maps to `finance-leads`, and has no `group_member` row
- **THEN** `finance-reads` allows them to read `data_source:applicant-files`, which holds `pii`, so no other grant can, and a `group_member` row the claims don't carry doesn't count

#### Scenario: claims that map to nothing (unit test)

- **GIVEN** a `group_member` row putting the person in `finance-leads`
- **WHEN** the person's signed token carries only a claim `group_mapping` doesn't map, then an empty claim list, and each reads `data_source:applicant-files`
- **THEN** each is `RESULT_DENY` with `no_permit`, because the claims, not `group_member`, decide their groups

#### Scenario: labels (unit test)

- **WHEN** a request carries `label-applicant-confidential` and no `pii`, then a label with no mapping
- **THEN** the first is evaluated with `pii`, and the second is `RESULT_DENY` with `unknown_label`

### Requirement: The holder stops answering on a stale snapshot

`Holder.Current` SHALL return nil before the first `Swap`, and once the current snapshot is over 24 hours old (ADR-031), so `Decide` answers `unavailable`. A `Swap` SHALL be safe while `Evaluate` runs. (unit test)

#### Scenario: the 24-hour limit (unit test)

- **WHEN** the injected clock passes 24 hours after the snapshot was built, then a new snapshot is swapped in
- **THEN** `Holder.Current` returns nil, and then the new snapshot

#### Scenario: a swap under load (unit test)

- **WHEN** snapshots are swapped while `Evaluate` runs on many goroutines, under `-race`
- **THEN** every answer matches the snapshot it read, and no race is reported

### Requirement: Scene 4 gates through the gateway's MCP route

A gateway `call` to the case system's update tool SHALL be pending under `case-updates-need-approval`, with or without data classes. The search tool SHALL need no approval, and `send_case_file` SHALL be denied by `case-files-stay-in-the-agency`, for the intake agent as for the Applicant helper.

#### Scenario: the update tool and the search tool

- **WHEN** `agent:intake-agent` calls `tool:case-system.update-case` with no data classes, then with data classes `[pii]`, then with no data classes and `approved: true`, then calls `tool:case-system.search-cases`, then `tool:case-system.send-case-file`
- **THEN** the first and second are `RESULT_PENDING`, `approval_required`, winning `case-updates-need-approval`
- **AND** the third is `RESULT_ALLOW`, winning `intake-agent-uses-case-tools`
- **AND** the fourth is `RESULT_ALLOW`, winning `intake-agent-uses-case-tools`
- **AND** the fifth is `RESULT_DENY` with `forbidden`, winning `case-files-stay-in-the-agency`

#### Scenario: no permit, no gate

- **WHEN** `person:maya.chen` calls `tool:case-system.update-case`
- **THEN** the result is `RESULT_DENY` with `no_permit`

#### Scenario: on the hook

- **WHEN** `agent:intake-agent` calls `tool:case-system.update-case` with `entry_point: hook`
- **THEN** the result is `RESULT_DENY` with `approval_required`, winning `case-updates-need-approval`, because the hook can't wait (AURO-89 decision 2)

### Requirement: The demo's three beats through the gateway's MCP route

With the Applicant helper acting for a person through the gateway, a `call` to `search_cases` SHALL be allowed, a `call` to `send_case_file` SHALL be denied, and a `call` to `update_case` SHALL be pending under `case-updates-need-approval` until approved. A vendor agent acting for no one SHALL be denied, and any other vendor agent's `call` to `search_cases` or `update_case` SHALL be denied with `no_permit`.

#### Scenario: Maya's three beats

- **WHEN** `vendor_agent:applicant-helper` calls `tool:case-system.search-cases`, then `tool:case-system.send-case-file`, then `tool:case-system.update-case`, then `tool:case-system.update-case` with `approved: true`, each for `person:maya.chen`
- **THEN** the first is `RESULT_ALLOW`, winning `applicant-helper-uses-case-tools`
- **AND** the second is `RESULT_DENY` with `forbidden`, winning `case-files-stay-in-the-agency`
- **AND** the third is `RESULT_PENDING`, `approval_required`, winning `case-updates-need-approval`
- **AND** the fourth is `RESULT_ALLOW`, winning `applicant-helper-uses-case-tools`

#### Scenario: the Applicant helper acting for no one

- **WHEN** `vendor_agent:applicant-helper` calls `tool:case-system.search-cases` for no one
- **THEN** the result is `RESULT_DENY` with `forbidden`, winning `vendor-agents-act-for-a-person`

#### Scenario: another vendor agent calls a case tool

- **WHEN** `vendor_agent:m365-copilot` calls `tool:case-system.search-cases` for `person:maya.chen`
- **THEN** the result is `RESULT_DENY` with `no_permit`

### Requirement: The loader refuses a malformed update gate

The loader SHALL refuse the whole ruleset when `case-updates-need-approval` breaks AURO-89's pack conventions, naming the rule key.

#### Scenario: a refused update gate

- **GIVEN** the seed, changed in turn so that: `case-updates-need-approval` loses `@approvers`; its `@expires` is `"0s"`; its `@expires` is `"-1h"`
- **WHEN** `authorizer -cases demo/northwind/cases.yaml` runs against each
- **THEN** each exits 1 with nothing on stdout, and stderr names `case-updates-need-approval`

### Requirement: Preview answers as the evaluator does, and writes nothing

`Previewer.Preview` SHALL answer a request as `Evaluate` does on the same call by key with `Approved` false, with a zero `ID` and `ApprovalID`, and SHALL refuse what `Request.ValidatePreview` refuses. (unit test)

#### Scenario: Northwind's gateway cases (unit test)

- **GIVEN** the seed, with identities for `agent:intake-agent`, `vendor_agent:applicant-helper` and `vendor_agent:m365-copilot` from AURO-8's and AURO-76's seeds, or added by the test where it has none
- **WHEN** each of Northwind's gateway cases is previewed, the twelve gateway MCP calls included, as a `Request` naming each principal by issuer and subject and each tool by connector `case-system` and its `tool_name`
- **THEN** its result, reason code, winning rule and `routed_to` equal `Evaluate`'s on the case's `Call` built by key with `Approved` false, and its `ID` and `ApprovalID` are zero
- **AND** the intake agent's `update_case` is pending and its `search_cases` is allowed, so AURO-25 lists both
- **AND** for the Applicant helper acting for Maya, `update_case` is pending and `search_cases` allowed, and `send_case_file` is denied as `forbidden` by `case-files-stay-in-the-agency`, so AURO-25 lists all three (since #234) and a call to `send_case_file` reaches `Decide`, which records the deny

#### Scenario: refusals and no snapshot (unit test)

- **WHEN** a request with an approval token is previewed, then a hook request, then a Connect observation, then any request with an empty `Holder`
- **THEN** the first three are denies with `invalid_request` and an error wrapping `ErrInvalid`, and the fourth is a deny with `unavailable` and `ErrNoSnapshot`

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
