## ADDED Requirements

### Requirement: One requester notice per approval, read only by the registry

`approvals.requester_notice` SHALL allow one row per approval, SHALL take the `approvals` schema's default grants, and SHALL NOT be readable by `auro_authorizer`.

Scenarios are locked.

#### Scenario: a second notice

- **WHEN** a second `requester_notice` row is inserted for an approval that has one
- **THEN** the insert fails on the unique constraint

#### Scenario: the grants

- **WHEN** the privileges on `approvals.requester_notice` are read
- **THEN** `auro_registry` holds exactly `SELECT`, `INSERT` and `UPDATE`, and `auro_authorizer` holds none
