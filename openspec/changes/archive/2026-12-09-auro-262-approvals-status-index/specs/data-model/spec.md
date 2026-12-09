## ADDED Requirements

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
