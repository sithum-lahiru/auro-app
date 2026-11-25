## ADDED Requirements

### Requirement: The seeded week has the live demo's shape

The Northwind seed's week SHALL hold the Applicant helper's gateway calls on behalf of Maya, as the demo's live beats make them, and its rows SHALL fall in Ottawa business hours, varying from day to day, the same on every reset.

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
- **THEN** each gives the same result all three times, the figures in design.md: Auro gateway 24 allowed, 1 blocked, 7 sent for approval; Live hook 5 and 2; Activity check 3 and 4, counted by read; approvals 5 approved, 1 denied, 1 pending

#### Scenario: the same week on every reset (unit test)

- **WHEN** the seed runs twice on empty databases with the same `auro.seed_now`
- **THEN** both hold the same decision ids with the same `at` values

### Requirement: The demo pack matches the seed

The seeded evidence pack's file SHALL show the figures of the seed it ships with, under the console's labels, and SHALL NOT be marked as a sample.

#### Scenario: the figures (walkthrough)

- **WHEN** the local stack is reset with `make db-reset`, and the pack is downloaded from `/evidence`
- **THEN** its count of allowed, blocked and sent-for-approval decisions for Auro gateway, Live hook and Activity check, and its approvals line, equal what design.md's two counting queries give

#### Scenario: not a sample (walkthrough)

- **WHEN** the pack's text is extracted
- **THEN** it holds no "SAMPLE" or "not generated", and no section that says it has nothing to show, and under the Live hook and Activity check figures it says "Illustrative: Live hook and Activity check aren't live in this deployment."
