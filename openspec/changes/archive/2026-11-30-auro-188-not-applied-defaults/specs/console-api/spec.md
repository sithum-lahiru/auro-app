## MODIFIED Requirements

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
