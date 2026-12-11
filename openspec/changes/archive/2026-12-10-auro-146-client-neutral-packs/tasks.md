# Tasks: AURO-146 client-neutral packs

Feature branch `AURO-146/sabesan/ClientNeutralPacks`. About 500 changed lines with the upgrade scripts, outside the regenerated evidence PDF; the rule files move by rename. So direct commits and one final PR into `develop`. The packs and the seed land together, because the loader's unit test compares them row for row. If it runs over 600, the upgrade scripts and their test become a sub PR of their own.

## 0. Before code

- [x] 0.1 Link AURO-21 to AURO-146 in Plane, and note there that this plan closes it
- [x] 0.2 Agree with Thahsan where the amended "a route sees the requested model" is locked: under this change, in its first `/tests-from-plan` run; AURO-74's old subtest and AURO-67's `seed_test.go:37-39` stay red and are logged in `deviations.md`
- [x] 0.3 Tell Kishon that AURO-149's quoted reason "…in the Privacy Act starter" becomes "…in northwind-access"
- [x] 0.4 Thahsan writes and locks the acceptance tests (`/tests-from-plan`)
- [x] 0.5 Create the follow-up ticket for AURO-146 point 4, whether the starter's personal-information and purpose rules cover tool calls, and link it from AURO-146

## 1. The repos

- [x] 1.1 `git mv` the three rules from `packs/rules/` to `demo/northwind/policy/rules/`, and `pii-stays-in-canada` the other way
- [x] 1.2 `privacy-act-starter` drops its two gates; `approved-models` swaps `pii-to-approved-model` for `pii-stays-in-canada` after `model-approval`; both go to `0.2.0`. `northwind-access` drops `pii-stays-in-canada`, adds the three at 11–13 and goes to `0.2.0`; `defaults.yaml` pins `0.2.0`
- [x] 1.3 `packs/README.md`: what a default may name, that a default with no `@approvers` can never hold a gate, and the table's rows
- [x] 1.4 The client-neutral unit test in `internal/policy/packs_test.go`, and the counts in `packs_test.go` and `scope_test.go`
- [x] 1.5 The three case-tool grants name `search-cases` and `update-case`, in a `when` clause, as design.md shows. Check: a unit test that `policy.Build` parses all three
- [x] 1.6 The no-route unit tests (`cedar-evaluator`, "a client with no route" and "a client with no route sends personal information abroad")

## 2. The seed

- [x] 2.1 `seed.sql`: origins, the four rules' `policy_rule` rows and positions, versions, the grants' `condition` and `content_hash`, `policy_rule` rows, and the approvals and decisions that name the moved rules, with their reasons
- [x] 2.2 `internal/registry/ruleset_test.go` and `reader_test.go` counts, positions and the residency rule's policy; `internal/db/db_test.go` passes unchanged
- [x] 2.3 `demo/northwind/upgrade-0.2.0.sql` and `downgrade-0.1.0.sql`, with their unit test in `internal/db`. Each records its own `applied` row, which `LatestApply` then returns, and points the changed rows' `last_apply_id` at it. Check: the old seed upgraded equals the new seed on `registry.rule`, `registry.policy` and `registry.policy_rule`, apart from `last_apply_id`; logged decisions and approvals are unchanged; a second run refuses
- [x] 2.4 `make db-reset`, then `authorizer -cases demo/northwind/cases.yaml`: every case passes, none changed

## 3. Docs and evidence

- [x] 3.1 `cmd/registry/README.md`'s approval SQL, and `python/intake-agent/tests/fixtures/05-update-pending.http`'s reason
- [x] 3.2 Retitle `demo/northwind/evidence-pack.py`'s pack and regenerate the evidence PDF under `evidence/northwind/`

## 4. Close

- [x] 4.1 `make check`, the locked tests for this change, and `/self-review`; log AURO-74's `scope_test.go` subtest and AURO-67's `seed_test.go:37-39` in `deviations.md`
- [x] 4.2 Final PR into `develop`, which archives the change
- [ ] 4.3 A note in AURO-4's `tasks.md`, on its branch: points 2 to 4 as this change leaves them
- [ ] 4.4 After the deploy: run `upgrade-0.2.0.sql` on DAE, then UAT, and check the snapshot log names the three policies at `0.2.0` with 4, 2 and 13 rules, and the upgrade's new `apply_id`
