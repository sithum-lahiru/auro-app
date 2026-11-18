# decision-contract Specification

## Purpose
What every caller of the Authorizer can rely on (AURO-89, ADR-009, ADR-029, ADR-031): one wire contract, `auro.authorizer.v1`, whose vocabulary matches the `vocab` enums, the JSON Schemas and the Cedar schema; a Go mirror in `internal/policy`, whose `Validate` refuses any request the contract doesn't allow without repeating a value, and whose `ValidatePreview` adds the rules for a preview that records nothing; an approval token that never prints; a fake that answers as the contract does, for callers' tests; the Cedar schema every pack is checked against; and one published shape for policy case files, with Northwind's demo cases keyed to the seed.

## Requirements

### Requirement: The Authorizer's wire contract is auro.authorizer.v1

`proto/` SHALL hold one Auro-owned file, `auro/authorizer/v1/authorizer.proto`, exactly as design.md's `.proto`, and `make generate` SHALL emit its messages and gRPC service into `internal/generated/authorizerpb/`.

Scenarios marked "(unit test)" in this spec are the implementer's, because what they call doesn't exist when the locked tests are vetted (design.md, "Test strategy"). Every other scenario is locked, by the means design.md's test strategy lists.

#### Scenario: the descriptor

- **WHEN** the file descriptor set from `buf build proto --as-file-descriptor-set` is read
- **THEN** it holds `auro/authorizer/v1/authorizer.proto` with package `auro.authorizer.v1`, and one service `AuthorizerService` with one unary method `Decide` from `DecideRequest` to `DecideResponse`
- **AND** `DecideRequest`, `Principal`, `GroupClaims`, `Resource`, `Tool`, `Label`, `DecideResponse` and `Match` have exactly design.md's fields, with the same names, numbers, types, labels and message types, and `Resource`'s `key` and `tool` share the oneof `ref`
- **AND** `DecideRequest.approval_token` has the field option `debug_redact` set to true, and no other field has it
- **AND** the nine enums have exactly design.md's values and numbers

#### Scenario: the old package is gone

- **WHEN** the checkout is listed
- **THEN** `proto/auro/hook/` and `internal/generated/hookpb/` don't exist, and `internal/generated/authorizerpb/` holds `authorizer.pb.go` and `authorizer_grpc.pb.go`

#### Scenario: lint passes

- **WHEN** `buf lint proto` runs
- **THEN** it exits 0

### Requirement: The vocabulary is the same everywhere

Each `vocab.*` enum SHALL hold the same values in `api/typespec/vocab.tsp` and its generated JSON Schema, the `.proto`, the Go constants and, where Cedar has the concept, `packs/auro.cedarschema`. `vocab.tsp` already matches the Postgres migration value for value (AURO-85).

#### Scenario: the proto enums

- **WHEN** each of `EntryPoint`, `Identification`, `PrincipalType`, `ResourceType`, `Action`, `DataClass`, `Result` and `Effect` is read from the descriptor, without its `_UNSPECIFIED` value, with its prefix stripped and in lower case
- **THEN** its values equal the `enum` array of `api/jsonschema/EntryPoint.json`, `Identification.json`, `PrincipalType.json`, `ResourceType.json`, `Action.json`, `DataClass.json`, `Result.json` and `Effect.json` respectively

#### Scenario: the Cedar schema's types and actions

- **WHEN** `packs/auro.cedarschema` is read as text, taking the name after each `entity`, the quoted members of `entity data_class enum [...]`, and each name between `action` and `appliesTo`
- **THEN** the entity types are exactly `group` and `data_class` plus the `enum` values of `api/jsonschema/PrincipalType.json` and `ResourceType.json`, `data_class`'s members are exactly the `enum` values of `api/jsonschema/DataClass.json`, and the actions are exactly the `enum` values of `api/jsonschema/Action.json`

#### Scenario: the Go constants (unit test)

- **WHEN** each Go constant set in `internal/policy` is compared with the matching `authorizerpb` enum map
- **THEN** they hold the same values

### Requirement: A request the contract refuses never reaches the rules

`policy.Request.Validate` SHALL accept exactly the three combinations of entry point, kind and identification in design.md, and SHALL apply every limit in its table. Every error SHALL wrap `policy.ErrInvalid`, and SHALL NOT contain any value from the request.

#### Scenario: a gateway request (unit test)

- **GIVEN** the gateway request, which later scenarios change one field at a time: entry point `gateway`, kind `decision`, identification `signed`, actor of type `agent` with issuer `http://127.0.0.1:8081/realms/auro` and subject `b0000000-0000-4000-8000-000000000004`, action `invoke`, resource of type `model` with key `model-x`, and data classes `[pii]`
- **WHEN** the gateway request is validated
- **THEN** `Validate` returns nil

