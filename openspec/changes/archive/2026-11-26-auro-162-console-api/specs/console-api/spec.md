## ADDED Requirements

### Requirement: The policy list

`GET /api/v1/policies` SHALL return a page of `PolicySummary` items ordered by `key`. It SHALL list every status when `status` is absent, and only the statuses named when it's present. It SHALL page by `cursor` and `limit` as every list does, and a cursor that came from another list SHALL be refused with 400 `invalid-request`.

#### Scenario: the seeded policies in key order (unit test)

- **WHEN** `registry.Reader.Policies` is read with no statuses on the seeded database, in `internal/registry`'s tests, where `packRules` is
- **THEN** the keys are `approved-models`, `northwind-access` and `privacy-act-starter`, in that order, and each `ruleCount` is the number of rules in its pack file, as `northwind_test.go`'s `packRules` reads them (2, 11 and 6 on 24 Nov)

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
- **THEN** `privacy-act-starter` has origin `auro_default`, `version` and `baseVersion` `0.1.0`, and `mapsTo` `["Privacy Act"]`; and `northwind-access` has origin `custom`, no `baseVersion`, and `mapsTo` `[]`, not `null`, as does a policy whose `maps_to` is NULL

#### Scenario: the apply that last wrote a policy (unit test)

- **WHEN** the test sets one policy's `last_apply_id` to an apply with repo `northwind/policy`, ref `refs/heads/main` and a `finished_at`, and another to a running apply, and reads the list
- **THEN** the first has `lastApply` with `repo`, `ref`, `commitSha` and `finishedAt`; the second has `lastApply` with no `finishedAt`; and a policy with no `last_apply_id` has no `lastApply`

### Requirement: One policy by key

`GET /api/v1/policies/{key}` SHALL return a `PolicyDetail`: the policy's fields and its rules ordered by `position`, then `key`, with a rule that has no position last. Each rule SHALL carry how many active policies hold it, and an unknown key SHALL be 404 `not-found`, whatever the status of the policy that has it.

#### Scenario: a policy's rules in order (unit test)

- **WHEN** `northwind-access` is read on the seeded database
- **THEN** it has 11 rules with positions 1 to 11 in order, and each has `key`, `description`, `effect`, `action` and `cedar`, with `description` the rule's `@rule` sentence

#### Scenario: a rule with no position (unit test)

- **WHEN** the test adds a policy with four rules, at positions 2, 1 and 2 and one with none, the one with none also having no action, effect, description or condition, and reads it
- **THEN** the rules are in position 1, the two at position 2 by key, then the one with no position, which has no `position`, `action`, `effect`, `description` or `cedar` property

#### Scenario: how many active policies hold a rule (unit test)

- **WHEN** the test adds an active policy, a retired one and a `not_applied` one that each hold the same rule of `approved-models`, and reads `approved-models`
- **THEN** that rule's `activePolicyCount` is 2, the seeded holder and the added active one, and a rule only `approved-models` holds is 1

#### Scenario: a policy with no rules (unit test)

- **WHEN** the test adds a policy with no `policy_rule` rows and reads it
- **THEN** `rules` is `[]`, not `null`, and `ruleCount` is 0

#### Scenario: a retired rule in a policy (unit test)

- **WHEN** the test sets one of `approved-models`' rules to `retired` and reads the list and the policy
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

The summary's `policies` SHALL count the active policies by origin, the ones not applied, the distinct active rules held by at least one active policy, and the distinct active rules held by two or more. A retired rule SHALL count as neither, because the Authorizer loads only active rules in active policies (`RulesetRules`).

#### Scenario: policy counts on the seed (unit test)

- **WHEN** `registry.Reader.PolicyCounts` is read on the seeded database, in `internal/registry`'s tests
- **THEN** `policies` is 2 active Auro defaults, 1 active custom and 0 not applied; `rulesInUse` is the number of distinct rule keys across the three pack files, as `packRules` reads them (19 on 24 Nov); and `rulesShared` is the number of rule keys in two or more of them (0 on 24 Nov)

#### Scenario: policy counts move (unit test)

- **WHEN** the test adds a `not_applied` policy holding a rule an active policy holds, then an active policy holding that rule, then a retired one holding it
- **THEN** after the first `notApplied` rises by 1 and neither rule count changes, after the second `rulesShared` rises by 1 and `rulesInUse` doesn't, and after the third nothing changes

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

## MODIFIED Requirements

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

## REMOVED Requirements

### Requirement: The approvals list takes several statuses

**Reason**: Its "statuses before AURO-162" scenario and its "until AURO-162 serves it" sentence end when this change serves `statuses`. OpenSpec has no way to remove one scenario: a MODIFIED block that leaves a scenario out is refused at archive.

**Migration**: "The approvals tabs", added above, serves `statuses`, and carries AURO-161's locked "the parameters" scenario word for word. OpenSpec refuses one name in both ADDED and REMOVED, so it can't keep this one. AURO-161's locked `approvals_test.go` names this requirement in a comment, and that test still passes.

### Requirement: The new operations need a session and a role

**Reason**: Its "closed until served" and "unbuilt handlers" scenarios and its "until AURO-162 serves them" sentence end when this change serves the four operations.

**Migration**: "Who reads the new operations", added above, opens the four operations to their roles, and carries AURO-161's locked "no session" and "an approver" scenarios word for word. AURO-161's locked `access_test.go` names this requirement in a comment, and that test still passes.
