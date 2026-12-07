# Tasks: AURO-238 canDecide and the approver group on ApprovalSummary

Two sub PRs into `AURO-238/kishon/CanDecide` (design.md, decision 6). Group 1, `-Contract`, merges first, and group 2, `-Registry`, is cut from the feature branch after it. Then the final PR into `develop`, which AURO-197 builds on. Kishon builds both groups, and the tech lead approves each sub PR.

## 0. Before code

- [x] 0.1 `/tests-from-plan`, run by the plan's reviewer once the plan merges into the feature branch. Done when `scripts/check-locked-tests.sh auro-238-can-decide` passes on the feature branch
- [x] 0.2 Comment on AURO-148 that both changes edit `Open` and `internal/approvals/queries.sql`, and that whoever lands on `develop` second reruns `make generate` and keeps `InsertApproval`'s `approver_group_id`. Comment on AURO-191, AURO-196 and AURO-197 that group 1 adds `canDecide` to the console's `ApprovalSummary` fixtures, including `ApprovalInboxSection.test.tsx`, `ApprovalTable.test.tsx` and `e2e/direct-loads.spec.ts`, which AURO-191 also changes. Claude drafts the text, and Kishon posts it. Done when each is linked from the plan PR

## 1. The contract and the column (`-Contract`)

- [x] 1.1 `api/typespec/console.tsp` exactly as design.md's Interfaces, then `make generate`. Check: `api/jsonschema/GroupRef.json` exists, and `ApprovalSummary.json` requires `canDecide`
- [x] 1.2 The migration in design.md's Interfaces, and `approver_group_id` in `docs/data-model.md`. Check: `make db-reset`, and the data-model scenarios "the column" and "rows from before" pass
- [x] 1.3 `InsertApproval` sets `approver_group_id` from `@group_key`, and `Open` passes `o.Approvers`. Check: "Open sets it", and AURO-30's opening scenarios unchanged
- [x] 1.4 `demo/northwind/seed.sql` sets `approver_group_id` to `finance-leads` on each seeded approval. Check: "the seed"
- [x] 1.5 `canDecide: false` in the console and Teams bot fixtures that build an `ApprovalSummary`, with no other change to them. Check: `make check` is green
- [x] 1.6 Done when the tech lead has merged the sub PR into the feature branch

## 2. The registry (`-Registry`)

- [x] 2.1 `ListApprovals` and `GetApproval` gain `approver_group_*` and `can_decide`, as design.md shows, then sqlc. Check: sqlc accepts both, and a `GetApproval` row still converts to a `ListApprovals` row
- [x] 2.2 `approvals.Viewer`, `registry.GroupRef`, `Summary.ApproverGroup` and `Summary.CanDecide`. `Reader.List` and `Reader.Get` take a `Viewer`, and `Decide`'s read-back passes `Viewer{d.By, now}`. Check: the unit tests for the mapping, the read-back, and a retired pool member through `Reader.List`
- [x] 2.3 `EXPLAIN ANALYZE` of `ListApprovals` on Postgres 16 with 200 pending approvals and 200,000 rows in `approvals.approver`, after `ANALYZE`. Write the plan's shape and timing in `deviations.md`. Stop and amend if it shows a sequential scan on `approvals.approver` or a nested loop over it. Check: "a page of 200" (unit test), and the plan's shape in design.md's non-functional requirements
- [x] 2.4 `ApprovalsList` and `DecisionsGet` build the viewer from the session and `s.now`, and fail closed with no session. `approvalSummary` maps `ApproverGroup` through `groupRef`, and `CanDecide`. Check: the console-api scenarios in this change's delta
- [x] 2.5 Check: `make check` is green, and the locked suites for AURO-28, AURO-30, AURO-132, AURO-161, AURO-162 and AURO-163 still pass. Done when the tech lead has merged the sub PR into the feature branch

## 3. Close

- [x] 3.1 The locked tests pass on CI
- [x] 3.2 `/self-review`. Done when its findings are fixed or logged in `deviations.md`
- [ ] 3.3 `make migration-renumber`, then the final PR into `develop` archives the change, with both deltas synced into `openspec/specs/`. Done when the tech lead has squash-merged it
- [ ] 3.4 Once `develop` with this change is on DAE, call `GET /api/v1/approvals` with Jordan Blake's session, then with Maya Chen's. Check: scene 4's approval has `canDecide` true for Jordan and false for Maya, and `approverGroup.key` `finance-leads` for both. Record the result on AURO-238
