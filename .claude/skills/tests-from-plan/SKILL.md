---
name: tests-from-plan
description: Write and lock acceptance tests for a T2 change, from its approved plan, before any code exists. Run by the plan's reviewer, never by the person implementing it. Use when a T2 plan has merged into its feature branch.
argument-hint: <change-name>
---

# Write locked tests from a plan

Change: `$ARGUMENTS`. The rules are in ADR-008.

Go, gofmt and `git commit` run through `mise exec --`, because a plain shell misses mise's tools.

## 1. Check who is running this

The person implementing the change must not run this skill. Read the name on the plan, and compare it with `git config user.name`. If they match, stop: the plan's reviewer runs it instead.

Then check the first line of `proposal.md` says `Tier: T2`. T1 work has no locked tests.

## 2. Find the feature branch

```bash
scripts/active-plans.sh | grep "$ARGUMENTS"
```

Use the branch without `-Plan` in its name. If only the `-Plan` branch has the change, the plan hasn't merged yet, so stop.

## 3. Build a checkout with no implementation

```bash
git worktree add --no-checkout --detach .claude/worktrees/tests-$ARGUMENTS origin/<feature-branch>
git -C .claude/worktrees/tests-$ARGUMENTS sparse-checkout set .claude/agents api openspec proto scripts tests
git -C .claude/worktrees/tests-$ARGUMENTS checkout
```

This holds only plans, contracts and tests, which is what keeps the author independent.

## 4. Spawn the test author

Spawn the `test-author` agent. Give it the absolute path of that worktree and the change name, and nothing else: no ticket, no opinions, no summary of the plan.

Agents load from the folder Claude started in, so the type is missing when that isn't the repo root. Restart Claude there. If you can't, spawn a general-purpose agent whose prompt is the body of `.claude/agents/test-author.md` word for word, then a line limiting it to the tools that file lists, then the path and the change name.

Show the reviewer its report. If it says the plan's interfaces aren't exact enough, stop here. The plan needs amending through a `-Plan` PR, so clean up with step 8.

## 5. Check its work

```bash
git -C .claude/worktrees/tests-$ARGUMENTS status --short
```

Everything listed must be inside `tests/acceptance/$ARGUMENTS/`.

Then check it stayed inside the worktree. Its transcript is `agent-<agent ID>.jsonl`, in this session's `subagents/` folder under `~/.claude/projects/`. List what it touched:

```bash
jq -r 'select(.type == "assistant") | .message.content[]? | select(.type == "tool_use") | "\(.name) \(.input | .file_path // .path // .command // .pattern // "")"' <transcript>
```

Every path must be inside the worktree, and any shell command must only read. If either check fails, stop and show the reviewer.

## 6. Check the tests build

Locked tests can never be edited, so check them before locking. The sparse worktree has no `internal/`, so copy the tests into a full one.

```bash
git worktree add --detach .claude/worktrees/build-$ARGUMENTS origin/<feature-branch>
cp -R .claude/worktrees/tests-$ARGUMENTS/tests/acceptance/$ARGUMENTS .claude/worktrees/build-$ARGUMENTS/tests/acceptance/
mise -C .claude/worktrees/build-$ARGUMENTS exec -- go vet -tags acceptance ./tests/acceptance/$ARGUMENTS/...
mise -C .claude/worktrees/build-$ARGUMENTS exec -- go mod tidy -diff
```

Both must pass, and `go mod tidy -diff` must print nothing. If not, stop and show the reviewer.

## 7. Lock and commit

Ask the reviewer before pushing.

```bash
cd .claude/worktrees/tests-$ARGUMENTS
mise exec -- gofmt -l tests/acceptance/$ARGUMENTS
```

The pre-commit hook runs `gofmt -w`, so any file listed would change after it's hashed and break the lock. Run `mise exec -- gofmt -w` on each, then lock and commit.

```bash
scripts/lock-tests.sh $ARGUMENTS
git add tests/acceptance/$ARGUMENTS openspec/changes/$ARGUMENTS/tests.lock
mise exec -- git commit -m "test: add locked acceptance tests"
scripts/check-locked-tests.sh $ARGUMENTS
git push origin HEAD:refs/heads/<feature-branch>
```

If `check-locked-tests.sh` fails, the hook changed a file after locking. Don't push, and show the reviewer.

## 8. Clean up

From the repo root:

```bash
git worktree remove --force .claude/worktrees/tests-$ARGUMENTS
git worktree remove --force .claude/worktrees/build-$ARGUMENTS
```

Tell the reviewer the tests are in, and that the developer can pull and start.
