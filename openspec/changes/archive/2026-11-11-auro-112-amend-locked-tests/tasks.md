# Tasks: AURO-112 amend locked tests

Small work, committed directly on `AURO-112/mthahzan/AmendLockedTests`. The whole change stays well under 600 changed lines.

## 1. The lock scripts

- [x] 1.1 `scripts/lock-tests.sh`: list files with `git ls-files --cached --others --exclude-standard`, not `find`, skipping any entry not on disk; keep every line of an existing lock, add new files, rehash or drop only named files, and refuse anything else without writing; verify with the script walkthrough in `design.md`, running `scripts/check-locked-tests.sh auro-99-probe` after each success, staging a plain `rm` first
- [x] 1.2 `scripts/check-locked-tests.sh`: fail on a file `git ls-files` lists in the change's folder that `tests.lock` doesn't, naming it; verify with the two new `ci-gates` scenarios, and that #168's reproduction now stops at this script

## 2. The skill, the agent and the docs

- [x] 2.1 `.claude/skills/tests-from-plan/SKILL.md`: split the arguments in step 1 and update `argument-hint`; step 2's lock, file-list (first runs included), requirement and `--replace` checks; step 5's lists from `--untracked-files=all`; step 7's command, two-way line checks, `--replace` diffs and commit message; and the closing section, including the tech lead's hand retirement of a locked file; verify with the skill walkthrough in `design.md`
- [x] 2.2 `.claude/agents/test-author.md`: the requirement mode, testing only untested scenarios and naming the locked test for the rest, new files only, `--replace` files only, and a duplicate helper over an edit; verify it's what the walkthrough's author was given
- [x] 2.3 ADR-008's locked-tests bullets, on amendments and on what CI fails, and `docs/REVIEWING.md`'s locked-tests line pointing the reviewer at `git log -p` of `tests.lock` on the feature branch; verify both match the skill's closing section

## 3. Close

- [x] 3.1 `/self-review` passes, `make check` is green, and `openspec validate auro-112-amend-locked-tests --strict` passes

## Workflow follow-up

- The final PR into `develop` archives this change.
