# Spec Delta

## MODIFIED Requirements

### Requirement: Locked tests are checked where the change lives

`scripts/check-locked-tests.sh` SHALL find `tests.lock` in the active change folder or under `archive/`, SHALL fail a T2 change that has none, SHALL fail when the change's acceptance folder tracks a file the lock doesn't list, and the `locked-tests` job SHALL run only that change's acceptance suites on its T2 final PR.

#### Scenario: an archived lock

- **WHEN** `scripts/check-locked-tests.sh auro-99-probe` runs with `tests.lock` under `openspec/changes/archive/2026-11-30-auro-99-probe/` and a proposal whose line 1 is `Tier: T2`
- **THEN** it exits 0

#### Scenario: a changed locked test

- **WHEN** one byte of a locked file changes and the script runs again
- **THEN** it exits 1, saying a locked test changed

#### Scenario: a file the lock doesn't list

- **WHEN** `tests/acceptance/auro-99-probe/` holds a committed `zz_test.go` that `tests.lock` doesn't list, and the script runs
- **THEN** it exits 1, naming `zz_test.go`

#### Scenario: an untracked file

- **WHEN** the only file in `tests/acceptance/auro-99-probe/` that the lock doesn't list is untracked, such as `__pycache__/` from a local `pytest` run
- **THEN** it exits 0

#### Scenario: a T2 change without a lock

- **WHEN** the lock is removed and the proposal says `Tier: T2`
- **THEN** it exits 1 with `T2 change without locked tests`

#### Scenario: a T1 change without a lock

- **WHEN** the proposal says `Tier: T1` and no lock exists
- **THEN** it exits 0

#### Scenario: the suites run on T2 final PRs

- **WHEN** a final PR's change is T2, and its folder is `openspec/changes/archive/2026-11-30-auro-99-probe`
- **THEN** `locked-tests` runs the script with `auro-99-probe`, then `go test -tags acceptance ./tests/acceptance/auro-99-probe/...` and `pytest -m acceptance` over `tests/acceptance/auro-99-probe/` through the uv workspace

#### Scenario: other changes' suites don't run

- **WHEN** `tests/acceptance/` also holds an earlier change's suite, and the final PR's own change has no folder there
- **THEN** neither the Go step nor the Python step runs a test, and both pass

#### Scenario: a change with tests in one language

- **WHEN** the change's folder holds `*_test.go` files and no `*.py` file, or the other way round
- **THEN** the step for the missing language runs nothing and passes

#### Scenario: T1 final PRs skip the suites

- **WHEN** a final PR's change is T1
- **THEN** `locked-tests` is skipped

#### Scenario: the archive is guarded too

- **WHEN** an edit targets `openspec/changes/archive/<date>-<change>/tests.lock` through Claude Code
- **THEN** `guard-edit.sh` blocks it, `settings.json` denies it, and CODEOWNERS names @mthahzan for it, as a case in `.claude/hooks/test-hooks.sh` shows
