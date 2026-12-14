## ADDED Requirements

### Requirement: Rules in the contract

The contract SHALL declare `GET /api/v1/rules`, a page of rules filtered by several origins, statuses and policies, and `GET /api/v1/rules/{key}`, one rule with its Cedar source.

Scenarios marked "(unit test)" are the implementer's. The rest are locked, read from the committed contract or sent through `api.NewHandler`. What the operations answer, beyond shape and access, belongs to the tickets that serve them (design.md, decision 1).

#### Scenario: the rule list operation

- **WHEN** `paths./api/v1/rules.get` in `api/openapi/openapi.yaml` is read
- **THEN**
  - its `operationId` is `Rules_list`
  - its parameters are `cursor` and `limit` from `PageParams`, and `origin`, `status` and `policy`
  - each of those three is in the query, not required, with no `explode: false`
  - `origin`'s items are `#/components/schemas/PolicyOrigin`, `status`'s are `#/components/schemas/RuleStatus`, and `policy`'s are strings, with `maxItems` 50
  - its `200` response is `#/components/schemas/RuleSummaryPage`

#### Scenario: the rule detail operation

- **WHEN** `paths./api/v1/rules/{key}.get` is read
- **THEN** its `operationId` is `Rules_get`; its one parameter is `key`, in the path, a string with `maxLength` 128; and its `200` response is `#/components/schemas/RuleDetail`

#### Scenario: a rule's fields

- **WHEN** `components.schemas.RuleSummary` is read
- **THEN**
  - its properties are exactly `id`, `key`, `description`, `origin`, `effect`, `action`, `status` and `policies`
  - it requires exactly `id`, `key`, `origin`, `status` and `policies`
  - `origin` is `PolicyOrigin`, `effect` is `Effect`, `action` is `Action` and `status` is `RuleStatus`
  - `policies` is an array of `#/components/schemas/RulePolicy`

#### Scenario: a policy that holds a rule

- **WHEN** `components.schemas.RulePolicy` is read
- **THEN** its properties are exactly `id`, `key`, `name`, `version`, `origin` and `status`; it requires exactly `id`, `key`, `origin` and `status`; `origin` is `PolicyOrigin`; and `status` is `PolicyStatus`

#### Scenario: a rule in detail

- **WHEN** `components.schemas.RuleDetail` is read
- **THEN** its properties are `RuleSummary`'s plus `cedar` and `lastApply`; it requires exactly `RuleSummary`'s required fields; `cedar` is a string; and `lastApply` refers to `ApplyRef`, directly or as the only entry of an `allOf`

#### Scenario: the rule status enum

- **WHEN** `components.schemas.RuleStatus` is read
- **THEN** its values are exactly `active` and `retired`, the values of `registry.rule`'s `status` check

### Requirement: Agents and MCP servers in the contract

The contract SHALL declare `GET /api/v1/agents`, a page of the registry's agents and vendor agents, and `GET /api/v1/mcp-servers`, a page of the systems a gateway route exposes as MCP tools.

#### Scenario: the agent list operation

- **WHEN** `paths./api/v1/agents.get` is read
- **THEN** its `operationId` is `Agents_list`, its parameters include `cursor` and `limit` from `PageParams`, and its `200` response is `#/components/schemas/AgentSummaryPage`

#### Scenario: an agent's fields

- **WHEN** `components.schemas.AgentSummary` is read
- **THEN**
  - its properties are exactly `id`, `type`, `key`, `displayName`, `externalId`, `owner`, `source` and `firstSeenAt`
  - it requires exactly `id`, `type` and `source`
  - `type` is `PrincipalType` and `source` is `ObjectSource`
  - `owner` refers to `PrincipalRef`, directly or as the only entry of an `allOf`
  - `firstSeenAt` is a `date-time` string
  - `externalId` is a string

#### Scenario: the MCP server list operation

- **WHEN** `paths./api/v1/mcp-servers.get` is read
- **THEN** its `operationId` is `McpServers_list`; its parameters are exactly `cursor` and `limit` from `PageParams`; and its `200` response is `#/components/schemas/McpServerSummaryPage`

#### Scenario: an MCP server's fields

