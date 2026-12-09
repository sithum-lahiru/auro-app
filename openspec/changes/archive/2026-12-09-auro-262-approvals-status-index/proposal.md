Tier: T2

# AURO-262: index the approvals list's scan by status

Plane: AURO-262, "Approvals: index the list's scan by status", a follow-up from AURO-238 (#549). Author: Kishon (`kishon`). Reviewer: the tech lead (`mthahzan`), who also writes the locked tests (ADR-008).

## Problem

`ListApprovals` reads `approvals.approval` with a sequential scan, filtered by `status = ANY(@statuses)`, then sorts by `requested_at DESC, id DESC` for its page. The table has only its primary key. AURO-238's `deviations.md` (task 2.3) measured the list at about 5 ms with 200,000 rows in `approvals.approver`, and most of that time was this scan, which the list did before AURO-238 too.

Who has it: everyone with the Approvals page open. The Pending tab asks for a page every 10 seconds (AURO-192), and so does the console's waiting tile through `CountPending`. Decided approvals are never deleted, so the scan grows with every approval a client has ever had, while the Pending tab shows only a few.

Why now: AURO-238 left it as a measured follow-up. The fix is one index, and it's cheapest to add while the table is small in every deployment.

Tier T2: it changes a schema, `approvals.approval`. Also, the new index can change the plan of `WaitingApproval`, which the Authorizer runs on the request path.

## What changes

- **One partial index,** `approval_pending_requested` on `approvals.approval (requested_at DESC, id DESC) WHERE status = 'pending'`, in a new migration. It's a plain `CREATE INDEX`, as every migration so far is.
- **The Pending tab reads it in order.** `ListApprovals` filters with `status = ANY(@statuses)`, which doesn't pin a status-led index's first column even with one value, so a `(status, ...)` index would still leave a sort. The partial index holds only pending approvals, already in the list's order, so Postgres walks it from the newest and stops at the page's `LIMIT`, with no sort (design.md, decision 3). `CountPending`, `ExpireDue` and the notifier's pending reads can use it too.
- **The Authorizer's retry reads can't change plan.** `LiveApproval`, `FittingApprovals` and `UseToken` read `status = 'approved'`, which a pending-only index can't answer, so they keep finding the approval through its token and primary key. `WaitingApproval`, which reads pending approvals and scans today, can move to the index. All four are checked before and after (task 1.2).
- **No query, Go, contract or seed change.** The queries stay as they are, and nothing generated changes.

## Non-goals

- **The Decided and All tabs.** They send four and five statuses, which a pending-only index can't answer, so they keep scanning and sorting as they do today. Their plans are measured and recorded (task 1.2), but not changed. An index on `(requested_at DESC, id DESC)` would serve them, and is a ticket of its own if the measurement asks for it.
- **`CREATE INDEX CONCURRENTLY`.** The table is small in every deployment, so the build's write lock lasts milliseconds (design.md, decision 2).
- **A Pending-only query.** `ListApprovals` with `status = 'pending'` would read a full status-led index in order too, but it's a query and Go change. The partial index needs neither (design.md, decision 3).
- **Deleting or archiving decided approvals.** That keeps the table small another way, and is a retention decision.
- **Other tables' indexes.** `approvals.approver` is already probed by its primary key (AURO-238).

## Blast radius

- **Schema:** one migration in `internal/db/migrations/`, adding `approval_pending_requested`. No column, constraint, grant or data changes. `docs/data-model.md` lists the index under `approvals.approval`.
- **Queries that read `approvals.approval` by status:** in the registry, `ListApprovals`, `CountPending`, `ExpireDue`, and the notifier's `MissingCards`, `DueCards` and `DueUpdates`. In the Authorizer, on the request path, `WaitingApproval`, `LiveApproval`, `FittingApprovals` and `UseToken` (`retries.go`). Those that read pending approvals may change plan. `DueUpdates`, `LiveApproval`, `FittingApprovals` and `UseToken` read decided statuses only, so they can't use the index, and are measured to show it. All are in `internal/approvals/queries.sql`, and their text doesn't change.
- **Writes:** each insert into `approvals.approval` (the Authorizer's `Open`) adds a pending row's index entry. Each status update (`Decide`, `ExpireDue`) moves a row out of the index's predicate, so it can't be a HOT update, because an index's predicate column changes.
- **Go, contract, seed, console, Teams bot:** none.
- **Endpoints, jobs and flags:** none new. `GET /api/v1/approvals` and the console's summary answer the same, faster.
