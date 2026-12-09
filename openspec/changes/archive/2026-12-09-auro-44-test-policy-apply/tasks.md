# Tasks: AURO-44 `auro test-policy` and `auro apply`

Two stacked sub PRs into `AURO-44/kasun/TestPolicyAndApply`: `-TestPolicy`, then `-Apply` on top of it (design.md, decision 9). Then one final PR into `develop`. Task 0.3 is one small commit on the feature branch before the tests lock. Kasun builds it, and Thahsan reviews and writes the locked tests. The build starts once AURO-74's loader is on `develop`.

## 0. Before code

- [x] 0.1 Thahsan settles decision 1 (how apply reaches the registry) and decision 2 (AURO-224) in the plan review, and the plan PR writes his answers into design.md before it merges. Check: neither decision says "open". Done 3 Dec on #531: the CLI writes Postgres, and AURO-224 doesn't block apply
- [x] 0.2 Link AURO-22 to AURO-44 in Plane, and note on AURO-22 that it's planned under AURO-44, with its diff summary in AURO-227. Kasun does it. Check: AURO-22 links AURO-44. Done 3 Dec: related, with the note as a comment
- [x] 0.3 The four cases and Model E (design.md, decision 8), one commit on the feature branch after the plan merges. Tell Sabesan first, because AURO-74's locked harness runs the whole case file. Then:
  - Add the four cases to `demo/northwind/cases.yaml`, and Model E's `resource`, `model` and `model_approval` rows to `seed.sql`, changing no existing case or row.
  - After `make db-reset`, run `authorizer -cases demo/northwind/cases.yaml`, and list each of the 19 rules that no answer's `matched` names, in `deviations.md`.
  - Log a Low deviation like AURO-63's: AURO-89's locked "every name is the seed's" fails on the four cases, because its fixed `seedKeys` list has no `payroll`, `policy-library` or `model-e` (design.md, decision 8). The test stays as locked.

  Check, before 0.5: the four cases answer as decision 8's table says, the list is empty, and `make check-go` passes
- [x] 0.4 Read AURO-74's `-Loader` (#532) and `-Pins` (#533) PRs, then `-Move` and `-Snapshot` once they're open. Look for `repo.Load`, `RuleRows()`, `ScopeRows()`, `packs.Repo`, `Source.Scopes`, `RuleRow.Version` and what they add to `cmd/auro`. Log any difference from design.md's Interfaces in `deviations.md`, or stop and amend if it changes them. Check: a line in `deviations.md` says what was compared. Done 4 Dec: all four match, with `-Snapshot` as #547
- [x] 0.5 `/tests-from-plan`, run by Thahsan once the plan has merged into the feature branch and 0.3 is in. Done when `scripts/check-locked-tests.sh auro-44-test-policy-apply` passes on the feature branch. Done 4 Dec: Thahsan's `tests.lock`, seven files
- [x] 0.6 Once AURO-74's final PR is on `develop`, merge `develop` into the feature branch. Check: `internal/policy/repo` is on the branch, and `make check-go` passes. Done 8 Dec: #559 is on `develop` as 69a0fff, and its final API matches 0.4's comparison. `make check-go` passes but for task 0.3's two Windows-only tests, which pass in WSL
- [x] 0.7 F1: a ticket for apply through the registry binary (design.md, decision 1), with its endpoint on `develop` first, linked from AURO-44. Kasun raises it. Check: AURO-44 links it. Done 3 Dec: AURO-246, related to AURO-44

## 1. `auro test-policy` (`AURO-44/kasun/TestPolicyAndApply-TestPolicy`, about 400 lines)

