# data-model Specification

## Purpose
What the platform database guarantees (AURO-67, ADR-004, ADR-009, ADR-022): eight schemas owned by `auro_migrate`, built by the bootstrap and goose migrations; each service role holding exactly the grants AURO-67's contract set, and the Authorizer writing only observed principals; a decision log that is append-only, partitioned by month and referenced by no foreign key; and a Northwind seed that loads on any empty migrated database, on any date.

## Requirements

### Requirement: Schemas, roles and ownership

The bootstrap SHALL create the roles `auro_migrate`, `auro_registry` and `auro_authorizer` as `NOLOGIN` and the `goose` schema, and the migrations SHALL create the eight schemas `vocab`, `registry`, `decisions`, `approvals`, `connect`, `jobs`, `auth` and `evidence`, with `auro_migrate` the owner of every schema and table, as `contract.sql` in this change writes them.

#### Scenario: fresh database

- **WHEN** `dbtest.New` bootstraps and migrates an empty Postgres 16 database
- **THEN** the eight schemas exist, the three roles exist with `rolcanlogin = false`, and every table in those schemas is owned by `auro_migrate`

#### Scenario: the bootstrap runs twice

- **WHEN** `db.Bootstrap` runs a second time on the same database
- **THEN** it succeeds and changes nothing

#### Scenario: every table in the contract exists

- **WHEN** `information_schema.columns` is read for the eight schemas
- **THEN** every table and column in `contract.sql` exists with that type and nullability, and nothing else does, apart from the partitions of `decisions.decision`

#### Scenario: migrations reverse

- **WHEN** every migration is applied and then `db.MigrateDownTo` runs with version 0
- **THEN** none of the eight schemas or the nine enum types exist, and the three roles and the `goose` schema remain

#### Scenario: migrations run again after reversing

- **WHEN** `db.Migrate` runs after `db.MigrateDownTo` with version 0
- **THEN** it succeeds and the eight schemas exist

### Requirement: Closed vocabulary

The nine enum types in `vocab` SHALL hold exactly the values in `contract.sql`, and columns of the closed vocabulary SHALL use them.

#### Scenario: a value outside the vocabulary

- **WHEN** a row is inserted into `registry.principal` with `type = 'robot'`
- **THEN** the insert fails with an invalid enum value error

#### Scenario: the values are the contract's

- **WHEN** `pg_enum` is read for each `vocab` type
- **THEN** the values and their order match `contract.sql` exactly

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

### Requirement: Observed rows only, for the Authorizer

`auro_authorizer` SHALL be able to insert rows into `registry.principal` and `registry.principal_identity` only when `source = 'observed'`, and both service roles SHALL keep seeing every row of those two tables.

#### Scenario: the Authorizer still reads every principal

- **WHEN** `auro_registry` has inserted one declared and one observed principal, and the session runs as `auro_authorizer` and selects from `registry.principal`
- **THEN** both rows are returned

#### Scenario: the registry role is unrestricted

- **WHEN** the session runs as `auro_registry` and inserts a declared principal, updates its `display_name`, and selects it back
- **THEN** all three statements succeed

#### Scenario: an observed principal

- **WHEN** the session runs as `auro_authorizer` and inserts a principal with `source = 'observed'` and `key` null, then an identity for it with `source = 'observed'`
- **THEN** both inserts succeed

#### Scenario: a declared principal

- **WHEN** the session runs as `auro_authorizer` and inserts a principal with `source = 'declared'`
- **THEN** the insert fails with a row-level security violation

#### Scenario: an observed principal with a key

- **WHEN** the session runs as `auro_authorizer` and inserts a principal with `source = 'observed'` and a `key`
- **THEN** the insert fails with a row-level security violation

#### Scenario: an identity on a declared principal

- **WHEN** the session runs as `auro_authorizer` and inserts an identity with `source = 'observed'` for a principal with `source = 'declared'`
- **THEN** the insert fails with a row-level security violation

#### Scenario: no updates

- **WHEN** the session runs as `auro_authorizer` and updates `display_name` on a row of `registry.principal`
- **THEN** the update fails with permission denied

### Requirement: The decision log is append-only and partitioned

`decisions.decision` SHALL be partitioned by range on `at` by month with a default partition, SHALL refuse every `UPDATE` and `DELETE` regardless of role, and SHALL number rows from one sequence.

