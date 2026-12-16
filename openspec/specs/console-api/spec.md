# console-api Specification

## Purpose
What the console reads from the Auro API (AURO-64, ADR-017, ADR-022, ADR-030): five read operations behind a role table that refuses any operation without an entry; the decision log, the latest row of each chain with filters, keyset paging and one decision with its history and approval; the approvals inbox by status; and evidence packs, with a ready pack's file served only when it matches its SHA-256. Every response is metadata, never a prompt, a payload or personal information.

## Requirements

### Requirement: Signed-in access by role

Every operation under `/api/v1/decisions`, `/api/v1/approvals` and `/api/v1/evidence-packs` SHALL require a console session. Decisions and evidence packs SHALL be readable by the `admin` and `auditor` roles, and approvals by the `admin`, `approver` and `auditor` roles. An operation with no entry in the role table SHALL be refused. Every refusal SHALL be a `Problem`, sent as `application/problem+json`, with a `type` and a plain-language `title` (ADR-030).

#### Scenario: no session

- **WHEN** any of the five operations is called without a session cookie
- **THEN** the response is 401 with a `Problem` of type `no-session`, and no data

#### Scenario: wrong role

- **WHEN** a session whose only role is `approver` calls `GET /api/v1/decisions`
- **THEN** the response is 403 with a `Problem` of type `no-role`, whose title says the decision list needs the admin or auditor role

#### Scenario: right role

- **WHEN** a session with the `auditor` role calls `GET /api/v1/decisions` on the seeded database
- **THEN** the response is 200

### Requirement: List decisions

`GET /api/v1/decisions` SHALL return a page of `DecisionSummary` items, newest first by `at` then `id`. It SHALL include rows from every entry point, and only the latest row of each correction chain: a row is left out when another row's `supersedes_id` points at it. It SHALL filter by `entryPoint`, `result`, `kind`, `from` and `to`. When `from` is absent, it SHALL be 30 days before now, and when `to` is absent, now. It SHALL page by `cursor` and `limit`, as every list does (ADR-030).

#### Scenario: all three entry points

- **WHEN** an auditor lists decisions on the seeded database with no filters
- **THEN** the items include at least one row each with `entryPoint` `gateway`, `hook` and `connect`, ordered by `at` descending

#### Scenario: names, not just ids

- **WHEN** a seeded gateway decision with a winning rule is listed
- **THEN** its item carries `actor.displayName`, `rule.key`, `rule.description`, `policy.key` and the stored `reason`

#### Scenario: a superseded observation is hidden

- **WHEN** a Connect observation row exists, and a later row has `supersedes_id` set to it
- **THEN** only the later row is listed

#### Scenario: filter by entry point and result

- **WHEN** an auditor lists with `entryPoint=hook&result=deny`
- **THEN** every item has `entryPoint` `hook` and `result` `deny`

#### Scenario: an unknown filter value

- **WHEN** an auditor lists with `result=maybe`
- **THEN** the response is 400 with a `Problem` of type `invalid-request`

### Requirement: Paging

Every list in this change SHALL take `cursor` and `limit` from `PageParams`. `limit` SHALL default to 50 and run from 1 to 200, and a value outside that range SHALL be refused, never clamped. `nextCursor` SHALL be absent on the last page. A `cursor` Auro didn't write SHALL be refused.

#### Scenario: following the cursor

- **WHEN** the test inserts 120 decisions in a time window that holds no seeded row and has a partition, such as next month, and an auditor lists with `from` and `to` set to that window and `limit=50`, then follows `nextCursor` twice
- **THEN** the three pages hold 50, 50 and 20 items with no repeats, and the third has no `nextCursor`

#### Scenario: a limit of zero

- **WHEN** an auditor lists decisions with `limit=0`
- **THEN** the response is 400 with a `Problem` of type `invalid-request`

#### Scenario: a limit above the cap

- **WHEN** an auditor lists decisions with `limit=201`
- **THEN** the response is 400 with a `Problem` of type `invalid-request`, and no items

#### Scenario: a cursor Auro didn't write

- **WHEN** an auditor lists decisions with `cursor=not-a-cursor`
- **THEN** the response is 400 with a `Problem` of type `invalid-request`

### Requirement: One decision in detail

