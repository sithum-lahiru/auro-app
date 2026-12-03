Tier: T1

# AURO-220: plans need an approval from a named plan reviewer

Plane: AURO-220. Author: Thahsan (GitHub `mthahzan`, the `TECH_LEAD` account). Reviewer: Sabesan or Piyal.

## Problem

`approvals` runs when a final PR opens into `develop`. For a T2 change, `scripts/ci/check-approvals.sh` wants an `APPROVED` review from the `TECH_LEAD` account on every `-Plan` PR into the feature branch. GitHub doesn't let an author approve their own PR, so a T2 plan the tech lead wrote can never pass, even when someone else reviewed it as ADR-008 asks. AURO-89's plan PR #101 is one: opened by `mthahzan` and approved by `sabesan31`.

It matters now because the tech lead has three T2 tickets in Sprint 2, each reviewed by Sabesan: AURO-20 (plan PR #514), AURO-23 (D-006) and AURO-211. AURO-20's task 0.4 needs this settled before its final PR, by this change or by an ADR-008 exception for each ticket. ADR-008's existing exceptions are the opposite case, where the tech lead reviewed their own work and nobody else did. Here someone else did, and the gate can't see it.

Letting any other account stand in isn't enough. `typeb-dev`, an org member account named "Developer Access", is the only approval on two of the tech lead's own plan PRs, #124 (AURO-4) and #168 (AURO-112). So a plan's approval has to come from a named list, the `PLAN_REVIEWERS` repository variable: Thahsan, Piyal and Sabesan to start. Thahsan chose on 2 Dec to apply it to every plan, not only his own, and to keep the tech lead's approval on T2 plans someone else wrote.

Tier T1: a CI script, one environment line in the workflow, a repository variable and the docs that describe them, with no contract, schema or request-path change. It isn't T0, because ci-gates' scenario "a T2 plan needs the tech lead" spells the rule out.

## Non-goals

- Sub PRs. The first rule, an approval from anyone other than the author, is unchanged for them.
- Who's on the list. The tech lead sets the variable in GitHub.
- ADR-008's exceptions. A plan only the tech lead reviewed still fails `approvals`.
- Checking a plan's approvals on the plan PR itself, rather than when the final PR opens.
- Stale approvals. An approval given before a later push still counts, as for every PR.

## Blast radius

- `scripts/ci/check-approvals.sh`: a new check for plans, the T2 check, the pass log and the header comment.
- `.github/workflows/ci.yml`: one `env` line in the `approvals` job.
- The `PLAN_REVIEWERS` repository variable, new, set in GitHub.
- ci-gates' requirement "Every PR behind a final PR was approved": two scenarios modified, five added.
- ADR-007's flow step 3, and ADR-008's gate row with the text under its table.
- `CLAUDE.md`'s tier table: the T2 row's Process. Every session loads `CLAUDE.md`, and `/plan-draft` and `/plan-review` take from it who a T2 plan goes to, so it has to match the gate.
- `CONTRIBUTING.md`: the tier table, step 2 of "How a change moves", and the `approvals` row in "Checks".
- `.claude/skills/plan-review/SKILL.md`: the line on where plans go.
- No Go, Python or console code, contract, schema, image or deploy changes.

**Plans in flight.** No other plan touches these files. Dependabot's #400 changes `ci.yml`, but only `mise-action`'s version, not the `approvals` job. Every merged plan PR of a change in flight was approved by `mthahzan`, except AURO-4's #124, approved only by `typeb-dev`. That one needs an approval from the list before AURO-4's final PR can pass. Of the open plan PRs, #387, #399 and #505 have Thahsan requested as reviewer. #513 and #514 have no reviewer requested yet, and each needs one from the list.

**People.** Kasun and Kishon have each been the only approver of a plan before, on #391 (AURO-153) and #113 (AURO-73). They aren't on the list, so the team hears about the change before its final PR merges.
