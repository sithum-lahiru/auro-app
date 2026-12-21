# Tasks: AURO-275 sprints, modules and labels

One group of about 150 changed lines, committed on `AURO-275/thahsan/SprintsAndLabels`, then the final PR into `develop`. The skill and doc edits were drafted alongside this plan, uncommitted. They go on the feature branch once this plan merges, and `deviations.md` logs that.

## 0. Before code

- [x] 0.1 A plan reviewer approves the plan PR. Check: their approval is on the PR

## 1. The hook, the skill and the docs

- [x] 1.1 Thahsan edits `guard-plane.sh` and `test-hooks.sh` himself, as design.md's hook section describes. Check: `.claude/hooks/test-hooks.sh` passes, with a case for each "(unit test)" scenario
- [x] 1.2 `.claude/skills/ticket-sync/SKILL.md`, as design.md's workflow section describes. Check: it reads right against design.md
- [x] 1.3 A phrase each in `plan-draft`, `plan-review` and `start-feature`, where they say which sub-ticket the sync creates. Check: each says it goes in the ticket's sprint and modules
- [x] 1.4 ADR-034 and the Plane paragraph in `CONTRIBUTING.md`. Check: they agree with the skill and the hook
- [ ] 1.5 `make check`, `/self-review`, and the final PR into `develop`, which archives this change. Check: CI is green

## 2. Before the merge

- [x] 2.1 Thahsan tells the team what changes, since a pull of `develop` turns it on. Check: the note is linked on AURO-275
- [ ] 2.2 The "(walkthrough)" scenarios. Check: the sub-tickets' sprints, modules and labels in Plane after each step
