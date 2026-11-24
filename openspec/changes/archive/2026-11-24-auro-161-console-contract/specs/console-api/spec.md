## ADDED Requirements

### Requirement: Policies in the contract

The contract SHALL declare `GET /api/v1/policies`, a page of policies filtered by several statuses, and `GET /api/v1/policies/{key}`, one policy with its rules.

Scenarios marked "(unit test)" are the implementer's. The rest are locked, read from the committed contract or sent through `api.NewHandler`. What the operations answer, beyond shape and access, is AURO-162's (design.md, decision 1).

#### Scenario: the list operation

- **WHEN** `paths./api/v1/policies.get` in `api/openapi/openapi.yaml` is read
- **THEN** its `operationId` is `Policies_list`; its parameters are `cursor` and `limit` from `PageParams`, and `status`, in the query, not required, with no `explode: false`, and an array whose items are `#/components/schemas/PolicyStatus`; and its `200` response is `#/components/schemas/PolicySummaryPage`

#### Scenario: the detail operation

- **WHEN** `paths./api/v1/policies/{key}.get` is read
- **THEN** its `operationId` is `Policies_get`; its one parameter is `key`, in the path, a string with `maxLength` 128; and its `200` response is `#/components/schemas/PolicyDetail`

#### Scenario: a policy's fields

- **WHEN** `components.schemas.PolicySummary` is read
- **THEN** its properties are exactly `id`, `key`, `name`, `origin`, `version`, `baseVersion`, `mapsTo`, `status`, `ruleCount` and `lastApply`; it requires exactly `id`, `key`, `origin`, `mapsTo`, `status` and `ruleCount`; `mapsTo` is an array of strings; `ruleCount` is an `int32` integer; `origin` is `PolicyOrigin`; `status` is `PolicyStatus`; and `lastApply` refers to `ApplyRef`, directly or as the only entry of an `allOf`, which is how TypeSpec writes a reference with its own doc comment

#### Scenario: a policy in detail

- **WHEN** `components.schemas.PolicyDetail` is read
- **THEN** its properties are `PolicySummary`'s plus `rules`, it requires `PolicySummary`'s required fields plus `rules`, and `rules` is an array of `#/components/schemas/PolicyRule`

#### Scenario: a rule in a policy

- **WHEN** `components.schemas.PolicyRule` is read
- **THEN** its properties are exactly `id`, `key`, `position`, `description`, `effect`, `action`, `cedar` and `activePolicyCount`; it requires exactly `id`, `key` and `activePolicyCount`; `position` and `activePolicyCount` are `int32` integers; `effect` is `Effect`; and `action` is `Action`

#### Scenario: the apply a policy came from

- **WHEN** `components.schemas.ApplyRef` is read
- **THEN** its properties are exactly `id`, `repo`, `ref`, `commitSha` and `finishedAt`; it requires exactly `id` and `commitSha`; and `finishedAt` is a `date-time` string

#### Scenario: the policy enums

- **WHEN** `components.schemas.PolicyStatus` and `components.schemas.PolicyOrigin` are read
- **THEN** `PolicyStatus`'s values are exactly `active`, `not_applied` and `retired`, and `PolicyOrigin`'s are exactly `auro_default` and `custom`, the values of `registry.policy`'s `status` and `origin` checks

### Requirement: The summary in the contract

The contract SHALL declare `GET /api/v1/summary`, with operation id `getSummary`, which takes an optional `from` and `to` and answers a `Summary`. Every count in it SHALL be a required `int32` integer.

#### Scenario: the summary operation

- **WHEN** `paths./api/v1/summary.get` is read
- **THEN** its `operationId` is `getSummary`; its parameters are exactly `from` and `to`, in the query, not required, each a `date-time` string; and its `200` response is `#/components/schemas/Summary`

#### Scenario: the summary's fields

- **WHEN** `components.schemas.Summary` is read
- **THEN** its properties are exactly `decisions`, `approvalsWaiting`, `aiInUse` and `policies`, all required; `approvalsWaiting` is an `int32` integer; and `decisions`, `aiInUse` and `policies` are `DecisionCounts`, `AiInUse` and `PolicyCounts`

#### Scenario: the counts' fields

- **WHEN** `DecisionCounts`, `AiInUse` and `PolicyCounts` are read
- **THEN** `DecisionCounts` holds exactly `all`, `blocked`, `rerouted`, `flagged` and `pending`; `AiInUse` exactly `apps`, `agents` and `vendorAgents`; `PolicyCounts` exactly `activeAuroDefault`, `activeCustom`, `notApplied`, `rulesInUse` and `rulesShared`; and each property is a required `int32` integer

