# Design: AURO-262 index the approvals list's scan by status

## Context

`approvals.approval` has its primary key and nothing else (`20261103143205_approvals.sql`). `ListApprovals` filters on `a.status = ANY(@statuses::text[])`, pages by `(a.requested_at, a.id) < (@after_at, @after_id)`, and orders by `a.requested_at DESC, a.id DESC` with `LIMIT @row_limit`. The Pending tab sends `{pending}`, Decided sends the other four statuses, and All sends all five.

Without an index, every page is a sequential scan of the whole table, then a top-N sort. Decided approvals stay forever, so the scan grows while the Pending tab's rows stay few. AURO-238's task 2.3 put most of the list's 5 ms at 200,000 rows in `approvals.approver` down to this scan.

## Interfaces

No TypeSpec, `.proto`, Go or query change. The interface that changes is the schema.

### Schema: a new migration

```sql
-- +goose Up
-- AURO-262: the Pending tab walks this from its newest approval and stops at
-- the page's limit. CountPending, ExpireDue and the notifier's pending reads
-- use it too. Decided and All send other statuses, so they still scan and
-- sort (design.md, non-goals).
CREATE INDEX approval_pending_requested ON approvals.approval (requested_at DESC, id DESC) WHERE status = 'pending';

-- +goose Down
DROP INDEX approvals.approval_pending_requested;
```

The name follows `token_live` and `model_approval_current`: the table, then what it's for. `docs/data-model.md`'s `approvals.approval` gains `index (requested_at desc, id desc) where status = 'pending'`, as `approvals.requester_notice` and `jobs.job` list theirs.

## Decisions

### 1. The ticket's index only

`(requested_at DESC, id DESC) WHERE status = 'pending'` matches the Pending tab's filter, order and keyset, so the planner can walk the index and stop at `LIMIT` with no sort. `CountPending`, `ExpireDue`, `MissingCards`, `DueCards` and `WaitingApproval` all ask for `status = 'pending'`, so the planner can use it for them too.

The Decided and All tabs aren't helped. They send statuses the index doesn't hold, so they still scan and sort. A second index on `(requested_at DESC, id DESC)` would let them walk in order. Kishon chose on 8 Dec to keep to the ticket and measure those two tabs (task 1.2), rather than add a second index to every write before it's shown to be needed.

### 2. A plain `CREATE INDEX`, in a transaction

Every migration so far runs in goose's transaction. `CREATE INDEX CONCURRENTLY` can't, so it would need `-- +goose NO TRANSACTION`, and a failed build leaves an invalid index that has to be dropped by hand before the migration is run again. A plain build holds a `SHARE` lock on `approvals.approval` while it runs. That blocks the Authorizer's `InsertApproval` and the registry's status updates, but not reads, and at a client's table size it lasts milliseconds. Kishon chose the plain build on 8 Dec.

### 3. Partial, not full

The plan first chose a full index on `(status, requested_at DESC, id DESC)`. It doesn't do what the Pending tab needs. `ListApprovals` filters with `status = ANY(@statuses)`, and Postgres skips an index's leading column for the order only when the query pins it with an equality like `status = 'pending'`. `= ANY` with one value doesn't pin it. So on Postgres 16.15 with 200,000 approvals, 200 of them pending, the Pending first page planned as a Bitmap Index Scan under a Sort. The tech lead found this in review (#563), and Kishon reproduced it on 8 Dec. Both runs used the review's simplified `approvals.approval` and only `ListApprovals`' filter, order and limit, without its joins or `approvals.approver`. Task 1.2 checks the real query.

The partial index has no status column to pin. In the same simplified run, the Pending first and second pages planned as an Index Only Scan on it with no Sort, and `CountPending` as a Bitmap Index Scan on it. Its predicate is implied by `status = ANY('{pending}')` once the planner sees the value, by `status = 'pending'` in the other pending reads, and never by `status = 'approved'`. So `LiveApproval`, `FittingApprovals`, `UseToken` and `DueUpdates` can't read it, and keep their plans by construction. It's also a fraction of a full index's size, since few approvals are pending at once.

The other way out, a Pending-only query with `status = 'pending'` and a full index, would change the query and Go, which this plan rules out. Kishon chose the partial index on 8 Dec.

## Data changes

One index. No column, row or grant changes, so there's no backfill. The build reads every row once at migration time. Rollback is the migration's down, which drops the index and leaves every row as it was.

## Test strategy

