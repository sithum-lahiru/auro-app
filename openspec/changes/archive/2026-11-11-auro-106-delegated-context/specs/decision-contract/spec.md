# decision-contract

## MODIFIED Requirements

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