#### Scenario: no rewrites

- **WHEN** `auro_registry` or `auro_authorizer` updates or deletes a row of `decisions.decision`
- **THEN** the statement fails with permission denied, and the row is unchanged

#### Scenario: the trigger stops the owner

- **WHEN** `auro_migrate` updates or deletes a row of `decisions.decision`, or truncates `decisions.decision`
- **THEN** the statement fails with SQLSTATE `23001` from the trigger, and the row is unchanged

#### Scenario: the trigger holds on a partition

- **WHEN** `auro_migrate` updates a row of `decisions.decision_2026_11` directly
- **THEN** the statement fails with SQLSTATE `23001` from the trigger

#### Scenario: rows land in their month

- **WHEN** a row with `at = '2026-11-15T10:00:00Z'` and one with `at = '2027-01-02T00:00:00Z'` are inserted
- **THEN** the first is in `decisions.decision_2026_11` and the second in `decisions.decision_2027_01`

#### Scenario: a month with no partition

- **WHEN** a row with `at = '2099-06-01T00:00:00Z'` is inserted
- **THEN** it lands in `decisions.decision_default` and the insert succeeds

#### Scenario: one order across partitions

- **WHEN** three rows are inserted in sequence into different months
- **THEN** their `seq` values strictly increase in insertion order

#### Scenario: a partition can be dropped

- **WHEN** `auro_migrate` drops `decisions.decision_2026_11`
- **THEN** the statement succeeds and rows in other partitions are untouched

#### Scenario: the registry role adds partitions through the function

- **WHEN** the session runs as `auro_registry` and calls `decisions.ensure_partitions(3)`
- **THEN** a partition exists for the current month and each of the next three, and calling it again returns `exists` for all four and changes nothing

#### Scenario: migrating starts with the current month

- **WHEN** the migrations have run
- **THEN** a partition exists for the current month and each of the next three, whatever the date

#### Scenario: a month with rows in the default partition

- **WHEN** a row dated five months ahead sits in `decisions.decision_default` and the session runs as `auro_registry` and calls `decisions.ensure_partitions(6)`
- **THEN** that month is returned as `blocked`, the months either side are returned as `created` or `exists`, and the row is unchanged

#### Scenario: a table holding a month's name

- **WHEN** `auro_migrate` has detached the next month's partition from `decisions.decision`, and the session runs as `auro_registry` and calls `decisions.ensure_partitions(3)`
- **THEN** that month is returned as `blocked`, not `exists`

#### Scenario: a partition added by the function behaves like the others

- **WHEN** `ensure_partitions` has added a month and `auro_migrate` updates a row in it
- **THEN** the statement fails with SQLSTATE `23001` from the trigger, and an insert with an unknown `actor_id` fails on the foreign key

#### Scenario: only the registry role runs the function

- **WHEN** the session runs as `auro_authorizer` and calls `decisions.ensure_partitions(3)`
- **THEN** the call fails with permission denied

#### Scenario: the function refuses an unreasonable range

- **WHEN** the session runs as `auro_registry` and calls `decisions.ensure_partitions(25)`
- **THEN** the call fails and no partition is created

#### Scenario: the function's search path is fixed

- **WHEN** `pg_proc.proconfig` is read for `decisions.ensure_partitions`
- **THEN** it sets `search_path` to `pg_catalog, pg_temp`

#### Scenario: the registry role cannot add a partition directly

- **WHEN** the session runs as `auro_registry` and runs `CREATE TABLE ... PARTITION OF decisions.decision` for a new month
- **THEN** the statement fails, because the role does not own the parent

### Requirement: Nothing references the decision log by foreign key

Columns that hold a decision's id SHALL be plain `uuid` with no constraint.

#### Scenario: an approval before its decision exists

- **WHEN** a row is inserted into `approvals.approval` with a `pending_decision_id` that matches no decision
- **THEN** the insert succeeds

#### Scenario: no foreign key targets the log

- **WHEN** `pg_constraint` is read for foreign keys whose referenced table is `decisions.decision`
- **THEN** there are none

### Requirement: One current approval per model, one live token per approval

`registry.model_approval` SHALL allow one row with `effective_to` null per resource, and `approvals.token` SHALL allow one row with `used_at` null per approval, both enforced by partial unique indexes.

