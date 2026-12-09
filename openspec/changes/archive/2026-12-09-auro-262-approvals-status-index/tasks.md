# Tasks: AURO-262 index the approvals list's scan by status

Direct commits on `AURO-262/kishon/ApprovalsStatusIndex`, then the final PR into `develop`. The change is one migration and a doc line, so it has no sub PRs. Kishon builds it, and the tech lead approves the final PR.

## 0. Before code

- [x] 0.1 `/tests-from-plan`, run by the plan's reviewer once the plan merges into the feature branch. Done when `scripts/check-locked-tests.sh auro-262-approvals-status-index` passes on the feature branch

## 1. The index

- [x] 1.1 The migration in design.md's Interfaces, and `index (requested_at desc, id desc) where status = 'pending'` under `approvals.approval` in `docs/data-model.md`. Check: `make db-reset`, and the scenarios "the index" and "rows unchanged" pass
- [x] 1.2 On a large table, as the first scenario of "Pending reads use the index on a large table" sets it up, run `EXPLAIN (ANALYZE, BUFFERS)` three times each, without the index and then with it, for `ListApprovals` on the Pending, Decided and All tabs (first page and a second page), `CountPending`, `ExpireDue`, `MissingCards`, `DueCards`, `DueUpdates`, `WaitingApproval`, `LiveApproval`, `FittingApprovals` and `UseToken`. Then, with the index, `PREPARE` `ListApprovals` as pgx sends it, `EXECUTE` it five times for the Decided and All tabs (three Decided, two All), then `EXPLAIN EXECUTE` it for the Pending tab, and record that plan and `pg_prepared_statements`' generic and custom plan counts. Write each plan's shape and median time in `deviations.md`. Stop and amend on any of design.md's stop lines. Check: the plan-shape scenarios pass
- [x] 1.3 Time `approvals.Open` and `Decide`, 1,000 of each on a large table, without the index and then with it, and write both medians in `deviations.md`. Stop and amend if either median is more than 10% slower with the index, as design.md's stop lines say
- [x] 1.4 Check: `make check` is green, and the locked suites for AURO-28, AURO-30, AURO-162, AURO-163 and AURO-238 still pass

## 2. Close

- [x] 2.1 The locked tests pass on CI
- [x] 2.2 `/self-review`. Done when its findings are fixed or logged in `deviations.md`
- [ ] 2.3 `make migration-renumber`, then the final PR into `develop` archives the change, with the data-model delta synced into `openspec/specs/`. Done when the tech lead has squash-merged it