`GET /api/v1/decisions/{id}` SHALL return a `DecisionDetail`: the summary fields, plus identification, routed-to resource, apply id, latency, failure flag, `hash` and `prevHash` as lower-case hex, the linked approval if any, and `history`. `history` holds the earlier rows of the same correction chain, oldest first, and the earlier pending row when the decision closes an approval.

#### Scenario: a pending decision and its approval

- **WHEN** an auditor gets the seeded pending decision
- **THEN** `result` is `pending`, and `approval` carries the approval's `status`, `expiresAt` and `actor`

#### Scenario: a corrected observation

- **WHEN** an auditor gets the later row of a correction chain
- **THEN** `history` holds the earlier row

#### Scenario: an unknown id

- **WHEN** an auditor gets a random UUID
- **THEN** the response is 404 with a `Problem` of type `not-found`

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

### Requirement: List approvals

`GET /api/v1/approvals` SHALL return a page of `ApprovalSummary` items, newest first by `requestedAt` then `id`, filtered by `status` or by `statuses`, and pending when it's sent neither.

#### Scenario: the pending inbox

- **WHEN** an approver lists approvals on the seeded database
- **THEN** the seeded pending approval is listed with its actor, action, resource, rule and `expiresAt`

#### Scenario: decided approvals

- **WHEN** the test inserts an approved approval with an on-behalf-of person and a second pending one, and an approver lists with `status=approved`
- **THEN** the approved approval is listed with a `decidedAt`, `decidedBy` and `onBehalfOf`, and no pending approval is listed

#### Scenario: an auditor reads approvals

- **WHEN** an auditor lists approvals on the seeded database
- **THEN** the response is 200

### Requirement: Evidence packs

`GET /api/v1/evidence-packs` SHALL return a page of packs, newest first by `createdAt` then `id`. `GET /api/v1/evidence-packs/{id}/file` SHALL send a `ready` pack's file from `AURO_EVIDENCE_DIR`, as an attachment. It SHALL check the file's SHA-256 against the row before sending any of it.

#### Scenario: the seeded pack

- **WHEN** an auditor lists evidence packs on the seeded database
- **THEN** the page holds one pack with `status` `ready`, its period and its `sha256`

#### Scenario: download

- **WHEN** an auditor downloads the seeded pack
- **THEN** the response is 200, with `Content-Disposition: attachment` and a body whose SHA-256 matches the row

#### Scenario: a pack that isn't ready

- **WHEN** an auditor downloads a pack whose `status` is `queued`
- **THEN** the response is 409 with a `Problem` of type `not-ready`

#### Scenario: a file that doesn't match its hash

- **WHEN** the file under `AURO_EVIDENCE_DIR` differs from the row's `sha256`
- **THEN** the response is 500 with a `Problem` of type `internal`, no file bytes are sent, and an error is logged with the request ID and pack ID

#### Scenario: a ready pack with no file

- **WHEN** a pack row is `ready` and no file is at its `storage_key` under `AURO_EVIDENCE_DIR`
- **THEN** the response is 500 with a `Problem` of type `internal`, and an error is logged with the request ID and pack ID

#### Scenario: a storage key that leaves the directory

- **WHEN** a pack row's `storage_key` is `../../etc/passwd`
- **THEN** the response is 500 with a `Problem` of type `internal`, and nothing outside `AURO_EVIDENCE_DIR` is read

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

### Requirement: The policy list

`GET /api/v1/policies` SHALL return a page of `PolicySummary` items ordered by `key`. It SHALL list every status when `status` is absent, and only the statuses named when it's present. It SHALL page by `cursor` and `limit` as every list does, and a cursor that came from another list SHALL be refused with 400 `invalid-request`.

#### Scenario: the seeded policies in key order (unit test)

- **WHEN** `registry.Reader.Policies` is read with no statuses on the seeded database, in `internal/registry`'s tests, where `packRules` is
- **THEN** the keys are `approved-models`, `northwind-access` and `privacy-act-starter`, in that order, and each `ruleCount` is the number of rules in its policy file, as `northwind_test.go`'s `packRules` reads them (2, 13 and 4 after AURO-146)

#### Scenario: paging by key (unit test)

- **WHEN** the list is read with `limit=1`, then with each `nextCursor` until there's none
- **THEN** the three pages hold one policy each, in key order, the last has no `nextCursor`, and no policy appears twice

#### Scenario: a cursor from another list (unit test)

