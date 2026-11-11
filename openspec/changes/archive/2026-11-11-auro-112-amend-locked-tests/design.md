# Design: AURO-112 amend locked tests

## Interfaces

No TypeSpec or `.proto` change. Three command lines change.

```
scripts/lock-tests.sh <change> [<file>...]
  files               `git ls-files --cached --others --exclude-standard -- tests/acceptance/<change>/`,
                      less any entry not on disk, not find
  no tests.lock       hash every file, sorted by path (as today); naming a file is an error
  tests.lock exists   keep every line, add a line per new file; exit 1 without writing if a
                      locked file changed or is gone and isn't named
  <file>              a path as tests.lock lists it; rehash it, or drop its line if it's gone;
                      exit 1 if it isn't locked
  prints              "Locked N files in <lock>: A added, R replaced, D dropped."

scripts/check-locked-tests.sh <change>
  as today, and also exit 1 if `git ls-files tests/acceptance/<change>/` lists a file
  that tests.lock doesn't, naming each one

/tests-from-plan <change>                                      first run, as today
/tests-from-plan <change> "<requirement>"                      amendment: untested scenarios, new files
/tests-from-plan <change> "<requirement>" --replace <file>...  amendment that changes named locked tests
```

- `<requirement>` is matched as a fixed string against the whole heading line, `### Requirement: <requirement>`, in the feature branch's `openspec/changes/<change>/specs/`. A `--replace` file is a path as `tests.lock` lists it.
- The lock script builds the new lock in a temp file and moves it into place only on success, so a refusal leaves `tests.lock` as it was.
- Both scripts list files with git, not `find`. `lock-tests.sh` takes the tracked files plus the untracked ones that aren't ignored, which includes the author's new files, and `check-locked-tests.sh` takes the tracked files. Either way, an ignored `__pycache__/` from a local `pytest` run is never locked or counted, so the tech lead's hand run in their own checkout locks only what CI's checkout holds. `--cached` still lists a committed file deleted with a plain `rm`, so `lock-tests.sh` skips any entry that isn't on disk. A deleted file then counts as gone, whether it went with `rm` or `git rm`. `check-locked-tests.sh` doesn't skip it: until a plain `rm` is staged, the next commit still holds the file, so the check names it.
- The skill never drops a line: the test author can't delete a file, and step 5 allows only ` M` on a `--replace` file. Retiring a locked file is a hand run by the tech lead, after an amendment says so: `git rm` the file, then `scripts/lock-tests.sh <change> <file>`, in a commit that names it.

## The skill, step by step

- **Step 1** also splits `$ARGUMENTS` into the change name, the requirement and the `--replace` files, and saves `root=$(git rev-parse --show-toplevel)`. Every later step uses the change name, never `$ARGUMENTS`. `argument-hint` becomes `<change-name> ["<requirement>"] [--replace <file>...]`.
- **Step 2** reads `tests.lock` and the folder's tracked files from the feature branch, and stops when:
  - there's a lock and no requirement ("name the amended requirement"), or a requirement and no lock ("a first run covers the whole change")
  - the folder holds a file the lock doesn't list, or the lock lists a file the folder doesn't hold, naming each one. This holds on a first run too: with no lock, any file already committed to the folder is unlisted, so the first run stops rather than lock it
  - no heading, or more than one, matches the requirement
  - a `--replace` file isn't in the lock

  It also asks the reviewer to confirm that the merged amendment names each `--replace` file, the way AURO-64's group 3a says its ten files stay as they are. The skill doesn't check this itself, because the reviewer approved the amendment and is the one running the skill.
- **Step 4** gives the author the worktree path, the change name, and the requirement and `--replace` files when there are any. Nothing else.
- **Step 5** reads `git status --short --untracked-files=all`, so a new subfolder shows as its files, not as one `?? dir/` line. With a requirement, every line must be `??` inside the folder (a new file) or ` M` on a `--replace` file. The skill keeps both lists for step 7.
- **Step 7** runs inside the worktree, after `gofmt`:

  ```bash
  "$root/scripts/lock-tests.sh" <change> [<replace-file>...]
  git diff -U0 -- openspec/changes/<change>/tests.lock
  ```

  Every removed line must name a `--replace` file. The added lines must name exactly the files step 5 listed, its new files and its changed `--replace` files, no more and no fewer. Both checks hold whichever script ran. Because the second is two-way, it also catches a lock written into another checkout: the worktree's lock then gains no line for a new file. The skill then shows the `git diff` of each `--replace` file, and asks the reviewer before it commits. An amendment's commit message is:

  ```
  test: lock tests for "<requirement>"

  Replaces tests/acceptance/<change>/<file>
  ```

  with one `Replaces` line per `--replace` file. Then `"$root/scripts/check-locked-tests.sh" <change>` and the push, as today.
- **A closing section** says how an amendment adds or changes locked tests, and how the tech lead retires one.

Running the reviewer's copy of the script is enough. The skill is read from the reviewer's checkout, and so is the script it runs, so they're always the same version.

## The test author

`test-author.md` gains the requirement mode:

- Test only the requirement's scenarios that no locked test covers yet. Tests are named after their scenarios, so it matches by name, and its report names the locked test for each scenario it skipped.
- A scenario whose wording an amendment changed under the same name looks covered. That case needs `--replace` on the file that tests it, and the report's list of skipped scenarios is where the reviewer spots it.
- Read the existing files to reuse their helpers and avoid name clashes, but write only new files, and edit only `--replace` files.
- When a test needs a helper changed in a file it may not edit, write a duplicate helper in the new file instead. AURO-64's group 3a already plans its own env beside `newEnv`.

Its description says it also gets a requirement and `--replace` files when the skill has them.

