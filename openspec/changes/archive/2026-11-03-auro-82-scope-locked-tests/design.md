# Design: AURO-82 scope locked tests to their change

## Interfaces

No TypeSpec or `.proto` change. The `locked-tests` job keeps its trigger, T2 final PRs only, and its steps become:

```
Name the change          basename of needs.kind.outputs.change, archive date stripped
Locked tests unchanged   scripts/check-locked-tests.sh <change>                     (as today)
Go acceptance tests      go test -tags acceptance ./tests/acceptance/<change>/...    if that folder has a *_test.go
Python acceptance tests  pytest -c pyproject.toml -m acceptance ../tests/acceptance/<change>, through uv, if it has a *.py
```

The name step moves out of the lock step, so all three steps read the name from one place. `<change>` is the folder `scripts/lock-tests.sh` writes to. The lock step fails a T2 change without a lock, so by the time the tests run, the folder exists and holds the locked files.

ADR-008 says CI runs a change's own suite on its final PR, records that a suite stops running once its change merges, and lists the alternative below.

## Test strategy

T1, so no locked tests. A scripted walkthrough, run with `/self-review`, on a scratch checkout of AURO-67's branch:

- with `<change>` set to `auro-67-data-model`, the Go step runs that package and nothing else, and the Python step skips
- with `<change>` set to a T2 name that has no folder under `tests/acceptance/`, both steps skip, even though AURO-67's suite is in the tree
- an archived path such as `openspec/changes/archive/2026-11-30-auro-67-data-model` gives `auro-67-data-model`

actionlint runs in the `repo` job on every PR.

## Non-functional requirements

Performance: a T2 final PR runs one suite instead of all of them. Security: no new action, permission, secret or trigger. Accessibility: N/A. Privacy: N/A.

## Rollout and rollback

The change lands with its final PR, and the next T2 final PR uses it. To roll back, revert the PR.

## Risks

- **Medium.** A later change can break an earlier change's contract without any locked test noticing. That gap already exists for T1 changes, which never run locked tests. Unit tests in `make check` still run on every PR.
- **Low.** A T2 folder whose locked files include no Go test and no Python file runs nothing and passes, as it does today. The test author writes tests in Go or Python only.

**If this is wrong, and how we would know.** The next T2 final PR's `locked-tests` log either has no `go test` line for its own folder, or fails on a path. The walkthrough catches both before merge, and a revert is one commit.

## Alternatives considered

- **Retire a suite when its change is archived, and keep running everything left in `tests/acceptance/`.** Rejected. A change archives in its own final PR, which is the one PR that has to run its suite, so the retirement would need a later PR that deletes locked files. CODEOWNERS, `guard-edit.sh` and `settings.json` all protect those files. The next T2 change would fail until that PR merged, and in the end no old suite runs anyway, which is what scoping gives with no extra step.
- **Retire only the suites a later plan breaks.** Rejected for now. It keeps the other suites running as regression tests, but every T2 plan's reviewer would have to read every earlier suite to find the ones it breaks, and it still deletes locked files.

## I'm not sure about

From Thahsan, 3 November 2026:

- **Regression cover.** Is it fine for now that older suites stop running once their change merges, or should a nightly run of every suite follow later?
- **Silent pass.** A T2 folder whose locked files include no Go or Python test runs nothing and passes. Should the job fail it instead?
- **The second alternative.** Should retiring only the suites a later plan breaks get a ticket of its own later?