- **WHEN** the list is read with a `nextCursor` taken from `GET /api/v1/decisions`
- **THEN** the response is 400 with a `Problem` of type `invalid-request`

#### Scenario: the status filter (unit test)

- **WHEN** the test adds a `not_applied` policy and a `retired` one, and reads the list with no `status`, with `status=active&status=not_applied`, with `status=retired`, and with `status=active&status=active`
- **THEN** the first lists all five, the second lists the three active ones and the `not_applied` one, the third lists only the retired one, and the fourth lists each active policy once

#### Scenario: a policy's fields (unit test)

- **WHEN** `registry.Reader.Policies` is read on the seeded database, in `internal/registry`'s tests
- **THEN** `privacy-act-starter` has origin `auro_default`, `version` and `baseVersion` `0.2.0`, and `mapsTo` `["Privacy Act"]`; and `northwind-access` has origin `custom`, no `baseVersion`, and `mapsTo` `[]`, not `null`, as does a policy whose `maps_to` is NULL

#### Scenario: the apply that last wrote a policy (unit test)

- **WHEN** the test sets one policy's `last_apply_id` to an apply with repo `northwind/policy`, ref `refs/heads/main` and a `finished_at`, and another to a running apply, and reads the list
- **THEN** the first has `lastApply` with `repo`, `ref`, `commitSha` and `finishedAt`; the second has `lastApply` with no `finishedAt`; and a policy with no `last_apply_id` has no `lastApply`

### Requirement: One policy by key

`GET /api/v1/policies/{key}` SHALL return a `PolicyDetail`: the policy's fields and its rules ordered by `position`, then `key`, with a rule that has no position last. Each rule SHALL carry how many active policies hold it, and an unknown key SHALL be 404 `not-found`, whatever the status of the policy that has it.

#### Scenario: a policy's rules in order (unit test)

- **WHEN** `northwind-access` is read on the seeded database
- **THEN** it has 13 rules with positions 1 to 13 in order, and each has `key`, `description`, `effect`, `action` and `cedar`, with `description` the rule's `@rule` sentence

#### Scenario: a rule with no position (unit test)

- **WHEN** the test adds a policy with four rules, at positions 2, 1 and 2 and one with none, the one with none also having no action, effect, description or condition, and reads it
- **THEN** the rules are in position 1, the two at position 2 by key, then the one with no position, which has no `position`, `action`, `effect`, `description` or `cedar` property

#### Scenario: how many active policies hold a rule (unit test)

- **WHEN** the test adds an active policy, a retired one and a `not_applied` one that each hold the same rule of `privacy-act-starter`, and reads `privacy-act-starter`
- **THEN** that rule's `activePolicyCount` is 2, the seeded holder and the added active one, and a rule only `privacy-act-starter` holds is 1

#### Scenario: a policy with no rules (unit test)

- **WHEN** the test adds a policy with no `policy_rule` rows and reads it
- **THEN** `rules` is `[]`, not `null`, and `ruleCount` is 0

#### Scenario: a retired rule in a policy (unit test)

- **WHEN** the test sets one of `privacy-act-starter`'s rules to `retired` and reads the list and the policy
- **THEN** `ruleCount` is unchanged, the rule is still in `rules`, because a policy's detail shows every rule it holds, whatever the rule's status, and its `activePolicyCount` is still 1, because it counts active policies whatever the rule's own status

#### Scenario: an unknown key, and a retired one (unit test)

- **WHEN** `GET /api/v1/policies/no-such-policy` is called, and then a retired policy's key
- **THEN** the first is 404 with a `Problem` of type `not-found`, and the second is 200

### Requirement: The summary's range

`GET /api/v1/summary` SHALL count decisions over `[from, to)`. `to` SHALL default to now, and `from` to 24 hours before `to`. A `from` that isn't before `to`, or a range over 31 days, SHALL be refused with 400 `invalid-request`, and no count read. The response SHALL not echo the range. Its reads SHALL end within 5 seconds, or it SHALL answer 503 `unavailable` with a title of its own.

#### Scenario: no range (unit test)

- **WHEN** the test's clock is 12:00 UTC on a fixed day D in January 2026, before any seeded week, it adds a decision at each of D 11:00, D 12:00, D−1 12:00 and D−1 11:59, and calls `GET /api/v1/summary` with no parameters
- **THEN** `decisions.all` is 2: the rows at D 11:00 and D−1 12:00, which is `from`. The rows at D 12:00, which is `to`, and at D−1 11:59 are left out

