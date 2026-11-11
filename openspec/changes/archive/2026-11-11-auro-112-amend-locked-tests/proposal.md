Tier: T1

# AURO-112: amend locked tests

Plane: AURO-112, "Let /tests-from-plan add tests to a change that's already locked".

## Problem

When a T2 plan is amended after its tests are locked, there's no safe way to add tests for the new requirement, and nothing stops the run from rewriting the tests that are already locked.

- `/tests-from-plan` takes only a change name. The test author writes one test per criterion for the whole change, and it can edit any file in the folder. The obvious home for a new subtest is often a locked file.
- Step 5 only checks that changed paths are inside `tests/acceptance/<change>/`, and the locked files are inside it too.
- `scripts/lock-tests.sh` rebuilds `tests.lock` from every file in the folder. An edited locked file just gets a new hash, and `check-locked-tests.sh` then passes. Only someone reading the `tests.lock` diff would notice.
- `scripts/check-locked-tests.sh` reads only the lines in `tests.lock`, so it passes a file in the folder that the lock doesn't list. Such a file can turn a failing suite green: an unlocked `TestMain` that never calls `m.Run` stops every test in the package, and `go test` reports `ok`. Any file committed there would also be locked by the next run, under the reviewer's name.

Who has it: the plan's reviewer on every T2 amendment that adds a requirement or a scenario, and the tech lead, who owns `tests.lock`. Why now: AURO-64's amendment in #149 (group 3a, "Connect's token through the role table") and AURO-76's in #169 ("Connect retired while the registry runs") both need new locked tests, and AURO-64's plan works around this by hand.

Tier T1: two scripts, a skill, an agent prompt and docs. No contract, schema or request-path change. CI's workflow is untouched, and its `locked-tests` job gains one failure through `check-locked-tests.sh`.

## Non-goals

- CI's workflow and the `locked-tests` job's steps. Only `check-locked-tests.sh` changes. The ticket had it out of scope; it was taken in on the plan PR (#168), as the CI half of a file nobody locked.
- The format of `tests.lock`. It stays one `<sha256>  <path>` line per file, sorted by path.
- Moving, retiring or editing any lock that exists today.
- Running AURO-64's group 3a or AURO-76's amendment. Those stay theirs.

## Blast radius

| Kind | Touched |
|---|---|
| Scripts | `scripts/lock-tests.sh`: lists files with git, adds to an existing lock, and changes or drops a line only for a named file. `scripts/check-locked-tests.sh`: fails on a tracked file the lock doesn't list |
| Skills and agents | `.claude/skills/tests-from-plan/SKILL.md`: split arguments, an optional requirement and `--replace`, and new checks in steps 2, 5 and 7; `.claude/agents/test-author.md`: the requirement mode |
| Docs | ADR-008, the bullets on amendments and on what CI fails; `docs/REVIEWING.md`, the locked-tests line |
| Specs | New capability `locked-tests`; `ci-gates`, "Locked tests are checked where the change lives" |
| Modules, tables, endpoints, jobs, flags | None |

## Other plans

- **AURO-64** (#149 open). Group 3a says `tests.lock` "shows one added line and no changed ones", which this change enforces. If AURO-112 lands first, group 3a runs `/tests-from-plan auro-64-demo-console "Connect's token through the role table"`. No file overlap.
- **AURO-76** (#169 open). It adds a tenth scenario to "Only Connect's token reaches Connect's operations", whose other nine are subtests in the locked `token_test.go`. With this change, the requirement mode tests only the new scenario, in a new file. No file overlap.
- **The new check in `check-locked-tests.sh`.** None of the six locked changes in flight (AURO-7, AURO-19, AURO-25, AURO-62, AURO-64, AURO-76) holds a file its lock doesn't list, as of 11 November 2026, so it fails none of them.
- **AURO-62** (`DemoEnvironment-Checks`) edits `CONTRIBUTING.md`. This change doesn't.
- No other active plan touches these files.
