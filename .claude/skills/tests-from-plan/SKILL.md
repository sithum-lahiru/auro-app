---
name: tests-from-plan
description: Write and lock acceptance tests for a T2 change, from its approved plan, before any code exists. Run by the plan's reviewer, never by the person implementing it. Use when a T2 plan has merged into its feature branch.
argument-hint: <change-name>
---

# Write locked tests from a plan

Change: `$ARGUMENTS`. The rules are in ADR-008.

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

Show the reviewer its report. If it says the plan's interfaces aren't exact enough, stop here. The plan needs amending through a `-Plan` PR, so clean up with step 7.

## 5. Check its work

```bash
git -C .claude/worktrees/tests-$ARGUMENTS status --short
```

Everything listed must be inside `tests/acceptance/$ARGUMENTS/`. If it isn't, stop and show the reviewer.

## 6. Lock and commit

Ask the reviewer before pushing.

```bash
cd .claude/worktrees/tests-$ARGUMENTS
scripts/lock-tests.sh $ARGUMENTS
git add tests/acceptance/$ARGUMENTS openspec/changes/$ARGUMENTS/tests.lock
git commit -m "test: add locked acceptance tests"
git push origin HEAD:refs/heads/<feature-branch>
```

## 7. Clean up

```bash
git worktree remove --force .claude/worktrees/tests-$ARGUMENTS
```

Tell the reviewer the tests are in, and that the developer can pull and start.