#### Scenario: half-open (unit test)

- **WHEN** the test adds rows at `from`, one nanosecond before `to`, and at `to`
- **THEN** the first two are counted and the third isn't

#### Scenario: one end given (unit test)

- **WHEN** only `to` is sent, three days before the clock, and then only `from` is sent, one hour before the clock
- **THEN** the first counts [`to` − 24 hours, `to`) and the second counts [`from`, now)

#### Scenario: a range refused (unit test)

- **WHEN** the summary is called with `from` equal to `to`, with `from` after `to`, with only `from` after the clock, with `from` 31 days and one second before `to`, and with only `from` 32 days before the clock
- **THEN** each response is 400 with a `Problem` of type `invalid-request`, whose title names no date

#### Scenario: the longest range (unit test)

- **WHEN** the summary is called with `from` exactly 31 days before `to`
- **THEN** the response is 200

#### Scenario: a count that runs out of time (unit test)

- **WHEN** another transaction holds `decisions.decision` locked, the server's summary deadline is set to 200 ms, and an auditor calls `GET /api/v1/summary`
- **THEN** the response is 503 with a `Problem` of type `unavailable` within a second, its title says it took too long, not that the database is unreachable, the log has an `api.failed` line with the request id, and no registry query is left waiting on the lock

#### Scenario: each field from its own count (unit test)

- **WHEN** the test reads the summary over a range of its own, adds rows that move each count by a different amount (blocked 1, flagged 2, rerouted 3, pending 4; approvals waiting 1; agents 1, apps 2, vendor agents 3; Auro defaults 1, custom 2, not applied 3, rules in use 4, rules shared 5), and reads it again
- **THEN** each field has risen by exactly its own amount, and `all` by 10, so `GetSummary` copying a count into the wrong field fails

### Requirement: Decision counts

The summary's `decisions` SHALL count only the latest row of each correction chain, as the decision list does: a row is left out when another row's `supersedes_id` points at it. `all` SHALL count every row, `blocked` the decisions whose result is `deny`, `rerouted` the decisions with `routedTo` set, `flagged` the observations whose result is `deny`, and `pending` the decisions whose result is `pending`.

#### Scenario: each count's meaning (unit test)

- **WHEN** the test adds, inside one range of its own, an allowed decision, a denied decision, a denied observation, a pending decision, a routed and allowed decision, an allowed observation, and a routed and denied decision
- **THEN** `all` is 7, `blocked` is 2, `rerouted` is 2, `flagged` is 1 and `pending` is 1

#### Scenario: a superseded row (unit test)

- **WHEN** the test adds a denied observation and a decision that supersedes it with result `allow`
- **THEN** `all` rises by 1, `flagged` doesn't rise, and the superseding decision is counted once

#### Scenario: a chain that leaves the range (unit test)

- **WHEN** a row inside the range is superseded by a row after `to`
- **THEN** the earlier row isn't counted, as the decision list leaves it out

#### Scenario: the same rows as the list (unit test)

- **WHEN** `decisionlog.Reader.List` pages through the same range with a limit of 200, in `internal/decisionlog`'s tests
- **THEN** its item count equals `Counts`' `all`

### Requirement: Approvals waiting

The summary's `approvalsWaiting` SHALL count the approvals whose status is `pending` now, whatever the range.

#### Scenario: approvals waiting (unit test)

- **WHEN** the test adds one pending approval and one each of approved, denied, expired and cancelled, and reads `approvals.Reader.CountPending` before and after, in `internal/approvals`'s tests
- **THEN** it rises by 1

### Requirement: AI in use

The summary's `aiInUse` SHALL count the active apps, agents and vendor agents by type, observed ones included, less the registry's own `connect` and `teams-bot` apps, which it leaves out by key.

#### Scenario: AI in use (unit test)

- **WHEN** the test adds an active observed agent with no key, an active seeded app with another key, a retired agent, an active person, and Auro's `connect` and `teams-bot` apps
- **THEN** `aiInUse.agents` rises by 1, `aiInUse.apps` rises by 1 for the other seeded app and not for `connect` or `teams-bot`, and the retired agent and the person aren't counted

### Requirement: Policy counts

