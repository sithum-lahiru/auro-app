---
name: tests-from-plan
description: Write and lock acceptance tests for a T2 change, from its approved plan, before any code exists, or add tests for a requirement that an amendment added. Run by the plan's reviewer, never by the person implementing it. Use when a T2 plan, or an amendment to one, has merged into its feature branch.
argument-hint: <change-name> ["<requirement>"] [--replace <file>...]
---

# Write locked tests from a plan

Arguments: `$ARGUMENTS`. The rules are in ADR-008.

Go, gofmt and `git commit` run through `mise exec --`, because a plain shell misses mise's tools.

## 1. Read the arguments and check who is running this

Split the arguments:

- The first word is the change name, `<change>`. Every later step uses it, never the whole argument string.
- A quoted string after it is the requirement, `<requirement>`, without its quotes. Without one, this is a first run, which tests the whole change.
- Every word after `--replace` is a `<replace-file>`, a path as `tests.lock` lists it, such as `tests/acceptance/<change>/token_test.go`. `--replace` needs a requirement.

Anything else, stop and show the usage. When a command below takes the requirement, keep it in double quotes and escape any `"`, `$`, `` ` `` or `\` in it, so a name like "Connect's token" reaches the command intact.

Note the repo root, `git rev-parse --show-toplevel`, as `<root>`. Step 7 runs the scripts from there.

The person implementing the change must not run this skill. Read the name on the plan, and compare it with `git config user.name`. If they match, stop: the plan's reviewer runs it instead.

Then check the first line of `proposal.md` says `Tier: T2`. T1 work has no locked tests.

On a first run, run `/ticket-sync <ticket>`, where `<ticket>` is the change's ticket, such as `AURO-42` for `auro-42-approvals`. It moves the Tests sub-ticket to In Progress.

## 2. Find the feature branch and check the run matches it

```bash
scripts/active-plans.sh | grep "<change>"
```

Use the branch without `-Plan` in its name. If only the `-Plan` branch has the change, the plan hasn't merged yet, so stop.

Read the lock and the folder from that branch, not from your checkout:

```bash
git show origin/<feature-branch>:openspec/changes/<change>/tests.lock
git ls-tree -r --name-only origin/<feature-branch> -- tests/acceptance/<change>/
```

Stop, saying why, when:

- there's a lock and no requirement. Ask for the amended requirement.
- there's a requirement and no lock. A first run covers the whole change.
- the folder and the lock don't list the same files. Name each one. With no lock, any file in the folder counts, so a first run stops rather than lock a file nobody wrote. With a lock, compare the two lists:

  ```bash
  diff <(git show origin/<feature-branch>:openspec/changes/<change>/tests.lock | sed 's/^[^ ]* [ *]//' | LC_ALL=C sort) \
    <(git ls-tree -r --name-only origin/<feature-branch> -- tests/acceptance/<change>/ | LC_ALL=C sort)
  ```

- no heading matches the requirement, or more than one does. With none, the amendment must merge into the feature branch first. This must print exactly `1`:

  ```bash
  git grep -h -F -e "### Requirement: <requirement>" origin/<feature-branch> -- openspec/changes/<change>/specs/ |
    grep -cxF -e "### Requirement: <requirement>"
  ```

- a `<replace-file>` isn't in the lock.

With `--replace`, ask the reviewer to confirm that the merged amendment names each `<replace-file>` as a locked test it changes.

## 3. Build a checkout with no implementation

```bash
git worktree add --no-checkout --detach .claude/worktrees/tests-<change> origin/<feature-branch>
git -C .claude/worktrees/tests-<change> sparse-checkout set .claude/agents api openspec proto scripts tests
git -C .claude/worktrees/tests-<change> checkout
```

This holds only plans, contracts and tests, which is what keeps the author independent.

## 4. Spawn the test author

Spawn the `test-author` agent. Give it the absolute path of that worktree, the change name, and the requirement and `<replace-file>`s when there are any. Nothing else: no ticket, no opinions, no summary of the plan.

Agents load from the folder Claude started in, so the type is missing when that isn't the repo root. Restart Claude there. If you can't, spawn a general-purpose agent whose prompt is the body of `.claude/agents/test-author.md` word for word, then a line limiting it to the tools that file lists, then those inputs.

Show the reviewer its report. If it says the plan's interfaces aren't exact enough, stop here. The plan needs amending through a `-Plan` PR, so clean up with step 8.

With a requirement, the report names the locked test for each scenario it skipped, and says whether that test checks every THEN in the scenario's current wording. A scenario the amendment reworded under its old name can fail that, so the reviewer reads the list. Such a scenario needs a rerun with `--replace` on the file that tests it.

## 5. Check its work

```bash
git -C .claude/worktrees/tests-<change> status --short --untracked-files=all
```

`--untracked-files=all` lists a new subfolder's files, not the subfolder. On a first run, everything listed must be inside `tests/acceptance/<change>/`. With a requirement, every line must be one of:

- `?? tests/acceptance/<change>/...`, a new file
- ` M <replace-file>`, a file `--replace` names

Anything else, such as an edit to another locked file, stops the run: name the file, push nothing, and clean up with step 8. Keep the list of new files and the list of changed `<replace-file>`s for step 7.

Then check it stayed inside the worktree. Its transcript is `agent-<agent ID>.jsonl`, in this session's `subagents/` folder under `~/.claude/projects/`. List what it touched:

```bash
jq -r 'select(.type == "assistant") | .message.content[]? | select(.type == "tool_use") | "\(.name) \(.input | .file_path // .path // .command // .pattern // "")"' <transcript>
```

Every path must be inside the worktree, and any shell command must only read. If either check fails, stop and show the reviewer.

## 6. Check the tests build

Locked tests can never be edited, so check them before locking. The sparse worktree has no `internal/`, so copy the tests into a full one.

```bash
git worktree add --detach .claude/worktrees/build-<change> origin/<feature-branch>
cp -R .claude/worktrees/tests-<change>/tests/acceptance/<change> .claude/worktrees/build-<change>/tests/acceptance/
mise -C .claude/worktrees/build-<change> exec -- go vet -tags acceptance ./tests/acceptance/<change>/...
mise -C .claude/worktrees/build-<change> exec -- go mod tidy -diff
```

Both must pass, and `go mod tidy -diff` must print nothing. If not, stop and show the reviewer. A helper whose name clashes with one in a locked file fails here.

## 7. Lock and commit

```bash
cd .claude/worktrees/tests-<change>
mise exec -- gofmt -l tests/acceptance/<change>
```

The pre-commit hook runs `gofmt -w`, so any file listed would change after it's hashed and break the lock. Run `mise exec -- gofmt -w` on each, then lock, still inside the worktree. Run the scripts from `<root>`: the feature branch's own copies may be older.

```bash
"<root>/scripts/lock-tests.sh" <change> [<replace-file>...]
git add -N openspec/changes/<change>/tests.lock
git diff -U0 -- openspec/changes/<change>/tests.lock
```

If the lock script refuses, stop and show the reviewer what it said. `git add -N` makes a first run's new lock show as added lines. Then check the diff:

- Every removed line names a `<replace-file>`. On a first run there are none.
- The added lines name exactly the files step 5 listed, its new files and its changed `<replace-file>`s, no more and no fewer.

If either fails, stop, show the reviewer, and push nothing. The second check also catches a lock written into another checkout, because this one then gains no line for a new file.

Show the reviewer what the commit will lock: with a requirement, each new file in full, and `git diff -- <replace-file>` for each changed `<replace-file>`. A new file runs in the same package or folder as the locked tests, so it can stop them running. A `TestMain` that never calls `m.Run`, for one, makes `go test` report `ok`. On any run, list the new files that define `TestMain` or `init`, exit the process, or are named `conftest.py`:

```bash
grep -nE '^func (TestMain|init)\(|os\.Exit|os\._exit|sys\.exit|pytest\.exit' <new-file>...
```

For each one, the reviewer confirms it leaves the other tests running, or the run stops. Then ask before committing.

```bash
git add tests/acceptance/<change> openspec/changes/<change>/tests.lock
```

A first run's commit:

```bash
mise exec -- git commit -m "test: add locked acceptance tests"
```

An amendment's commit names the requirement and has one `Replaces` line per changed `<replace-file>`. The quoted heredoc passes the requirement through as it is:

```bash
mise exec -- git commit -F - <<'EOF'
test: lock tests for "<requirement>"

