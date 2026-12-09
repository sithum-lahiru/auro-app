# Deviations: AURO-262 index the approvals list's scan by status

## Task 1.2: the plans, before and after

- **None, the record the task asks for.** Measured on 8 Dec in a dbtest database on Postgres 16.15, on the large table the locked tests build: the seed, plus 200,000 approvals for the intake agent, 200 of them pending, plus the retry scenario's approved approval with a live token, then `ANALYZE`. A throwaway test, never committed, reused the locked harness to read each query from `queries.sql`, ran `EXPLAIN (ANALYZE, BUFFERS)` three times as the role that runs it, each in a transaction that was rolled back, then dropped the index, analysed, and did the same. Times are the median of three, in ms, and the range for the Decided and All tabs, whose stop line reads it.

| Query | Without the index | With it |
| --- | --- | --- |
| `ListApprovals`, Pending, page 1 | Seq Scan, Sort: 15.07 | Index Scan on `approval_pending_requested`, no Sort: 0.55 |
| `ListApprovals`, Pending, page 2 | Seq Scan, Sort: 14.96 | Index Scan on the index, no Sort: 0.53 |
| `ListApprovals`, Decided, page 1 | Seq Scan, Sort: 53.32 (52.25 to 54.90) | Unchanged: 52.75 |
| `ListApprovals`, Decided, page 2 | Seq Scan, Sort: 62.80 (52.69 to 64.79) | Unchanged: 52.89 |
| `ListApprovals`, All, page 1 | Seq Scan, Sort: 134.27 (131.48 to 142.12) | Unchanged: 129.38 |
| `ListApprovals`, All, page 2 | Seq Scan, Sort: 133.36 (133.03 to 133.98) | Unchanged: 133.63 |
| `CountPending` | Seq Scan: 12.57 | Index Only Scan on the index: 0.08 |
| `ExpireDue` | Seq Scan: 19.23 | Index Scan on the index: 0.04 |
| `MissingCards` | Seq Scan, Sort: 13.02 | Index Scan on the index, Sort: 0.92 |
| `DueCards` | `approval_pkey`: 0.06 | Unchanged: 0.04 |
| `DueUpdates` | `approval_pkey`: 0.06 | Unchanged: 0.06 |
| `WaitingApproval` | Seq Scan, Sort: 13.44 | Index Scan on the index, no Sort: 0.02 |
| `LiveApproval` | `approval_pkey`: 0.03 | Unchanged: 0.02 |
| `FittingApprovals` | `approval_pkey`: 0.03 | Unchanged: 0.04 |
| `UseToken` | `approval_pkey`: 0.06 | Unchanged: 0.07 |

- Every stop line holds. The Decided and All medians with the index are inside the range without it, or below it. Two earlier runs that recorded medians only had All about 3% slower with the index, which this run's range covers. Their plans don't change, so it's noise.
- `DueCards` and `DueUpdates` start from `approvals.notification`, which the large table leaves empty, so they reach `approvals.approval` by its primary key either way. They read no pending-only index, as decision 3 says.
- The hard case: `PREPARE` of `ListApprovals` as the registry, three Decided and two All runs, then `EXPLAIN EXECUTE` for Pending, on one connection. It kept a custom plan, an Index Scan on the index, with 0 generic and 6 custom plans in `pg_prepared_statements`.

## Task 1.3: the cost to writes

- **Low, measured with the commit's flush taken out.** On the same large table, a throwaway test opened 1,000 approvals with `approvals.Open` as `auro_authorizer`, each in its own committed transaction, then had Jordan approve all 1,000 through `Service.Decide` as `auro_registry`. It did that without the index, then with it, then both again, and timed each call. With Docker Desktop's default `synchronous_commit`, every median was 11.2 ms, with or without the index, so the commit's wait for the disk hid the index's cost. The numbers below are a second run with `synchronous_commit = off` on the test database, which leaves the work each call does. Medians in ms:

| | Without, round 1 | With, round 1 | Without, round 2 | With, round 2 |
| --- | --- | --- | --- | --- |
| `Open` | 1.37 | 1.31 | 1.34 | 1.31 |
| `Decide` | 1.92 | 2.01 | 1.99 | 1.96 |

- Neither median is more than 10% slower with the index. The widest gap is `Decide` in round 1, about 5%, and round 2 goes the other way, so it's inside the noise between rounds. The stop line holds.

## Shape: one sub PR, not direct commits

- **Low.** `tasks.md` plans direct commits and a final PR with no sub PRs. With no sub PRs, the final PR counts everything since `develop`, and the plan and the locked tests already on the feature branch come to about 1,140 lines, over the cap of 600. So the migration, the doc line and tasks 1.2 and 1.3 go in one sub PR, `AURO-262/kishon/ApprovalsStatusIndex-Migration`, of 53 lines. The final PR then has no cap.

## Task 1.4: the full checks wait for the final PR

- **Low.** The sub PR ran the checks a migration-only change touches: `go mod tidy`, `gofmt`, `go vet`, `golangci-lint`, the migration order, the locked-test hashes and AURO-262's locked suite, all green. `make check`'s Docker-backed Go tests and the locked suites for AURO-28, AURO-30, AURO-163 and AURO-238 run before the final PR. AURO-162 has no locked suite under `tests/acceptance/`, as AURO-238 found.
- **Low, the result.** Run on 9 Dec on the feature branch, level with `develop`, one package at a time. `make check` is green. `internal/connect`'s `TestRuns` failed once when its Postgres container timed out on start-up, and passed when rerun alone. The locked Go suites of AURO-262, AURO-28, AURO-163 and AURO-238 pass. Three locked tests fail, and each already fails on `develop` for a reason outside this change:
  - AURO-30's `TestACallHeldAgainReusesTheApprovalStillWaiting/asked_again_before_anyone_answers` finds 2 approvals binding scene 4's request. AURO-158's seed row 1408 has the same binding and is approved, and the test counts every status. AURO-257 fixes it. The rest of AURO-30's suite passes.
  - AURO-163's Python `test_maya_is_approved` and `test_maya_is_denied` look for wording that AURO-186 (#434) changed, as AURO-193 and AURO-184 logged. The other nine pass.
  - None of them reads a query plan or the index, so with the index in place they behave as they did before it.
