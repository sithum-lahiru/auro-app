## ADDED Requirements

### Requirement: The seed holds a week of history on any date

The Northwind seed SHALL hold at least 6 days of decision history before its newest row, on any date it runs, with every row in a real monthly partition and holding metadata only (ADR-022).

#### Scenario: a reset on the demo's day

- **WHEN** the seed runs on an empty migrated database with `auro.seed_now` set to 2026-12-01T00:30:00Z
- **THEN** the oldest seeded decision is at or before 2026-11-25T00:30:00Z, and `decisions.decision_default` is empty

#### Scenario: a reset in a month the migration didn't create

- **WHEN** the seed runs on an empty migrated database with `auro.seed_now` set to 2027-06-03T09:00:00Z
- **THEN** `decisions.decision_2027_05` and `decisions.decision_2027_06` exist, they hold the seeded rows dated in May and June, and `decisions.decision_default` is empty

#### Scenario: the order follows time

- **WHEN** the seeded decisions are read in `seq` order
- **THEN** their `at` values never decrease

#### Scenario: one pending decision and one pack

- **WHEN** the seed has run
- **THEN** exactly one `approvals.approval` is `pending`, every other decision with `result = 'pending'` links to an approval that is `approved` or `denied`, and exactly one `evidence.pack` is `ready`, with a period that covers the oldest seeded decision

#### Scenario: a partition the seed adds behaves like the others

- **WHEN** the seed has run with `auro.seed_now` set to 2027-06-03T09:00:00Z, and `auro_migrate` updates a seeded row in `decisions.decision_2027_05`
- **THEN** the update fails on the append-only trigger, and the partition has the same columns, indexes and constraints as one `decisions.ensure_partitions` adds

#### Scenario: the week has each entry point

- **WHEN** the seeded decisions older than one day are counted by `entry_point`
- **THEN** `gateway`, `hook` and `connect` each have at least one

#### Scenario: no content in the log

- **WHEN** every seeded decision's `refs` and `findings` keys are listed
- **THEN** none is `prompt`, `body`, `text`, `content` or `answer`

### Requirement: Model Y is in Canada East

The seed SHALL put Model Y's model in Canada East, where ADR-010 and ADR-020 put the demo's models.

#### Scenario: Model Y's region

- **WHEN** the seed has run
- **THEN** `registry.model` for `model-y` has `region = 'canadaeast'`

### Requirement: Northwind's data for the agents

The seed SHALL declare Northwind's applications as `applicant-files`, and its case decisions, HR payroll and staff policies library, as registry resources with a residency and a coverage, and no agent SHALL be permitted to read HR payroll.

#### Scenario: the resources exist

- **WHEN** the seed has run
- **THEN** `registry.resource` holds active, seeded rows for `applicant-files`, case decisions, HR payroll and `policy-library`, each with `residency = 'CA'`, and exactly one `data_source` with purpose `application_assessment`

#### Scenario: HR payroll is out of the agents' reach

- **WHEN** `auro test-policy` runs `demo/northwind/cases.yaml`
- **THEN** it holds at least one case each for `agent:intake-agent`, `vendor_agent:applicant-helper` and `vendor_agent:m365-copilot` reading HR payroll, and one for a vendor agent reading it on behalf of `person:jordan.blake`, every case where an agent reads HR payroll expects `deny`, with reason code `forbidden` or `no_permit`, and all of them pass