Replaces <replace-file>
EOF
```

Then check and push:

```bash
"<root>/scripts/check-locked-tests.sh" <change>
git push origin HEAD:refs/heads/<feature-branch>
```

If `check-locked-tests.sh` fails, the hook changed a file after locking. Don't push, and show the reviewer.

## 8. Clean up

From the repo root:

```bash
git worktree remove --force .claude/worktrees/tests-<change>
git worktree remove --force .claude/worktrees/build-<change>
```

On a first run, run `/ticket-sync <ticket>` again. `tests.lock` is on the feature branch now, so the Tests sub-ticket moves to Done.

Tell the reviewer the tests are in, and that the developer can pull and start, or carry on.

## Amending locked tests

- An amendment that adds a requirement or a scenario merges into the feature branch through a `-Plan` PR first. Then the reviewer runs `/tests-from-plan <change> "<requirement>"`. The author tests only the scenarios no locked test covers yet, in new files, so `tests.lock` only gains lines.
- An amendment that changes what a locked test checks names that file. The rerun adds `--replace <file>`, step 7 shows the file's diff, and the commit names it.
- This skill never drops a line. To retire a locked file once an amendment says so, the tech lead runs `git rm <file>`, then `scripts/lock-tests.sh <change> <file>`, on the feature branch. The script must print `0 added, 0 replaced, 1 dropped`, because anything added is a stray file in their checkout. Then they commit only that file and `tests.lock`, with a message that names the file. The script won't drop the last line, because a T2 change keeps at least one locked test.
- The record is the lock's history on the feature branch: `git log -p -- openspec/changes/<change>/tests.lock`.