- [x] 1.1 `policycases.Cases` and `Check`, with `Parse` built on `Cases`. Check: `internal/policycases`' unit tests pass, `Check` field by field included, and `cmd/authorizer`'s cases and parity tests pass unchanged
- [x] 1.2 `registry.Entities` and `readSource` in `internal/registry`, with `make generate` for any new query. Check: a unit test against Postgres finds `Entities` plus the registry's own rules and scopes builds the same ruleset as `Ruleset`, and `Entities` on a registry with no apply returns its rows with no error
- [x] 1.3 `auro test-policy` in `cmd/auro`: the repo, the entities, `Build`, every case through `Evaluate` and `Check`, known failures, the coverage rule, the output and the exit codes. Check: the locked `test-policy` scenarios pass, "a known failure" and "a rule that no case matches" included
- [x] 1.4 Northwind's gate: a test in `cmd/auro` that runs `test-policy` on `demo/northwind/policy/` with `demo/northwind/cases.yaml` against a seeded database. Check: `make check-go` runs it, and it fails when a copy of the repo breaks a case
- [x] 1.5 `cmd/auro/README.md`: `test-policy`, its database and its exit codes. Check: the README's commands run as written

## 2. `auro apply` (`AURO-44/kasun/TestPolicyAndApply-Apply`, stacked on `-TestPolicy`, about 500 lines)

- [x] 2.1 `registry.Apply` (design.md, decisions 4 to 7). That's the session lock before the `running` row, `started_at` from Postgres's `now()`, the build before writing, and the REPEATABLE READ write transaction. Then the writes by hash and origin, retiring, the link rows, the scopes by key, the read-back build, `pg_notify`, the summary, `PreviousVersion`, and the `failed` row on any error. `make generate` for its queries. Check: unit tests against Postgres pass for:
  - the counts
  - reactivation
  - a rule whose origin changes
  - a scope key that resolves to nothing
  - the `failed` row
  - a second apply that waits, and starts its row after the first one is applied
- [x] 2.2 The commit reader (design.md, decision 1): `git rev-parse` and `git archive`, and the extraction of `rules/*.cedar`, `policies/*.yaml` and `defaults.yaml` only. Check: unit tests pass for a ref that doesn't resolve, a folder below the checkout's root, other files ignored, and a path outside the folder refused
- [x] 2.3 `auro apply` in `cmd/auro`: `--ref`, `--repo`, `--by` and when it may be left out, `DATABASE_URL`, the output with its version warning, and the exit codes. Check: the locked apply scenarios pass, including "two applies at once", "the first apply to a migrated, unseeded registry" and "apply and test-policy agree"
- [x] 2.4 `cmd/auro/README.md`'s apply section, and a note in `docs/data-model.md`'s "Apply" that apply writes rules and policies only until declared entities have a repo layout. Check: the README's commands run as written against `make up`
- [x] 2.5 `docs/data-model.md`'s apply flow, under decision 1: the text that says every write is the registry binary, and `docs/images/make_flows.py`'s `flow_apply`. The CLI resolves the ref and reads the commit, and writes as `auro_registry`. Then regenerate `flow-apply.svg` with `python3 docs/images/make_flows.py`. Check: the text and the regenerated diagram name the CLI as the writer, and no other flow's SVG changes

## 3. Close

- [x] 3.1 `make check` is green, and AURO-44's locked suites pass locally. Done 9 Dec at c6d91af: all 25 locked scenarios pass in WSL. `make check` passes on Windows but for task 0.3's two Windows-only tests, `internal/registry` and `internal/approvals` timing out while the locked suite shared Docker, and one `connect` test that expects `/` in a path. The Go ones pass in WSL, and this change touches no Python
- [x] 3.2 The locked tests pass on CI. Done 9 Dec on #575
- [x] 3.3 `/self-review` before each sub PR and the final PR. Done when its findings are fixed or logged in `deviations.md`. Done 9 Dec: the final PR's two findings are logged
- [ ] 3.4 The final PR into `develop` archives the change, with `policy-cli` synced into `openspec/specs/`. Done when Thahsan has squash-merged it
- [ ] 3.5 Once a frozen branch carries this change and Thahsan names who runs it, apply Northwind's repo to DAE at that branch's commit. Within the hour, check that the new `registry.apply` row is `applied` with the expected counts, and that the Authorizer's snapshot log names its id. Check: the result is posted on AURO-44