The summary's `policies` SHALL count the active policies by origin, the Auro defaults not applied, the distinct active rules held by at least one active policy, and the distinct active rules held by two or more. A custom policy that isn't applied SHALL NOT count as not applied, because `notApplied` is the Auro defaults the client hasn't adopted (AURO-161). A retired rule SHALL count as neither, because the Authorizer loads only active rules in active policies (`RulesetRules`).

#### Scenario: policy counts on the seed (unit test)

- **WHEN** `registry.Reader.PolicyCounts` is read on the seeded database, in `internal/registry`'s tests
- **THEN** `policies` is 2 active Auro defaults, 1 active custom and 0 not applied; `rulesInUse` is the number of distinct rule keys across the three pack files, as `packRules` reads them (19 on 24 Nov); and `rulesShared` is the number of rule keys in two or more of them (0 on 24 Nov)

#### Scenario: policy counts move (unit test)

- **WHEN** the test adds a `not_applied` Auro default holding a rule an active policy holds, then an active policy holding that rule, then a retired one holding it
- **THEN** after the first `notApplied` rises by 1 and neither rule count changes, after the second `rulesShared` rises by 1 and `rulesInUse` doesn't, and after the third nothing changes

#### Scenario: a custom policy not applied (unit test)

- **WHEN** the test adds a custom policy with status `not_applied`
- **THEN** `notApplied`, `activeAuroDefault` and `activeCustom` don't change

#### Scenario: a retired rule isn't in use (unit test)

- **WHEN** the test sets a rule that only one active policy holds to `retired`, and then adds another of that policy's rules to a second active policy and sets that rule to `retired`
- **THEN** after the first `rulesInUse` falls by 1, and after the second `rulesInUse` falls by 1 and `rulesShared` falls by 1

### Requirement: The organisation name

`GET /api/v1/deployment` SHALL give the organisation's name from `AURO_ORGANISATION_NAME`, trimmed, and none when it's unset or blank. The registry SHALL start with it unset. Both Coolify files SHALL set it, to the same value.

#### Scenario: set and unset (unit test)

- **WHEN** the deployment is read from a server whose `OrganisationName` is `Northwind Housing Agency`, and then from one whose `OrganisationName` is empty
- **THEN** the first has `organisationName` `Northwind Housing Agency`, and the second has no `organisationName` property

#### Scenario: the environment value (unit test)

- **WHEN** `loadConfig` reads `AURO_ORGANISATION_NAME` as `  Northwind Housing Agency `, unset, and `   `
- **THEN** the first gives `Northwind Housing Agency`, and the others give an empty value and no error

#### Scenario: the compose files (unit test)

- **WHEN** `scripts/check-coolify-files.sh` runs, and `docker compose config` reads each Coolify file with `AURO_ORGANISATION_NAME` unset
- **THEN** the script passes, and `registry`'s `AURO_ORGANISATION_NAME` is `Northwind Housing Agency` in both

### Requirement: The approvals tabs

`GET /api/v1/approvals` SHALL list the approvals whose status is any of `statuses`, list pending ones when it's sent neither `status` nor `statuses`, and refuse both together with 400 `invalid-request`. `status` SHALL keep no default in the contract, and `statuses` SHALL be sent exploded. It replaces AURO-161's "The approvals list takes several statuses", which AURO-161's locked `approvals_test.go` names, with that requirement's locked scenario below.

#### Scenario: the parameters

- **WHEN** `paths./api/v1/approvals.get`'s parameters are read
- **THEN** `status` is one `ApprovalStatus`, not required, with no `default` and with `explode: false`; and `statuses` is in the query, not required, with no `explode: false`, and an array whose items are `#/components/schemas/ApprovalStatus`

#### Scenario: the Decided tab (unit test)

- **WHEN** the test adds an approved, a denied, an expired, a cancelled and a second pending approval, and lists with `statuses=approved&statuses=denied&statuses=expired&statuses=cancelled` and no `status`
- **THEN** exactly the four decided ones are listed, newest first by `requestedAt`, and no pending one

#### Scenario: the All tab pages across statuses (unit test)

- **WHEN** the same rows are listed with all five `statuses` and `limit=2`, then with each `nextCursor`
- **THEN** every row is listed once, newest first, across the pages

#### Scenario: both filters (unit test)

- **WHEN** the list is called with `status=pending&statuses=pending`, and with `status=approved&statuses=denied`
- **THEN** each response is 400 with a `Problem` of type `invalid-request`, and no items

