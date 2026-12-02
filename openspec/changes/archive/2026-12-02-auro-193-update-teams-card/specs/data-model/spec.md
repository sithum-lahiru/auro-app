## ADDED Requirements

### Requirement: A card's update is recorded on its notification

`approvals.notification` SHALL have `update_sent_at`, a nullable `timestamptz` with no default, null on every row written before the migration.

Scenarios are locked.

#### Scenario: the column

- **WHEN** the columns of `approvals.notification` are read
- **THEN** `update_sent_at` is a nullable `timestamp with time zone` with no default

#### Scenario: rows from before

- **GIVEN** a database migrated to the version before this change, with the Northwind seed loaded
- **WHEN** this change's migration runs
- **THEN** every `approvals.notification` row has `update_sent_at` null, and no other column of any row changed