### Requirement: The approvals list takes several statuses

`GET /api/v1/approvals` SHALL keep `status` as one optional `ApprovalStatus`, with no default in the contract, because `validate` would write it into every request that leaves it out. It SHALL add `statuses`, an optional array of `ApprovalStatus` values sent exploded, which is OpenAPI's default for a query, so the contract writes no `explode` for it. Until AURO-162 serves it, a request that sends `statuses` SHALL answer 503 with a `Problem` of type `unavailable`, never a list that ignores it.

#### Scenario: the parameters

- **WHEN** `paths./api/v1/approvals.get`'s parameters are read
- **THEN** `status` is one `ApprovalStatus`, not required, with no `default` and with `explode: false`; and `statuses` is in the query, not required, with no `explode: false`, and an array whose items are `#/components/schemas/ApprovalStatus`

#### Scenario: statuses before AURO-162 (unit test)

- **WHEN** an approver lists approvals with `statuses=approved&statuses=denied` before AURO-162 merges
- **THEN** the response is 503 with a `Problem` of type `unavailable`, and no items

### Requirement: The deployment in the contract

The contract SHALL declare `GET /api/v1/deployment`, with operation id `getDeployment`, which takes no parameters and answers a `Deployment`. `Deployment`'s only property SHALL be `organisationName`, an optional string.

#### Scenario: the deployment operation

- **WHEN** `paths./api/v1/deployment.get` and `components.schemas.Deployment` are read
- **THEN** the operation's `operationId` is `getDeployment`, it has no parameters, and its `200` response is `#/components/schemas/Deployment`; and `Deployment`'s properties are exactly `organisationName`, a string, with nothing required

### Requirement: The new shapes are JSON Schemas too

`make generate` SHALL emit a JSON Schema for each new model, as it does for every model in `Auro`.

#### Scenario: the JSON Schema files

- **WHEN** `api/jsonschema/` is listed
- **THEN** it holds `PolicySummary.json`, `PolicySummaryPage.json`, `PolicyDetail.json`, `PolicyRule.json`, `ApplyRef.json`, `PolicyStatus.json`, `PolicyOrigin.json`, `Summary.json`, `DecisionCounts.json`, `AiInUse.json`, `PolicyCounts.json` and `Deployment.json`

### Requirement: The new operations need a session and a role

`GET /api/v1/policies`, `GET /api/v1/policies/{key}`, `GET /api/v1/summary` and `GET /api/v1/deployment` SHALL require a console session. The two policy operations and the summary SHALL be refused to a session whose only role is `approver`. Until AURO-162 serves them, each of the four SHALL have a role-table entry that names no role, so every session is refused with 403 `no-role`, and its handler SHALL answer 503 `unavailable`.

#### Scenario: no session

- **WHEN** any of the four operations is called without a session cookie
- **THEN** the response is 401 with a `Problem` of type `no-session`, and no data

#### Scenario: an approver

- **WHEN** a session whose only role is `approver` calls `GET /api/v1/policies`, `GET /api/v1/policies/privacy-act-starter` or `GET /api/v1/summary`
- **THEN** each response is 403 with a `Problem` of type `no-role`

#### Scenario: closed until served (unit test)

- **WHEN** a session with the `admin`, `approver` and `auditor` roles calls any of the four operations before AURO-162 merges
- **THEN** each response is 403 with a `Problem` of type `no-role`

#### Scenario: unbuilt handlers (unit test)

- **WHEN** each of the four handlers is called directly before AURO-162 merges
- **THEN** it answers 503 with a `Problem` of type `unavailable`

## MODIFIED Requirements

### Requirement: Metadata only

No console operation SHALL return the `refs`, `findings`, `usage` or `matched` columns of `decisions.decision`, or the `context` or `note` columns of `approvals.approval`, under any field name (ADR-022).

#### Scenario: the response shape

- **WHEN** the generated OpenAPI document is read
- **THEN** `DecisionSummary`, `DecisionDetail` and `ApprovalSummary` have no property named `refs`, `findings`, `usage`, `matched`, `context` or `note`

#### Scenario: the new shapes

- **WHEN** the generated OpenAPI document is read
- **THEN** `PolicySummary`, `PolicyDetail`, `PolicyRule`, `ApplyRef`, `Summary`, `DecisionCounts`, `AiInUse`, `PolicyCounts` and `Deployment` have no property named `refs`, `findings`, `usage`, `matched`, `context` or `note`