#### Scenario: a hook request (unit test)

- **WHEN** a request with entry point `hook`, kind `decision`, identification `asserted`, an actor of type `vendor_agent` with issuer `urn:northwind:agents` and subject `applicant-helper`, on behalf of a `person` with issuer `urn:northwind:people` and subject `c0000000-0000-4000-8000-000000000002`, action `export`, resource `data_source` key `applicant-files`, data classes `[pii]`, refs `{correlation_id: correlation-0001, conversation_id: conversation-0001}` and findings `{recipient_domains: [example.com]}` is validated
- **THEN** `Validate` returns nil

#### Scenario: an observation that names nothing known (unit test)

- **WHEN** a request with entry point `connect`, kind `observation`, identification `observed`, an actor of type `vendor_agent` with issuer `urn:northwind:agents` and subject `m365-copilot`, action `read`, no resource and an interaction id is validated
- **THEN** `Validate` returns nil

#### Scenario: a combination no way in has (unit test)

- **WHEN** the gateway request is validated with identification `asserted`, then with kind `observation`, then with entry point `hook` and nothing else changed
- **THEN** each returns an error wrapping `ErrInvalid`

#### Scenario: an actor without a subject (unit test)

- **WHEN** the gateway request is validated with an empty actor subject
- **THEN** `Validate` returns an error wrapping `ErrInvalid`

#### Scenario: acting for someone who isn't a person (unit test)

- **WHEN** the gateway request is validated with an `on_behalf_of` of type `agent`, then with an actor of type `person` and an `on_behalf_of` of type `person`
- **THEN** each returns an error wrapping `ErrInvalid`

#### Scenario: group claims (unit test)

- **WHEN** the gateway request is validated with an actor of type `person` carrying group claims `[approver]`
- **THEN** `Validate` returns nil
- **WHEN** the gateway request, whose actor is an `agent`, is validated with group claims `[approver]`, and the hook request with group claims on its actor
- **THEN** each returns an error wrapping `ErrInvalid`

#### Scenario: a decision without a resource (unit test)

- **WHEN** the gateway request is validated with no resource
- **THEN** `Validate` returns an error wrapping `ErrInvalid`

#### Scenario: a resource named two ways, or a tool that isn't a tool (unit test)

- **WHEN** the gateway request is validated with both key `model-x` and tool `{mail, send}`, then with type `model` and only tool `{mail, send}`
- **THEN** each returns an error wrapping `ErrInvalid`

#### Scenario: a bad data class (unit test)

- **WHEN** the gateway request is validated with data classes `[secret]`, then with `[pii, pii]`
- **THEN** each returns an error wrapping `ErrInvalid`

#### Scenario: an approval token outside the gateway (unit test)

- **WHEN** the hook request is validated with approval token `tok-0001`
- **THEN** `Validate` returns an error wrapping `ErrInvalid`

#### Scenario: limits on refs, findings and purpose (unit test)

- **WHEN** the gateway request is validated with 17 refs, then with a ref key `Correlation-Id`, then with findings over 4 KiB as JSON, then with purpose `Tenancy Management`
- **THEN** each returns an error wrapping `ErrInvalid`

#### Scenario: observation ids on a decision (unit test)

- **WHEN** the gateway request is validated with an interaction id
- **THEN** `Validate` returns an error wrapping `ErrInvalid`

#### Scenario: an error never echoes a value (unit test)

- **WHEN** the gateway request is validated with purpose `Tenancy Management`, and the hook request with approval token `tok-0001`
- **THEN** neither error's text contains `Tenancy Management` or `tok-0001`

### Requirement: A preview is a gateway request without a token

`policy.Request.ValidatePreview` SHALL refuse what `Validate` refuses, a request that carries an approval token, and any entry point but `gateway`. Every error SHALL wrap `policy.ErrInvalid`, and SHALL NOT contain any value from the request.

#### Scenario: a gateway request (unit test)

- **WHEN** the gateway request is validated for a preview
- **THEN** `ValidatePreview` returns nil

#### Scenario: an approval token (unit test)

- **WHEN** the gateway request is validated for a preview with approval token `tok-0001`
- **THEN** the error wraps `ErrInvalid`, and its text doesn't contain `tok-0001`

#### Scenario: another way in (unit test)

- **WHEN** the hook request, then the observation that names nothing known, is validated for a preview
- **THEN** each error wraps `ErrInvalid`

#### Scenario: what Validate refuses (unit test)

- **WHEN** the gateway request with no resource is validated for a preview
- **THEN** the error wraps `ErrInvalid`

### Requirement: An approval token never prints