#### Scenario: a second current model approval

- **WHEN** a second `registry.model_approval` row with `effective_to` null is inserted for the same `resource_id`
- **THEN** the insert fails on the partial unique index

#### Scenario: a second unused token

- **WHEN** a second `approvals.token` row with `used_at` null is inserted for the same `approval_id`
- **THEN** the insert fails on the partial unique index

#### Scenario: a used token is frozen

- **WHEN** a token has `used_at` set, and `auro_authorizer` or `auro_registry` sets `used_at` to null
- **THEN** the statement fails with SQLSTATE `23001` from the trigger, and the row is unchanged

#### Scenario: a token after the first is used

- **WHEN** the first token's `used_at` is set and a second token is inserted for the same approval
- **THEN** the insert succeeds

### Requirement: Cleanup can delete a job

`jobs.job` rows SHALL be deletable whatever points at them, leaving history in place.

#### Scenario: a job a sync run and a pack point at

- **WHEN** a job is referenced by a `connect.sync_run` and an `evidence.pack`, and the session runs as `auro_registry` and deletes it
- **THEN** the delete succeeds and both rows remain with `job_id` null

### Requirement: Group membership is held per source

`registry.group_member` SHALL hold one row per group, principal, source and issuer, so that apply and sign-in each replace only their own rows.

#### Scenario: declared and observed in one group

- **WHEN** a `declared` and an `observed` row are inserted for the same group and principal
- **THEN** both rows exist

#### Scenario: replacing observed rows leaves declared ones

- **WHEN** the session runs as `auro_registry` and deletes the principal's rows with `source = 'observed'` and one `issuer`
- **THEN** the `declared` row and the rows of other issuers remain

### Requirement: Identities and interactions are unique on their natural keys

`registry.principal_identity` SHALL be unique on `(issuer, subject)`, and `connect.interaction` SHALL be unique on `(vendor, account_ref, thread_ref, message_ref)`, so a record read twice is one row.

#### Scenario: one identity per issuer and subject

- **WHEN** two `registry.principal_identity` rows with the same `issuer` and `subject` are inserted
- **THEN** the second fails on the unique constraint

#### Scenario: an interaction read twice

- **WHEN** an upsert on `connect.interaction` runs twice with the same `vendor`, `account_ref`, `thread_ref` and `message_ref`
- **THEN** one row exists and both statements return the same `id`

### Requirement: Conventions hold across every table

Every time column SHALL be `timestamptz`, every lifecycle status SHALL be text with a check constraint, and a declared principal or resource SHALL carry a `key`.

#### Scenario: time columns

- **WHEN** `information_schema.columns` is read for the eight schemas
- **THEN** no column has type `timestamp without time zone`

#### Scenario: lifecycle statuses are checked text

- **WHEN** a row of `registry.rule` is inserted with `status = 'draft'`
- **THEN** the insert fails on the check constraint

#### Scenario: declared rows carry a key, observed rows need none

- **WHEN** a principal is inserted with `source = 'declared'` and `key` null
- **THEN** the insert fails on the check constraint, and the same insert with `source = 'observed'` succeeds

### Requirement: A seeded laptop

`make db-reset` SHALL rebuild the local database from the bootstrap, the migrations and the Northwind seed, and the seed SHALL load on any empty migrated database, on any date. Its scenarios are unit tests, not locked tests, so AURO-67's locked copy of "the seed loads", which wants every rule and policy `auro_default`, is out of date.

#### Scenario: the seed loads

- **WHEN** `dbtest.New` and then `Seed` run on an empty database
- **THEN** the seed applies without error, every row in `registry.principal`, `principal_identity`, `group`, `group_member` and `resource` has `source = 'seeded'`, the `northwind-access` row in `registry.policy` and every `registry.rule` row in it have `origin = 'custom'`, every other row in `registry.rule` and `registry.policy` has `origin = 'auro_default'`, and `decisions.decision` holds at least one row for each `entry_point` and at least one with `result = 'pending'`

#### Scenario: seeded rows land in a real partition

- **WHEN** `Seed` has run
- **THEN** `decisions.decision_default` is empty

#### Scenario: the issuer varies by environment