#### Scenario: neither filter (unit test)

- **WHEN** the list is called with neither, and then with `status=pending` alone
- **THEN** both list only pending approvals, the same ones

#### Scenario: a repeated status (unit test)

- **WHEN** the list is called with `statuses=approved&statuses=approved`
- **THEN** each approved approval is listed once

### Requirement: Who reads the new operations

`GET /api/v1/policies`, `GET /api/v1/policies/{key}`, `GET /api/v1/summary` and `GET /api/v1/deployment` SHALL require a console session. The two policy operations and the summary SHALL be readable by `admin` and `auditor` only, and the deployment by any session with a role. It replaces AURO-161's "The new operations need a session and a role", with its two locked scenarios.

#### Scenario: no session

- **WHEN** any of the four operations is called without a session cookie
- **THEN** the response is 401 with a `Problem` of type `no-session`, and no data

#### Scenario: an approver

- **WHEN** a session whose only role is `approver` calls `GET /api/v1/policies`, `GET /api/v1/policies/privacy-act-starter` or `GET /api/v1/summary`
- **THEN** each response is 403 with a `Problem` of type `no-role`

#### Scenario: the readers (unit test)

- **WHEN** a session with only the `admin` role, and then one with only `auditor`, calls the three operations
- **THEN** each response is 200

#### Scenario: the deployment for each role (unit test)

- **WHEN** sessions with only `admin`, only `approver` and only `auditor` call `GET /api/v1/deployment`, and a session with no role does too
- **THEN** the first three are 200, and the last is 403 with a `Problem` of type `no-role`

#### Scenario: the role table has no leftovers (unit test)

- **WHEN** `TestEveryOperationHasARole` runs
- **THEN** it passes, and no entry names an empty `roles` slice

### Requirement: Whether the signed-in person can decide an approval

Every `ApprovalSummary` the API answers SHALL carry `canDecide` for the session's own principal at the request's time: true only when the approval is `pending`, its `expiresAt` is after that time, and the principal is an active person in its pool. Approve and deny SHALL still refuse anyone outside the pool.

Scenarios marked "(unit test)" are the implementer's. The rest are locked.

#### Scenario: someone in the pool

- **WHEN** `jordan.blake` lists pending approvals on the seeded database
- **THEN** scene 4's approval has `canDecide` true

#### Scenario: an admin outside the group

- **WHEN** `maya.chen`, with the `admin` role and not in `finance-leads`, lists pending approvals on the seeded database
- **THEN** scene 4's approval has `canDecide` false

#### Scenario: the actor

- **GIVEN** Maya Chen added to `finance-leads`, and an approval opened through `approvals.Open` with `Approvers` `finance-leads` and `jordan.blake` as the actor
- **WHEN** `jordan.blake` lists pending approvals, and then `maya.chen` does
- **THEN** that approval has `canDecide` false for Jordan and true for Maya

#### Scenario: the person acted for

- **GIVEN** Maya Chen added to `finance-leads`, and an approval opened through `approvals.Open` with `Approvers` `finance-leads`, the intake agent as the actor, acting for `maya.chen`
- **WHEN** `maya.chen` lists pending approvals, and then `jordan.blake` does
- **THEN** that approval has `canDecide` false for Maya and true for Jordan

#### Scenario: a decided approval

- **WHEN** `jordan.blake` approves scene 4's approval, then lists with `status=approved`
- **THEN** the approve response and the listed approval each have `canDecide` false

#### Scenario: pending, past its expiry

- **GIVEN** scene 4's approval, still `pending`, with its `expires_at` set by the test to one minute before now, and no expiry sweep run
- **WHEN** `jordan.blake` lists pending approvals
- **THEN** scene 4's approval is listed as `pending` with `canDecide` false

#### Scenario: a pool member since retired (unit test)

- **GIVEN** scene 4's approval, and `jordan.blake`'s principal then set to `retired`
- **WHEN** `Reader.List` lists pending approvals with a `Viewer` for Jordan's principal
- **THEN** scene 4's approval has `CanDecide` false

#### Scenario: the decision detail

- **WHEN** `jordan.blake`, given the `admin` role for the test, and then `maya.chen` get scene 4's pending decision by id
- **THEN** its `approval` has `canDecide` true for Jordan and false for Maya

#### Scenario: still refused