## The docs

ADR-008's locked-tests bullets say:
- a rerun names the amended requirement and tests only its untested scenarios, in new files, so `tests.lock` only gains lines
- a locked file changes only when the rerun names it
- CI fails if a locked file changes, or if the folder holds a file the lock doesn't list

`docs/REVIEWING.md`'s line tells the reviewer to read `git log -p -- openspec/changes/<change>/tests.lock` on the feature branch. Every lock commit after the first adds lines only, or changes the lines of files its message names.

## Test strategy

T1, so no locked tests. A scripted walkthrough, run with `/self-review`:

- **Scripts**, in a throwaway repo with a T2 probe change `auro-99-probe` and two test files:
  - every scenario in the first three requirements of `specs/locked-tests`, with `scripts/check-locked-tests.sh auro-99-probe` after each success, staging a plain `rm` first
  - the two new `ci-gates` scenarios: a committed file the lock doesn't list fails, and an untracked `__pycache__/` doesn't
  - the reproduction from #168's review, which today ends in `ok` from `go test`, now stops at `check-locked-tests.sh`
- **Skill**, on a local probe branch that's never pushed. It holds a locked `auro-99-probe` with one requirement of two scenarios, only one of them locked, and an amendment adding a second requirement. Steps 2 to 7 read that branch in place of origin's, so step 2 skips `scripts/active-plans.sh`, and the run stops before the push:
  - the new requirement gets a new file, with only added lock lines and the commit message above
  - the partly locked requirement gets a new file testing only its untested scenario, and the report names the locked test for the other
  - an existing file edited by hand before step 5 stops the run; `--replace` on that file shows its diff, changes only its line and names it in the commit
  - step 7 stops on a file added by hand between steps 5 and 7, and on a lock written into the main checkout instead of the worktree
  - a new file in a new subfolder is listed by step 5 as a file, and locked
  - at step 2, these all stop: a missing requirement, a rerun with no requirement, a requirement before the lock exists (on a copy of the branch with `tests.lock` removed), a committed file the lock doesn't list, a first run on a folder that already holds a committed file, and a `--replace` file that isn't locked. A first run with no requirement, no lock and no folder passes, as today
  - a requirement with an apostrophe, such as "Connect's token", is matched, and reaches the author intact

## Non-functional requirements

Performance: N/A. Security: a locked test can't be rewritten without its name in the run and in the commit, and a file nobody locked can no longer sit in the folder unnoticed, or be locked by the next run; no new permission, secret or trigger. Accessibility: N/A. Privacy: N/A, fixtures stay Northwind.

## Rollout and rollback

The final PR into `develop` brings it in, and reviewers pull `develop` before their next run. Feature branches needn't merge `develop` for the skill, because step 7 runs the reviewer's script. CI's new check reaches a change on its final PR, because that job checks out the merge with `develop`. To roll back, revert the PR. The lock format doesn't change, so `check-locked-tests.sh` reads locks from either version.

## Observability

The lock script prints what it added, replaced and dropped, and `check-locked-tests.sh` names each unlisted file. The record is the lock's history on the feature branch, `git log -p -- openspec/changes/<change>/tests.lock`, not a PR diff: the skill pushes the lock commit straight to the feature branch, and the final PR shows `tests.lock` as one new file. Each amendment's commit names its requirement and every replaced file. CODEOWNERS still gives `tests.lock` to the tech lead.

## Risks

- **Medium.** A reviewer on an old checkout runs the old skill, which rebuilds the whole lock. The lock's history on the feature branch still shows it, and `REVIEWING.md` asks the reviewer to read that history.
- **Low.** `--replace` is used to bend a test to fit the code. Only the plan's reviewer runs the skill, the amendment names each file, step 7 shows each file's diff, and the commit names it.
- **Low.** A scenario reworded under its old name looks covered, so the author skips it. Its report lists each skipped scenario with the locked test that covers it, and that case needs `--replace`.
- **Low.** A new Go file shares its package with the locked files, so a helper name can clash. `go vet` in step 6 fails before anything is locked.
- **Low.** The new check fails a final PR whose folder holds a file nobody locked. None of the six locked changes in flight does today, and such a file is what the check is for.

**If this is wrong, and how we would know.** Before merge, the walkthrough catches it, #168's reproduction included. After merge, a script that accepts too much is caught by step 7's line checks in the same run, and one that refuses too much stops the reviewer at once. AURO-64's group 3a and AURO-76's #169 are the first real uses.

## Stop and amend

Stop if the work needs a change to `ci.yml`, `guard-edit.sh`, `settings.json`, CODEOWNERS or the lock's line format, or to `check-locked-tests.sh` beyond the unlisted-file check.

## I'm not sure about

Raised by Thahsan on 11 November 2026, and answered in the review of #168 the same day:

- **The feature branch's own lock script.** The skill locks inside a worktree of the feature branch, whose `lock-tests.sh` is old until that branch merges `develop`. Is running the reviewer's own copy from the repo root enough? *Yes. The skill and the script both come from the reviewer's checkout, so they're always the same version.*
- **A new test that needs a helper changed.** Should that always mean `--replace` on the helper's file, or is a duplicate helper in the new file acceptable? *A duplicate helper. Replacing `harness_test.go` would relock what every locked test in the folder leans on.*
- **Matching the requirement.** Is matching the exact heading text too brittle for names with apostrophes? *No. A fixed-string match on the whole heading line is fine. The apostrophe's risk is shell quoting, which step 1's split covers.*

Raised by `/plan-review` and answered in the same review: several new files are fine, because the lock is checked per file; the amendment names the files it replaces, and step 2 doesn't check that; and step 7 shows each replaced file's diff.