- **WHEN** `components.schemas.McpServerSummary` is read
- **THEN**
  - its properties are exactly `id`, `key`, `displayName`, `owner`, `source` and `toolCount`
  - it requires exactly `id`, `source` and `toolCount`
  - `source` is `ObjectSource` and `toolCount` is an `int32` integer
  - `owner` refers to `PrincipalRef`, directly or as the only entry of an `allOf`

#### Scenario: no vendor's name in the new shapes

- **WHEN** the properties of `AgentSummary` and `McpServerSummary` are read
- **THEN** none of their names contains `microsoft`, `copilot`, `teams`, `graph` or `entra`, in any case (ADR-009)

### Requirement: Agents filtered by source

The agent list SHALL take `source`, several `ObjectSource` values, so the console can show the agents Auro has seen that nobody declared ("Found, not registered") apart from the registry's own. Such an agent has no key or name, so the console names it by `externalId`, the subject of its earliest identity. This requirement depends on decision 3 of the 10 Dec sprint plan, and comes out by amendment if that decision says no (design.md, decision 4).

#### Scenario: the source filter

- **WHEN** `paths./api/v1/agents.get` is read
- **THEN** its parameters are exactly `cursor`, `limit` and `source`; and `source` is in the query, not required, with no `explode: false`, and an array whose items are `#/components/schemas/ObjectSource`

### Requirement: The rule, agent and MCP server shapes are JSON Schemas too

`make generate` SHALL emit a JSON Schema for each model this change adds, as it does for every model in `Auro`.

#### Scenario: the JSON Schema files

- **WHEN** `api/jsonschema/` is listed
- **THEN** it holds:
  - `RuleStatus.json`, `RulePolicy.json`, `RuleSummary.json`, `RuleSummaryPage.json` and `RuleDetail.json`
  - `AgentSummary.json` and `AgentSummaryPage.json`
  - `McpServerSummary.json` and `McpServerSummaryPage.json`

### Requirement: Who reads the rules, agents and MCP servers

`GET /api/v1/rules`, `GET /api/v1/rules/{key}`, `GET /api/v1/agents` and `GET /api/v1/mcp-servers` SHALL require a console session, and SHALL be readable by `admin` and `auditor` only. Until a ticket serves an operation, it SHALL answer 503 `unavailable` to those roles, before any query.

#### Scenario: no session

- **WHEN** any of the four operations is called without a session cookie
- **THEN** the response is 401 with a `Problem` of type `no-session`, and no data

#### Scenario: an approver

- **WHEN** a session whose only role is `approver` calls `GET /api/v1/rules`, `GET /api/v1/rules/case-files-stay-in-the-agency`, `GET /api/v1/agents` or `GET /api/v1/mcp-servers`
- **THEN** each response is 403 with a `Problem` of type `no-role`

#### Scenario: the readers before the operations are served (unit test)

- **WHEN** a session with only the `admin` role, and then one with only `auditor`, calls the four operations
- **THEN** each response is 503 with a `Problem` of type `unavailable`

#### Scenario: the role table has no leftovers (unit test)

- **WHEN** `TestEveryOperationHasARole` runs
- **THEN** it passes, the four operations' entries name `admin` and `auditor`, and no entry names an empty `roles` slice

## MODIFIED Requirements

### Requirement: Metadata only

No console operation SHALL return the `refs`, `findings`, `usage` or `matched` columns of `decisions.decision`, or the `context` or `note` columns of `approvals.approval`, under any field name (ADR-022).

#### Scenario: the response shape

- **WHEN** the generated OpenAPI document is read
- **THEN** `DecisionSummary`, `DecisionDetail` and `ApprovalSummary` have no property named `refs`, `findings`, `usage`, `matched`, `context` or `note`

#### Scenario: the new shapes

- **WHEN** the generated OpenAPI document is read
- **THEN** `PolicySummary`, `PolicyDetail`, `PolicyRule`, `ApplyRef`, `Summary`, `DecisionCounts`, `AiInUse`, `PolicyCounts` and `Deployment` have no property named `refs`, `findings`, `usage`, `matched`, `context` or `note`

#### Scenario: the rule, agent and MCP server shapes

- **WHEN** the generated OpenAPI document is read
- **THEN** `RuleSummary`, `RuleDetail`, `RulePolicy`, `AgentSummary` and `McpServerSummary` have no property named `refs`, `findings`, `usage`, `matched`, `context` or `note`