- **WHEN** `maya.chen` posts `{}` to scene 4's approval's `approve`
- **THEN** the response is 403 with a `Problem` of type `not-an-approver`, and the approval is still pending

#### Scenario: a page of 200 (unit test)

- **GIVEN** 200 pending approvals, opened through `approvals.Open`
- **WHEN** `jordan.blake` lists them with `limit=200`
- **THEN** the registry runs one query for the page, and each item's `canDecide` matches `IsApprover` for it

### Requirement: The approver group on an approval

An `ApprovalSummary` SHALL carry `approverGroup`, a `GroupRef` with the group's `id`, `key` and `displayName`, for the gate's `@approvers` group the approval opened with. An approval opened before AURO-238 SHALL have no `approverGroup`.

Scenarios marked "(unit test)" are the implementer's. The rest are locked.

#### Scenario: the seeded approval

- **WHEN** an approver lists pending approvals on the seeded database
- **THEN** scene 4's approval has `approverGroup` with `key` `finance-leads` and `displayName` `Finance leads`

#### Scenario: opened by the Authorizer

- **GIVEN** an approval opened through `approvals.Open` with `Approvers` `finance-leads`
- **WHEN** an approver lists pending approvals
- **THEN** that approval has `approverGroup` with `key` `finance-leads`

#### Scenario: opened before

- **GIVEN** a pending approval inserted with no `approver_group_id`, with `jordan.blake` in its pool
- **WHEN** `jordan.blake` lists pending approvals
- **THEN** that approval has no `approverGroup` property, and `canDecide` true

#### Scenario: a renamed group (unit test)

- **GIVEN** scene 4's approval, and `finance-leads`' `display_name` then changed to `Finance team`
- **WHEN** an approver lists pending approvals
- **THEN** scene 4's approval's `approverGroup.displayName` is `Finance team`

#### Scenario: in the contract

- **WHEN** `api/jsonschema/ApprovalSummary.json` is read
- **THEN** `canDecide` is a required boolean, `approverGroup` is an optional reference to `GroupRef`, and `GroupRef` requires `id` and `key`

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

`GET /api/v1/rules`, `GET /api/v1/rules/{key}`, `GET /api/v1/agents` and `GET /api/v1/mcp-servers` SHALL require a console session, and SHALL be readable by `admin` and `auditor` only. Until a ticket serves an operation, it SHALL answer 503 `unavailable` to those roles, before any query. AURO-16 serves the agents and MCP servers.

#### Scenario: no session

- **WHEN** any of the four operations is called without a session cookie
- **THEN** the response is 401 with a `Problem` of type `no-session`, and no data

#### Scenario: an approver

- **WHEN** a session whose only role is `approver` calls `GET /api/v1/rules`, `GET /api/v1/rules/case-files-stay-in-the-agency`, `GET /api/v1/agents` or `GET /api/v1/mcp-servers`
- **THEN** each response is 403 with a `Problem` of type `no-role`

#### Scenario: the readers before the operations are served (unit test)

- **WHEN** a session with only the `admin` role, and then one with only `auditor`, calls `GET /api/v1/rules` and `GET /api/v1/rules/case-files-stay-in-the-agency`
- **THEN** each response is 503 with a `Problem` of type `unavailable`

#### Scenario: the readers once agents and MCP servers are served

- **WHEN** a session with only the `admin` role, and then one with only `auditor`, calls `GET /api/v1/agents` and `GET /api/v1/mcp-servers`
- **THEN** each response is 200 with a page

#### Scenario: the role table has no leftovers (unit test)

- **WHEN** `TestEveryOperationHasARole` runs
- **THEN** it passes, the four operations' entries name `admin` and `auditor`, and no entry names an empty `roles` slice

### Requirement: The agent list

`GET /api/v1/agents` SHALL answer a page of the active agents and vendor agents, ordered by key, then id, keyless last. `externalId` SHALL be the subject of the earliest identity, by `created_at`, then `id`. `source` SHALL keep only the sources it names.

Unmarked scenarios are locked, sent through `api.NewHandler` against Postgres seeded with `demo/northwind/seed.sql`. Rows a scenario adds are its own.

#### Scenario: Northwind's agents

