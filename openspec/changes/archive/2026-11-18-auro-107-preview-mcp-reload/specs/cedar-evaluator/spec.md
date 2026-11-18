# cedar-evaluator

## ADDED Requirements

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

## MODIFIED Requirements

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
