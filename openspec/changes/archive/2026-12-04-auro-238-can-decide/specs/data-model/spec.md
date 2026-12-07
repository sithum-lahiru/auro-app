## ADDED Requirements

### Requirement: An approval records its approver group

`approvals.approval` SHALL have `approver_group_id`, a nullable `uuid` referencing `registry."group"`, with no default. `approvals.Open` SHALL set it to the active group whose key is the gate's `@approvers`. It SHALL be null on every row written before the migration.

Scenarios are locked.

#### Scenario: the column

- **WHEN** the columns of `approvals.approval` are read
- **THEN** `approver_group_id` is a nullable `uuid` with no default, and a foreign key to `registry."group"(id)`

#### Scenario: rows from before

- **GIVEN** a database migrated to the version before this change, with the Northwind seed loaded
- **WHEN** this change's migration runs
- **THEN** every `approvals.approval` row has `approver_group_id` null, and no other column of any row changed

#### Scenario: Open sets it

- **WHEN** `approvals.Open` opens an approval with `Approvers` `finance-leads`, as `auro_authorizer`
- **THEN** its row's `approver_group_id` is `finance-leads`' id

#### Scenario: the seed

- **WHEN** the Northwind seed is loaded
- **THEN** every seeded `approvals.approval` row has `approver_group_id` set to `finance-leads`' id