- **WHEN** an auditor lists the agents with no parameters
- **THEN**
  - the items with a key are exactly the seed's active agents and vendor agents with a key, read from the database at test time, in key order, and every item with no key comes after them
  - `applicant-helper`, `intake-agent` and `m365-copilot` are among them
  - `applicant-helper` is a `vendor_agent` named "Applicant helper", with source `seeded` and owner Jordan Blake, a `person`
  - `intake-agent` is an `agent` with owner Maya Chen
  - `m365-copilot` has no `owner`
  - no item is a `person` or an `app`

#### Scenario: an agent Auro has seen that nobody declared

- **WHEN** the test adds an active observed `vendor_agent` with no key and no name, first seen at a known time, with two identities whose subjects are `client-b` and then, created a second later, `client-c`
- **THEN** its item comes after every item with a key, with no `key`, no `displayName` and no `owner`, `externalId` `client-b`, source `observed`, and `firstSeenAt` the known time

#### Scenario: retired agents stay out

- **WHEN** the test adds a retired agent with the key `old-intake-agent`
- **THEN** no item has the key `old-intake-agent`, with or without a `source`

#### Scenario: filtered by source

- **WHEN** the test adds an observed agent, and the auditor lists with `source=observed`, then with `source=declared&source=seeded`
- **THEN** the first page holds the observed agent and no item whose source isn't `observed`; the second holds `applicant-helper`, `intake-agent` and `m365-copilot` and no item whose source is `observed`

#### Scenario: following the cursor across the keyless agents

- **WHEN** the test adds 120 active observed agents with no key, and the auditor lists with `limit=50`, then follows `nextCursor` until it's absent
- **THEN** the pages hold every agent from the unpaged list exactly once, in the same order, the keyed ones first, and only the last page has no `nextCursor`

#### Scenario: a page that ends on the last keyed agent

- **WHEN** the test adds one observed agent with no key, and the auditor lists with `source=seeded&source=observed` and `limit` set to the number of active seeded agents and vendor agents with a key, read from the database at test time, then follows `nextCursor`
- **THEN** the first page is exactly those keyed agents, in key order, and the second holds the observed agent, with no repeats

#### Scenario: a cursor from another list

- **WHEN** the auditor lists the agents with a `nextCursor` from `GET /api/v1/policies`, and then lists the policies with a `nextCursor` from the agents
- **THEN** each response is 400 with a `Problem` of type `invalid-request`, and no items

### Requirement: The MCP server list

`GET /api/v1/mcp-servers` SHALL answer a page of the active systems in `registry.resource` that have at least one active tool with a `registry.tool` row, ordered by key, then id, with the ones that have no key last. `toolCount` SHALL count those tools. `owner` SHALL be the system's `owner_id`'s principal, and absent when it has none.

#### Scenario: Northwind's MCP servers

- **WHEN** an auditor lists the MCP servers
- **THEN** the one item is `case-system`, named "Case system", with source `seeded`, `toolCount` 3, and owner Jordan Blake; `hr-payroll` and `northwind-m365` aren't listed

#### Scenario: only the tools with a route count

- **WHEN** the test retires `case-system.update-case`, and adds to `case-system` an active tool resource with no `registry.tool` row
- **THEN** `case-system`'s `toolCount` is 2

#### Scenario: a system with no routed tool, and a retired one

- **WHEN** the test adds an active system whose only tool has no `registry.tool` row, and a retired system with an active routed tool
- **THEN** neither is listed

#### Scenario: following the cursor across the MCP servers

- **WHEN** the test adds 60 active systems, each with one active routed tool, a third of them with no key, and the auditor lists with `limit=25`, then follows `nextCursor` until it's absent
- **THEN** the pages hold every system from the unpaged list exactly once, in the same order, the keyed ones first, and only the last page has no `nextCursor`

### Requirement: Key-and-id cursors are opaque and checked

`internal/page` SHALL turn a position in a list ordered by a key that may be absent, then by id, into an opaque cursor and back, and SHALL refuse anything it didn't make.

#### Scenario: a round trip (unit test)

- **WHEN** a `KeyIDCursor` with a key, and then one with no key, is turned into a string and parsed
- **THEN** each result has the same key, or none, and the same id, and the string is base64url with no padding

#### Scenario: refused input (unit test)

- **WHEN** `ParseKeyID` gets an empty string, text that isn't base64url, a `KeyCursor`'s string, a `Cursor`'s string, or `kid:` followed by anything but a UUID
- **THEN** it returns `ErrInvalid`
