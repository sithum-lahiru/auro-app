# ADR-007: Adopt Plan Driven Development

## Status

Accepted

## Date

2026-10-30

## Context

Three of the five engineers are new to this stack, so building the wrong thing is a bigger risk than typing speed. A plan is cheaper to review than a diff, and it's where the tech lead's time counts most.

## Decision

Every non-trivial ticket starts as a plan in the repo. People approve the plan before code is written. The developer then builds it with AI assistance, and independent agents check the result (ADR-008). Auro is the pilot for this process.

### Tiers

| Tier | Scope | Process |
|---|---|---|
| T0 | Typos, copy, small config. Reversible. A change to anything a locked scenario spells out isn't T0. On `develop`, go up a tier and add a delta for the scenario. In a plan in flight, agree it with that plan's owner first | No plan. CI gates and one reviewer |
| T1 | Bounded change with no contract, schema or request-path change | One-screen plan, approved asynchronously by one reviewer |
| T2 | Anything on the request path, or any change to a contract or schema | Full plan, reviewed against the checklist, with locked tests |

The tier is set on the Plane ticket and repeated in `proposal.md`, where CI reads it. Any reviewer can challenge it, and when in doubt we go up a tier.

### Plans

Plans use OpenSpec from day one. Each change lives in `openspec/changes/<ticket>-<slug>/`:

| File | Holds |
|---|---|
| `proposal.md` | Problem, non-goals, blast radius |
| `design.md` | Interfaces, data changes, test strategy, non-functional requirements, rollout and rollback, observability, risks, "I'm not sure about" |
| `specs/` | Acceptance criteria, as changes to the current specs |
| `tasks.md` | Implementation steps |
| `deviations.md` | The deviation log |

- Interfaces are a TypeSpec or `.proto` diff, not prose.
- "I'm not sure about" is required. An empty one is a warning sign.
- ADRs record why, specs record what the system does now, and plans record what one change will do.

### Flow

1. The developer creates a feature branch from `develop`, then a plan branch from it, named `<ticket>/<dev>/<Description>-Plan`.
2. The developer drafts the plan with AI and opens a plan PR into the feature branch. Collaboration happens on that PR.
3. The reviewer checks it against the checklist, with a 30-minute timebox. Plans go to a plan reviewer, an account in the `PLAN_REVIEWERS` repository variable. T2 plans go to the tech lead, or to another plan reviewer when the tech lead opened the plan PR. Longer debates move to a call.
4. The approved plan merges into the feature branch. The name on the plan owns the outcome.
5. The developer merges `develop` into the feature branch and starts implementing. Small work is committed directly on the feature branch. Large work uses stacked sub PRs (ADR-003).
6. The final PR into `develop` archives the change, which updates `openspec/specs/`.

An approved plan changes only through another `-Plan` PR into the feature branch. The plan and code reach `develop` and release branches as one commit.

**Plan checklist:** Is the problem clear, and why now? Are non-goals explicit? Is any contract or schema change exact? Can every acceptance criterion be tested by a machine or a scripted walkthrough? Is rollback written down? What breaks if this is wrong, and how would we know within an hour? Does the blast radius clash with another plan in flight? Is the tier right?

Plans in flight live on feature branches, not on `develop`, so the `plan-review` skill compares blast radius across open feature branches.

### Merging

A merge needs all gates green and one approval from someone who isn't the author. Agents never merge.

- On a plan PR, the reviewer uses the checklist.
- On a sub PR, the reviewer reads the code.
- On a final PR with no sub PRs, the reviewer reads the code.
- On a final PR after sub PRs, the reviewer checks the feature against its plan and the agent reports, without rereading every line.

### Deviations

| Severity | Meaning | What happens |
|---|---|---|
| Low | An internal detail differs | Log it |
| Medium | Behaviour differs, within the plan's intent | Log it, and the reviewer confirms it on the PR |
| High | It hits the stop-and-amend list | Stop, amend the plan by plan PR, and continue after approval |

**Stop-and-amend list:**

- A new dependency.
- A schema or public interface change that isn't in the plan.
- A change to auth or personal-information handling that isn't in the plan.
- A change that deletes data.
- Work that has grown beyond the plan's scope.

### PR size

A sub PR, or a final PR with no sub PRs, stays under 600 changed lines, excluding generated files and lockfiles. This is a starting value. Larger work is split into stacked sub PRs with `gh stack`, foundations first, such as schema, then API, then UI. Each sub PR must build and pass its checks on its own. Splitting doesn't need a plan amendment. A final PR after sub PRs has no cap.

### Work in progress

Each engineer has one plan in implementation, and at most two approved plans queued.

### Rollout

| When | What we turn on |
|---|---|
| Sprint 0 | Tiers, plan template, plan PRs, stop-and-amend list, deviation log, AI-assist norms |
| Sprint 1 | Fidelity and adversarial agents in `/review-pr` on final PRs, and locked tests on T2 |
| Sprint 2 | Review packet, walkthrough scripts, coverage on changed lines |
| Sprints 3 and 4 | Mutation testing on the policy engine |

### Review

A-006 tracks plan revision rate, deviations per plan, plan-to-merge lead time, escaped defects, agent findings acted on, review time per T2 PR, and cost per ticket. At the start of Sprint 2 we decide what to keep, change or stop.

## Overrides

- Ticket A-006: adds these metrics.
- Sprint plan, ways of working: the spec step becomes the plan PR.

## Rationale

Tiers keep the ceremony proportionate, and the narrow T2 definition stops most tickets needing the full process. Keeping the plan and code on one feature branch gives one commit per ticket, and an abandoned plan never reaches `develop`. Stacked PRs keep large features reviewable without blocking the developer on each merge. OpenSpec's folders give us a living description of the system as well as a history of changes, and adopting the layout later would mean moving plans. OpenSpec has no gates of its own and puts plan and code in one PR, so the plan-first PR is our addition.

## Consequences

- Wrong approaches are caught before they cost days, and writing plans helps new people learn the system.
- The process costs time in a sprint with no slack. Our rough estimate is 5 to 8 points in Sprint 1, even with most plans written in Sprint 0.
- Each planned ticket has a feature branch and at least two PRs, and large ones add a stack.
- Plans in flight aren't visible on `develop`, so finding clashes depends on the `plan-review` skill.
- Developers need to learn stacked PRs, which is new for most of the team.
- The tech lead's review time moves toward plans.
- Before client work uses this process, Type B needs contract language on AI tooling, a liability position and a per-tier token budget.

## Alternatives Considered

- The full pipeline on every ticket from day one: rejected, because the tooling doesn't exist yet and the overhead would take a quarter to a third of Sprint 1.
- Plan and code in one PR, OpenSpec's default: rejected, because the plan's value is in review before code exists.
- Merging plans to `develop` before implementation: rejected, because each ticket would become two commits to cherry-pick, and abandoned plans would stay on `develop`.
- A custom plan layout: rejected, because OpenSpec already gives us one.
