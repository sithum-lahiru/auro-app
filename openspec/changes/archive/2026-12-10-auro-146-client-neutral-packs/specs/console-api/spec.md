## MODIFIED Requirements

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