`policy.Token` SHALL show as `[redacted]` in every format Go code commonly writes a value in.

#### Scenario: formatting a request (unit test)

- **WHEN** a gateway request with approval token `tok-0001` is written with `%v`, `%+v` and `%#v`, logged with `slog.Any` through a JSON handler, and passed to `json.Marshal`
- **THEN** no output contains `tok-0001`, and each contains `[redacted]`

### Requirement: The fake answers as the contract does

`policytest.Fake` SHALL refuse what `Validate` refuses in `Decide`, and what `ValidatePreview` refuses in `Preview`, and SHALL never allow unless its `Answer` says so. A preview SHALL carry no id, and SHALL be recorded only in `Previews()`. When `Fail` returns an error, the fake SHALL return it with a deny it builds itself, and record nothing.

#### Scenario: an invalid request (unit test)

- **WHEN** a `Fake` with no `Answer` gets the gateway request with no resource
- **THEN** the error wraps `ErrInvalid`, the decision's result is `deny` with reason code `invalid_request` and a zero id, and `Requests()` is empty

#### Scenario: no answer (unit test)

- **WHEN** a `Fake` with no `Answer` gets the gateway request
- **THEN** the error is nil, the result is `deny` with reason code `no_permit` and a non-zero id, and `Requests()` returns that request

#### Scenario: an answer (unit test)

- **WHEN** a `Fake` whose `Answer` returns result `allow` with reason code `allowed` gets the gateway request
- **THEN** the error is nil, and the decision is `allow` with `allowed` and a non-zero id

#### Scenario: a preview (unit test)

- **WHEN** a `Fake` whose `Answer` returns result `pending` with reason code `approval_required`, an id and an approval id, previews the gateway request
- **THEN** the error is nil, the decision is `pending` with `approval_required` and a zero id and approval id, `Previews()` returns that request, and `Requests()` is empty

#### Scenario: a preview the contract refuses (unit test)

- **WHEN** a `Fake` previews the gateway request with approval token `tok-0001`, then the hook request
- **THEN** each error wraps `ErrInvalid`, each decision is `deny` with `invalid_request`, and `Previews()` is empty

#### Scenario: a failure (unit test)

- **WHEN** a `Fake` whose `Answer` allows everything, and whose `Fail` returns an error for the tool `update_case` and nil for any other, previews a gateway call on connector `case-system`'s `update_case`, then on its `search_cases`, then decides a call on `update_case`
- **THEN** the first preview and the decision return that error with a `deny` and `unavailable`, the second preview allows, `Previews()` holds only the `search_cases` request, and `Requests()` is empty

### Requirement: The contract's constants are fixed

`internal/policy` SHALL export the reason codes and the apply channel with design.md's values.

#### Scenario: the values (unit test)

- **WHEN** the constants are read
- **THEN** `ApplyChannel` is `auro_apply`, and the thirteen reason code constants, `ReasonAllowed` to `ReasonUnavailable`, are in order `allowed`, `routed`, `forbidden`, `no_permit`, `approval_required`, `approval_invalid`, `unknown_principal`, `unknown_resource`, `unknown_label`, `route_conflict`, `evaluation_error`, `invalid_request` and `unavailable`

### Requirement: The Cedar schema guards every pack

`packs.Schema` SHALL be AURO-89's design.md schema, with AURO-106's `delegated` in `request_context`, and SHALL parse and resolve with cedar-go v1.9.0's `x/exp/schema`. The rules below are examples that exercise it, not Northwind's packs, which are D-002's.

#### Scenario: it loads (unit test)

- **WHEN** `packs.Schema` is parsed and resolved
- **THEN** there is no error

#### Scenario: the demo's rules validate (unit test)

- **WHEN** each of these policies is validated against the resolved schema:
  - `@id("case-writes-need-approval") @rule("Writes to the case system need a Finance lead's approval.") @outcome("pending") @approvers("finance-leads") @expires("1d") forbid (principal, action == Action::"write", resource == system::"case-system") unless { context.approved };`
  - `@id("pii-to-approved-model") @rule("Personal information goes to a model approved for it.") @outcome("route") @route_to("model-y") forbid (principal, action == Action::"invoke", resource is model) when { context.data_classes.contains(data_class::"pii") && !resource.allowed_data_classes.contains(data_class::"pii") };`
  - `@id("no-pii-export-by-vendor-agents") @rule("A vendor agent may not send personal information outside the agency.") forbid (principal is vendor_agent, action == Action::"export", resource is data_source) when { context.data_classes.contains(data_class::"pii") };`
  - `@id("finance-reads") @rule("Finance leads may read data sources.") permit (principal in group::"finance-leads", action == Action::"read", resource is data_source);`
  - `@id("agents-need-owners") @rule("Every agent has an accountable owner.") forbid (principal is agent, action, resource) unless { principal has owner };`
  - `@id("vendor-agents-act-for-a-person") @rule("A vendor agent acts only for a person.") forbid (principal is vendor_agent, action, resource) unless { context.delegated };`
