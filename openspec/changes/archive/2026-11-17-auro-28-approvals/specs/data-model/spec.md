## MODIFIED Requirements

### Requirement: Grants per role

Each service role SHALL be able to do exactly what the grants in `contract.sql` allow, plus AURO-28's `INSERT` for `auro_authorizer` on `approvals.approval` and `approvals.approver` (ADR-032), and nothing more. A table created later by `auro_migrate` SHALL inherit its schema's default privileges.

#### Scenario: the registry role

- **WHEN** the session runs as `auro_registry`
- **THEN** it can insert, update and select on every table in `registry`, `approvals`, `connect`, `jobs`, `auth` and `evidence`, and can select from `decisions.decision`

#### Scenario: only the Authorizer writes the log

- **WHEN** the session runs as `auro_registry` and inserts a row into `decisions.decision`
- **THEN** the insert fails with permission denied

#### Scenario: what the registry role may delete

- **WHEN** the session runs as `auro_registry` and deletes from `registry.group_member`, `registry.group_mapping`, `registry.label_mapping`, `registry.policy_rule`, `registry.policy_scope`, `approvals.token`, `jobs.job` and `auth.session`
- **THEN** each delete succeeds

#### Scenario: what the registry role may not delete

- **WHEN** the session runs as `auro_registry` and deletes from `registry.principal`, `registry.rule`, `approvals.approval`, `connect.interaction` or `evidence.pack`
- **THEN** each delete fails with permission denied

#### Scenario: no role but the owner truncates

- **WHEN** the session runs as `auro_registry` or `auro_authorizer` and truncates `jobs.job`, `auth.session` or `registry.group_member`
- **THEN** each statement fails with permission denied

#### Scenario: the Authorizer role reads the registry

- **WHEN** the session runs as `auro_authorizer` and updates a row of `registry.rule`
- **THEN** the update fails with permission denied

#### Scenario: the Authorizer role and the other schemas

- **WHEN** the session runs as `auro_authorizer` and selects from `connect.source`, `jobs.job`, `auth.session`, `evidence.pack`, `approvals.approver` or `approvals.notification`
- **THEN** each select fails with permission denied

#### Scenario: the Authorizer consumes a token

- **WHEN** the session runs as `auro_authorizer` and selects a row of `approvals.approval` and `approvals.token`, then updates `used_at` and `used_by_decision_id` on the token
- **THEN** all three statements succeed

#### Scenario: the Authorizer cannot touch other token columns

- **WHEN** the session runs as `auro_authorizer` and updates `expires_at` on a row of `approvals.token`, or inserts a row into `approvals.token`
- **THEN** each statement fails with permission denied

#### Scenario: the Authorizer opens an approval

- **WHEN** the session runs as `auro_authorizer` and inserts a row into `approvals.approval` for the seed's intake agent, then a row into `approvals.approver` for that approval and Jordan Blake, selecting his id from `registry.principal`
- **THEN** both inserts succeed

#### Scenario: the Authorizer cannot change an approval it opened

- **WHEN** the session runs as `auro_authorizer` and updates `status` on a row of `approvals.approval`, deletes from `approvals.approval` or `approvals.approver`, or inserts a row into `approvals.notification`
- **THEN** each statement fails with permission denied

#### Scenario: a later table inherits the grants

- **WHEN** `auro_migrate` creates a new table in `connect` after the migrations
- **THEN** `auro_registry` can select from it and `auro_authorizer` cannot, and `auro_registry` cannot delete from it

#### Scenario: the Authorizer writes a decision

- **WHEN** the session runs as `auro_authorizer` and inserts a row into `decisions.decision` with `seq` taken from `decisions.decision_seq`
- **THEN** the insert succeeds

