---
name: start-feature
description: Start implementing an approved plan on its feature branch, as direct commits or stacked sub PRs. Use when a plan has merged into its feature branch and someone is ready to begin coding, or asks how to set up a stack.
argument-hint: <change-name>
---

# Start a feature

Change: `$ARGUMENTS`. The rules are in ADR-003 and ADR-007.

## 1. Check the plan is approved

The approved plan lives on the feature branch, not on `develop`. Switch to the feature branch, which is the one without `-Plan` in its name, then check:

```bash
git fetch origin
git switch <ticket>/<dev>/<Description>
git pull
test -f openspec/changes/$ARGUMENTS/proposal.md
```

If that fails, the plan hasn't merged into the feature branch, so stop and say so.

Then read the plan, and read the tier from the first line of `proposal.md`.

## 2. Catch up with `develop`

```bash
git merge origin/develop
```

Do this now and daily after that. A feature branch lasts days, not weeks.

Shared schema migrations and API contracts that others depend on land on `develop` first, under their own ticket. If the plan has any, raise that before going further.

## 3. T2: get the locked tests first

Locked tests are the first commit on the feature branch after the plan merges. Ask the plan's reviewer to run `/tests-from-plan $ARGUMENTS`, then pull. Never write or edit those tests yourself. For T1, skip this step.

## 4. Choose the shape

Read `tasks.md` and estimate the size.

| Shape | When | How |
|---|---|---|
| Direct commits | Under 600 changed lines in total | Commit on the feature branch, then open the final PR into `develop` |
| Stacked sub PRs | Larger, or with clear layers | Sub PRs target the feature branch, then the final PR goes into `develop` |

For a stack, add one branch per group in `tasks.md`, foundations first, when that work starts:

```bash
gh extension list | grep -q gh-stack || gh extension install github/gh-stack
gh stack init --base AURO-42/kishon/Approvals AURO-42/kishon/Approvals-Schema
gh stack add AURO-42/kishon/Approvals-API
make check-branch
```

Once the shape is chosen, run `/ticket-sync <ticket>` with it. It marks the Plan sub-ticket Done, creates a Build sub-ticket for each sub PR group, or one for direct commits, and, for T2, a Tests sub-ticket for the plan's reviewer. Each goes in the ticket's sprint and modules, labelled for its own work. Each time a group's branch is created, run it again with the branch's name, so that group's Build sub-ticket gets a link to the branch and moves to In Progress once it's pushed.

## 5. Tell the developer how it works

Keep this short:

- For a stack: `gh stack add <name>` for the next layer, then `gh stack push` and `gh stack submit` to open the PRs.
- `/self-review` before each PR. It also runs `/ticket-sync`, which keeps the ticket's sub-tickets in step with the branches and PRs, and anyone can run it.
- If something differs from the plan, log it in `deviations.md`. Stop on anything in the stop-and-amend list.
- The final PR into `develop` archives the change.