- **THEN** each validates

#### Scenario: a rule the schema refuses (unit test)

- **WHEN** `@id("x") permit (principal, action == Action::"invoke", resource is data_source);` is validated, then `@id("y") forbid (principal, action, resource is model) when { resource.hosted_in == "CA" };`, then `@id("z") forbid (principal, action == Action::"export", resource is data_source) when { context.data_classes.contains("pii") };`, which uses a string where a `data_class` belongs
- **THEN** each fails validation

#### Scenario: entities with and without their facts (unit test)

- **WHEN** entities for `model::"model-x"` (data classes empty, residency `US`, coverage empty, approval `approved`, allowed data classes `[internal, public]`) and `data_source::"applicant-files"` in `system::"case-system"` (data classes `[pii]`, residency `CA`, coverage empty, purposes empty) are validated, with each data class a `data_class` entity
- **THEN** they validate
- **WHEN** the same `data_source` entity is validated without `data_classes`, then with `data_classes` as a set holding the string `"pii"`
- **THEN** each fails validation

#### Scenario: cedar-go doesn't check enum members (unit test)

- **WHEN** `@id("t") forbid (principal is vendor_agent, action == Action::"export", resource is data_source) when { context.data_classes.contains(data_class::"pi") };` is validated
- **THEN** it validates, which is why the loader checks members itself

#### Scenario: a request's context (unit test)

- **WHEN** a request from `agent::"intake-agent"` to `Action::"invoke"` on `model::"model-x"` is validated with identification `signed`, an empty purpose, `approved` false, `delegated` false and data classes `[data_class::"pii"]`, then with data classes as a set holding the string `"pii"`, then with no `delegated`
- **THEN** the first validates, and the second and third fail

### Requirement: The case file has one published shape

`api/typespec/policy-cases.tsp` SHALL define `PolicyCaseFile` and `PolicyCase` as in design.md, in the `@jsonSchema` namespace `AuroFiles`, and `make generate` SHALL emit `api/jsonschema/PolicyCaseFile.json` and `PolicyCase.json`, and leave them out of `api/openapi/openapi.yaml`.

#### Scenario: the schemas

- **WHEN** `api/jsonschema/PolicyCaseFile.json` and `PolicyCase.json` are read
- **THEN** `PolicyCaseFile` requires exactly `schema_version` and `cases`, its `schema_version` is `const` 1, and it has `unevaluatedProperties: {"not": {}}`
- **AND** `PolicyCase`'s properties are exactly `name`, `entry_point`, `principal`, `on_behalf_of`, `action`, `resource`, `purpose`, `data_classes`, `approved`, `expect`, `rule`, `reason_code`, `routed_to`, `tags` and `known_failure`, it requires exactly `name`, `principal`, `action`, `resource` and `expect`, and it has `unevaluatedProperties: {"not": {}}`

#### Scenario: they stay out of the API

- **WHEN** `api/openapi/openapi.yaml` is read
- **THEN** it doesn't name `PolicyCaseFile` or `PolicyCase`

### Requirement: Northwind's demo cases match the demo registry

`demo/northwind/cases.yaml` SHALL be a valid case file that covers every demo scene's way in, using only keys the seed declares. Its scenarios are unit tests, not locked tests, so AURO-89's locked copy of "every name is the seed's", whose list of the seed's keys has no tools, is out of date.

#### Scenario: the file decodes

- **WHEN** `demo/northwind/cases.yaml` is decoded with unknown fields refused
- **THEN** `schema_version` is 1, there are at least 8 cases, names are unique, and every `entry_point`, `action`, data class and `expect` is a value of its `vocab.*` enum

#### Scenario: every name is the seed's

- **WHEN** every `principal`, `on_behalf_of`, `resource` and `routed_to` value is compared with the keys of the principals and resources the seed registers, declared or seeded and active, read from a seeded database, which include `tool:case-system.update-case`, `tool:case-system.search-cases` and `tool:case-system.send-case-file`
- **THEN** each is one of them, except in cases whose `reason_code` is `unknown_principal` or `unknown_resource`

#### Scenario: every scene is covered

- **WHEN** the cases are read
- **THEN** there is at least one gateway `allow` with `routed_to: model:model-y`, one gateway `pending`, one `hook` `deny`, one `connect` `deny`, one `deny` with `reason_code: unknown_principal`, and one with `reason_code: unknown_resource`
