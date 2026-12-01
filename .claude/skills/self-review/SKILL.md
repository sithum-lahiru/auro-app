---
name: self-review
description: Check work before opening a PR, covering the branch name, gates, plan fidelity, deviations and area rules, and draft the PR body. Use when someone says they're ready for a PR, asks to self-review, or asks if their change is ready.
argument-hint: [base-branch]
---

# Self-review before a PR

Base branch: `$ARGUMENTS`. If it's empty, use the stack's parent branch. For a final PR, or T0 work, the base is `develop`.

You help the developer find problems before a reviewer does. You don't fix things unless asked, and you don't open the PR unless asked. Report honestly, including what you didn't check.

## 1. Run the checks

```bash
make check-branch
make check
scripts/check-pr-size.sh <base>
```

If a check fails, stop and report it. A wrong branch name is easiest to fix now, before a PR exists: rename it with `git branch -m`, and if it was pushed, push the new name and delete the old one.

A final PR after sub PRs has no size cap, so skip `check-pr-size.sh` there. A final PR with no sub PRs keeps the cap.

Then run `/ticket-sync <ticket>`, which catches Plane up with any PRs merged since the last run.

## 2. Compare with the plan

T0 work has no plan, so skip this step. Otherwise find the change from the ticket in the branch name, in `openspec/changes/`. Read its plan and `deviations.md`, then read the full diff against the base.

- Is anything in the plan missing, for this PR's layer?
- Is anything in the diff not in the plan, and not in `deviations.md`?
- Is each deviation rated? A High one must already have gone through a plan PR. If it hasn't, stop and say so.
- Has any locked test changed? Run `scripts/check-locked-tests.sh <change>`.

## 3. Check the area rules

Read `docs/REVIEWING.md` and the `CLAUDE.md` for each area touched. Check these every time:

| Area | Check |
|---|---|
| Any | Branch name, the right base branch, no real data, no secrets, no content in logs |
| Go | Default to deny, claims read through `internal/identity`, decision records through `internal/decisionlog`, logic in the area and not in `internal/api` or `cmd` (ADR-028) |
| Hook | No database, Graph, Purview or model call while answering |
| Vendor code | Stays in an adapter, and no vendor name in a rule |
| Migrations | Sorted after `develop`, safe on a populated database |
| Contracts | Source changed, then `make generate`, nothing generated edited by hand |
| Console | View-changing controls write to the URL, a direct load shows the same view, the app writes only IDs and fixed values to the URL, and every Section has its loading, empty, error and denied branches |
| Python | Nothing touches Go-owned tables |
| Tests | Each new rule has a test that fails without it |

Lint can't catch view state kept in `useState`, so look for it by hand.

## 4. Explain it

Pick the two or three riskiest parts of the diff. Ask the developer to explain each in their own words, one at a time: what it does, and what would go wrong without it. Don't explain it first.

If they can't explain something, point them at what to read. This isn't a test, but the rule stands: if they can't explain it, it doesn't merge.

## 5. Report and draft

```
## Fix before the PR
- <problem, where, and why it matters>

## Worth a second look
- <lower-risk points>

Checks: <what ran and the result>
Not checked: <anything you couldn't verify>
```

Then draft the PR title, such as `feat(AURO-42): add approvals inbox`, check it with `scripts/check-pr-title.sh`, and draft the body from `.github/pull_request_template.md`. Base "What the agent did" and "What I did" on what the developer tells you, and ask if you don't know. Show both, then stop. If the developer then asks you to open the PR, run `/ticket-sync <ticket>` once it's open, so its ticket or sub-ticket moves to In Review with the PR linked.