- **WHEN** `ALTER DATABASE` sets `auro.seed_issuer` to `https://auth.example.test/realms/auro` and `Seed` then runs
- **THEN** every row in `registry.principal_identity` with `kind = 'oidc'` has that issuer

### Requirement: One requester notice per approval, read only by the registry

`approvals.requester_notice` SHALL allow one row per approval, SHALL take the `approvals` schema's default grants, and SHALL NOT be readable by `auro_authorizer`.

Scenarios are locked.

#### Scenario: a second notice

- **WHEN** a second `requester_notice` row is inserted for an approval that has one
- **THEN** the insert fails on the unique constraint

#### Scenario: the grants

- **WHEN** the privileges on `approvals.requester_notice` are read
- **THEN** `auro_registry` holds exactly `SELECT`, `INSERT` and `UPDATE`, and `auro_authorizer` holds none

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

### Requirement: Pending approvals are indexed by age

`approvals.approval` SHALL have a non-unique partial index `approval_pending_requested` on `(requested_at DESC, id DESC)` `WHERE status = 'pending'`. Its migration SHALL change no row.

Scenarios are locked.

#### Scenario: the index

- **WHEN** the indexes of `approvals.approval` are read from `pg_index` and `pg_indexes`
- **THEN** `approval_pending_requested` exists, is valid, isn't unique, its columns are `requested_at DESC` and `id DESC`, in that order, and its predicate is `status = 'pending'`

#### Scenario: rows unchanged

- **GIVEN** a database migrated to the version before this change, with the Northwind seed loaded
- **WHEN** this change's migration runs, up and then down
- **THEN** every row of `approvals.approval` is the same as before, and after the down `approval_pending_requested` no longer exists

### Requirement: Pending reads use the index on a large table

With enough approvals that a scan costs more, the Pending list and `CountPending` SHALL read `approvals.approval` through `approval_pending_requested`. The Authorizer's reads SHALL NOT scan `approvals.approval`.

Scenarios are locked. Each one after the first uses the same large table as the first.

#### Scenario: the Pending list reads the index

- **GIVEN** the migrations and the Northwind seed loaded into `dbtest`'s Postgres, plus 200,000 approvals for the seed's intake agent, each with one `approvals.approver` row for Jordan Blake, with `requested_at` spread over the past year, 200 of them `pending` with `expires_at` in the future and the rest split evenly between `approved`, `denied` and `expired`, then `ANALYZE` on `approvals.approval` and `approvals.approver`
- **WHEN** `EXPLAIN (FORMAT JSON)` is run on `ListApprovals` with `statuses` `{pending}`, `paged` false and `row_limit` 50
- **THEN** the plan reads `approvals.approval` with an Index Scan or Index Only Scan on `approval_pending_requested`, holds no Seq Scan on `approvals.approval`, and holds no Sort node

#### Scenario: the next Pending page reads the index

- **GIVEN** the large table
- **WHEN** `EXPLAIN (FORMAT JSON)` is run on `ListApprovals` with `statuses` `{pending}`, `paged` true, the 50th pending approval's `requested_at` and `id` as the after values, and `row_limit` 50
- **THEN** the plan reads `approvals.approval` with an Index Scan or Index Only Scan on `approval_pending_requested`, and holds no Seq Scan on `approvals.approval` and no Sort node

#### Scenario: the waiting count reads the index

- **GIVEN** the large table
- **WHEN** `EXPLAIN (FORMAT JSON)` is run on `CountPending`
- **THEN** the plan reads `approvals.approval` through `approval_pending_requested`, by an Index Scan, Index Only Scan or Bitmap Index Scan, and holds no Seq Scan on `approvals.approval`

#### Scenario: a retry still finds its approval by token

- **GIVEN** the large table, plus one approved approval with a live token for the seed's intake agent calling `case-system.update-case`
- **WHEN** `EXPLAIN (FORMAT JSON)` is run on `LiveApproval` and on `FittingApprovals` for that binding
- **THEN** each plan reaches `approvals.approval` only through `approval_pkey`, and neither holds a Seq Scan on `approvals.approval`

#### Scenario: a held call finds the approval still waiting without a scan

- **GIVEN** the large table
- **WHEN** `EXPLAIN (FORMAT JSON)` is run on `WaitingApproval` for the seed's intake agent calling `case-system.update-case`
- **THEN** the plan holds no Seq Scan on `approvals.approval`