- **Locked** (this change's data-model delta): the index exists with its columns, order and predicate, the migration changes no row, and with 200,000 approvals analysed, the Pending list and `CountPending` read through the index. The Authorizer's retry reads still reach the approval by its primary key, and its held-call read doesn't scan. The tests load the migrations and the Northwind seed into `dbtest`'s Postgres 16.15, the stack's version, then add generated approvals for the seed's intake agent, as AURO-238's check did. "I'm not sure about" asks whether plan-shape scenarios belong in a locked test.
- **Unit tests** (the implementer's): none new. No Go changes.
- **Existing locked suites** still pass, which shows the list's results and order are unchanged: AURO-162's tabs, AURO-238's `canDecide`, AURO-28's and AURO-30's approvals, and AURO-163's notices.
- **Measurement** (task 1.2), written into `deviations.md`: `EXPLAIN (ANALYZE, BUFFERS)` before and after the index, for each tab, `CountPending`, `ExpireDue`, `MissingCards`, `DueCards`, `DueUpdates` and the Authorizer's four reads, plus the Pending tab's `ListApprovals` as a prepared statement after five Decided or All runs. Task 1.3 times the writes.
- **No walkthrough.** Nothing a person sees changes.

## Non-functional requirements

- **Performance, the Pending tab:** at 200,000 approvals with 200 pending, analysed, a first page of 50 reads `approval_pending_requested` with an Index Scan or Index Only Scan, with no sequential scan on `approvals.approval` and no sort node. The same holds when pgx runs it as a cached prepared statement after five Decided or All runs on the same connection. Its time goes in `deviations.md`, against AURO-238's 5 ms.
- **Performance, Decided and All:** no slower than before the index: the median of three runs with it is within the spread of the three runs without it. Their plans and times go in `deviations.md`.
- **Performance, the Authorizer:** `LiveApproval`, `FittingApprovals` and `UseToken` reach `approvals.approval` only through `approval_pkey`, as a retry names one approval. The pending-only index can't answer their `status = 'approved'`. `WaitingApproval` doesn't scan `approvals.approval`. An open's insert adds one index entry inside the pending-decision transaction. Task 1.3 times `Open` before and after: its median over 1,000 runs SHALL be no more than 10% slower.
- **Performance, status updates:** `Decide` and `ExpireDue` change `status`, which is now in an index's predicate, so those updates can't be HOT and write new entries in the table's other indexes. Task 1.3 times `Decide` before and after, with the same 10% bound.
- **Security:** N/A. No grant, role or path changes.
- **Privacy:** N/A. The index holds a status, a timestamp and an id, no content or personal information (ADR-022).
- **Accessibility:** N/A, as no UI changes.

## Rollout and rollback

The migration runs with the release's other migrations, before the new images start, as every migration does. No image needs the index to work, so the order doesn't matter: an old image reads the same columns and gets the faster plan. Rollback: run the migration's down. No image needs redeploying.

## Observability

There are no new log lines or metrics. `GET /api/v1/approvals` latency is already in the registry's request log, so the Pending tab's drop should show there once a deployment has enough approvals for the scan to matter. On a laptop's seed of a few rows, the planner may still pick a sequential scan, which is cheaper there.

## Risks

- **A generic plan skips the index.** pgx caches `ListApprovals` as a prepared statement (`cmd/registry/config.go:242`, pgxpool's defaults). After five runs Postgres may switch it to a generic plan, which can't see that `@statuses` is `{pending}`, so it can't prove the partial index's predicate and scans and sorts. It switches once the generic plan costs no more than the average of the custom plans so far. Decided and All plan as a scan and sort either way, so a connection that has served mostly those tabs is the likeliest to switch. On 8 Dec, on the review's simplified table without `ListApprovals`' joins, six runs with four Pending, one Decided and one All kept custom plans (0 generic, 7 custom). That's the easy order. Task 1.2 checks the hard one on the real query: five Decided or All runs, then Pending. A switch is a stop line.
- **Small tables keep scanning.** Below a few thousand rows, a sequential scan is cheaper and the planner will keep it. That's correct, and the locked plan-shape scenarios run at 200,000 rows for that reason.
- **A write lock at migration time.** It's held for as long as the build takes. At 200,000 rows that's still well under a second, but a deployment much larger than that would want `CONCURRENTLY` (decision 2).
- **Clashes.** None found. No plan in flight adds a migration on `approvals.approval` or changes `ListApprovals`. AURO-148's plan (`OneApproval-Plan`) considered and rejected a unique partial index on waiting approvals, which this index doesn't replace or block.

## Stop and amend, specific to this plan

- With 200,000 approvals analysed, the Pending tab's `ListApprovals` doesn't use `approval_pending_requested`, or still sorts.
- As a prepared statement after five Decided or All runs on the same connection, the Pending tab's `ListApprovals` uses a generic plan that doesn't read `approval_pending_requested`. The way out is then a Pending-only query, which is a query and Go change.
- `LiveApproval`, `FittingApprovals` or `UseToken` reaches `approvals.approval` other than through `approval_pkey`, or `WaitingApproval` scans `approvals.approval`.
- `Open` or `Decide`'s median over 1,000 runs is more than 10% slower with the index than without it (task 1.3).
- The Decided or All tab's median over three runs is slower with the index than without it, by more than the spread of the three runs without it.
- The index can't be built in goose's transaction, so the migration would need `NO TRANSACTION`.

## I'm not sure about

Kishon picked these on 8 Dec from the prompts plan-draft offered.

- **Whether the test data is realistic.** The checks use 200,000 approvals, almost all decided, with 200 pending. The planner's choice depends on that mix and on how the decided rows split between approved, denied and expired. A client's real mix isn't known yet, so the plan shape could differ in production even if it holds here.
- **Whether a locked test should assert on a query plan.** `EXPLAIN` output can change between planner versions. `dbtest` pins Postgres 16.15 by digest, so the plan should be stable there, but a Postgres upgrade could break a locked test with no change in behaviour. The alternative is to lock only the index's existence and shape, and record the plans in `deviations.md`. The reviewer decides this when writing the tests.
- **The cost to writes.** One more index on every insert, and status updates that can no longer be HOT. Task 1.3 measures `Open` and `Decide` against a 10% bound on the median, but it's not clear that 10% is the right line for the Authorizer's request path, or that 1,000 runs on a laptop's Docker separate it from noise.
