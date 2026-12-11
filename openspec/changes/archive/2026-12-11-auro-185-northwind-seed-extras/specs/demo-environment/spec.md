## MODIFIED Requirements

### Requirement: The seeded week has the live demo's shape

The Northwind seed's week SHALL hold the Applicant helper's gateway calls on behalf of Maya, as the demo's live beats make them, and its rows SHALL fall in Ottawa business hours, varying from day to day, the same on every reset. Copilot's reads SHALL each act for a different person, and the week SHALL hold one personal-information call that `pii-stays-in-canada` blocks, decided as the seeded rules decide it.

#### Scenario: the Applicant helper searches for Maya (unit test)

- **WHEN** the seed runs with `auro.seed_now` set to 2026-12-01T00:30:00Z, and its decisions older than one day are listed
- **THEN** at least three are `gateway` decisions by `applicant-helper` on behalf of `maya.chen`, a `call` on `case-system.search-cases`, `allow`, winning `applicant-helper-uses-case-tools`

#### Scenario: Maya's update is held and approved (unit test)

- **WHEN** the same seed's decisions by `applicant-helper` on `case-system.update-case` are listed in `seq` order
- **THEN** the first is `pending`, winning `case-updates-need-approval`. Its approval is `approved`, `decided_by` `jordan.blake`, with `on_behalf_of` `maya.chen` and a `context.reason`, and has a `teams` notification with `sent_at` set. A later decision is `allow` with the same `approval_id`, and the approval's `decided_at` falls between the pending decision's `at` and the retry's

#### Scenario: a working week in Ottawa (unit test)

- **WHEN** the seed runs with `auro.seed_now` set to 2026-12-01T00:30:00Z, then to 2027-06-03T09:00:00Z, and its decisions older than one day are read in `America/Toronto`
- **THEN** each falls between 09:00 and 17:00, none falls on a Sunday, each Saturday has fewer rows than any weekday, at least three dates have different counts, and no two dates share every time of day

#### Scenario: a reset on a Sunday morning (unit test)

- **WHEN** the seed runs with `auro.seed_now` set to 2026-11-29T13:00:00Z, 08:00 on a Sunday in Ottawa
- **THEN** the oldest seeded decision is at or before 2026-11-23T13:00:00Z, and the ready pack's period covers its day

#### Scenario: the same figures on any weekday (unit test)

- **WHEN** the seed runs with `auro.seed_now` on a Sunday (2026-11-29T13:00:00Z), a Monday (2026-11-30T15:00:00Z) and a Friday (2026-11-27T15:00:00Z), and design.md's two counting queries run after each
- **THEN** each gives the same result all three times, the figures in design.md: Auro gateway 24 allowed, 2 blocked, 7 sent for approval; Live hook 5 and 2; Activity check 3 and 4, counted by read; approvals 5 approved, 1 denied, 1 pending

#### Scenario: the same week on every reset (unit test)

- **WHEN** the seed runs twice on empty databases with the same `auro.seed_now`
- **THEN** both hold the same decision ids with the same `at` values

#### Scenario: Copilot reads for six people (unit test)

- **WHEN** the seed runs with `auro.seed_now` set to 2026-12-01T00:30:00Z, and its `connect` decisions older than one day that no decision supersedes are listed
- **THEN** there are six, one on behalf of each of `maya.chen`, `jordan.blake`, `priya.nair`, `sam.okafor`, `lena.ortiz` and `arjun.mehta`, on at least three different resources. Three are `deny` with `pii` in their data classes, and three are `allow` with only `internal`

#### Scenario: a residency deny (unit test)

- **WHEN** the same seed's `gateway` decisions whose result is `deny` are listed
- **THEN** exactly one is by `intake-agent`, with no `on_behalf_of`, an `invoke` of `model-e` with the data class `pii`, winning `pii-stays-in-canada`, and its reason is "Blocked by pii-stays-in-canada in approved-models: Personal information goes only to models hosted in Canada."
- **AND** the seeded rules decide that call `deny`, with reason code `forbidden`, winning `pii-stays-in-canada`, with the same reason

## ADDED Requirements

### Requirement: Northwind has six staff

The Northwind seed SHALL hold six people, `maya.chen`, `jordan.blake`, `priya.nair`, `sam.okafor`, `lena.ortiz` and `arjun.mehta`, each with an `oidc` identity whose subject is the fixed id of the user with the same username in both `config/keycloak/auro-realm.json` and `config/keycloak/auro-realm.dae.json`. Sam Okafor, Lena Ortiz and Arjun Mehta SHALL have no realm role and be in no group, so none of them approves, and the console shows them only its no-role screen.

#### Scenario: the seed and the realms name the same people (unit test)

- **WHEN** the seed has run on an empty migrated database, and the users of both realm files are read
- **THEN** `registry.principal` holds exactly those six active `person` rows, each has one `oidc` identity under the seed's issuer, and its subject is the `id` of the realm user whose `username` is its key, in both files, and each file holds exactly those six users

#### Scenario: the new staff approve nothing (unit test)

- **WHEN** the seed has run, and both realm files are read
- **THEN** no `registry.group_member` row names `sam.okafor`, `lena.ortiz` or `arjun.mehta`, and their realm users have no `realmRoles` in either file
