# Tasks: AURO-63 the demo's seeded week

Foundations first. Each group is one sub PR into `AURO-63/kishon/Demo-Seed`, under 600 changed lines. The gate before group 1: this plan merged, and the reviewer's locked tests from `specs/` committed. Merge `develop` into the feature branch daily. The final PR is on `develop` by Wed 25 Nov, before the freeze on Thu 26 Nov.

## 1. Time model and Model Y (`-Week`, about 150 lines)

- [x] 1.1 `seed.sql`: read `auro.seed_now` for every seeded time, and create the partitions for each month from the seed clock less 8 days to the seed clock, before the decisions, with `ensure_partitions`'s two statements. Check: the seed loads with `auro.seed_now` at 2027-06-03, `decision_default` is empty, and an update on a row in `decision_2027_05` is refused
- [x] 1.2 `seed.sql`: drop the clamp from the five scene decisions, which take the seed clock like every other time. Check: their `seq` still follows `at`, and scene 4's approval expires after its decision with `auro.seed_now` at 2027-06-03
- [x] 1.3 `seed.sql`: Model Y in `canadaeast`. Check: the Model Y scenario passes, and AURO-7's gateway config still names `model-y`
- [x] 1.4 `seed.sql`: the evidence pack's period runs from the week's first day to the seed clock's date. Check: AURO-64's locked tests pass
- [x] 1.5 `make check` is green, and the locked tests for this group pass

## 2. Northwind's data (`-Data`, about 300 lines)

- [x] 2.1 Rebase on AURO-107 if it's on `develop`. Take resource ids after `5eed0400-…000b`
- [x] 2.2 `seed.sql`: case decisions in the case system, HR payroll as a system with its data source, and the staff policies library's display name. `applicant-files` stays the applications data. Check: the Authorizer loads the ruleset, since each resource has a residency and a coverage
- [x] 2.3 `cases.yaml`: one HR payroll read for each of the intake agent, the Applicant helper and Copilot, and one by a vendor agent acting for Jordan, each expecting `deny`. Check: `auro test-policy` passes
- [x] 2.4 `make check` is green

## 3. The seeded week (`-History`, about 250 lines)

- [x] 3.1 `seed.sql`: about 40 decisions over 7 days, oldest first, with `generate_series` and fixed ids from 100 up, as `design.md`'s data change 3. Metadata only
- [x] 3.2 `seed.sql`: the Connect interactions behind Copilot's rows, each provisional then confirmed
- [x] 3.3 `seed.sql`: decided approvals for the week's case updates, with their notifications marked sent
- [x] 3.4 Check: the week, partition, pending and pack scenarios pass, and the seed takes under 2 seconds. If the group nears 600 lines, split 3.2 into its own sub PR
- [x] 3.5 `make check` is green

## 4. The walkthrough (`-Walkthrough`, about 150 lines)

- [x] 4.1 `WALKTHROUGH.md`: the Frame and Proof beats' checks against the seeded week. The Frame check reads `min(at)` and `max(at)` of the decisions. The Proof beat's retry is approved by Jordan in Teams if the card works on UAT by Wed 25 Nov, otherwise from `/approvals` (AURO-132), and both are rehearsed. `uat-reset.sh` stays as it is
- [x] 4.2 Rehearse a reset on a laptop with the clock set to 1 Dec, and record the result on the sub PR
- [x] 4.3 `/self-review`, then the final PR into `develop`, which archives this change
