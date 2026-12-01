# Tasks: AURO-198 agents keep Plane tickets current

One group of about 350 changed lines, committed on `AURO-198/thahsan/AgentTicketSync`, then the final PR into `develop`. A first draft was written before this plan, as commit `01cd746f` on the local branch `AURO-198/thahsan/AgentTicketSync-Work`. It's cherry-picked onto the feature branch once this plan merges, with the changes from the plan's review (#490) on top, and logged in `deviations.md`.

## 0. Before code

- [x] 0.1 A senior engineer approves the plan PR. Check: their approval is on the PR. Piyal approved #490 on 1 Dec, in round 2 at `ee98bff1`, and Thahsan merged it

## 1. The hook, the skill and the docs

- [x] 1.1 `guard-plane.sh` and `test-hooks.sh`, as design.md's hook section: `update` carries only `state`, `create` sets no priority, date or estimate, assignees and labels are only added, comments are internal with no `@[`, only known states, and no sprint or module writes. Check: `.claude/hooks/test-hooks.sh` passes, and each scenario marked "(unit test)" is a case in it, including an update carrying `assignees`, `labels` or an unknown field, and another project's id on an update, a comment and a link. 122 cases pass, each under the scenario it checks
- [x] 1.2 `.claude/skills/ticket-sync/SKILL.md`, as design.md's workflow section: Done at the final PR's merge with unticked tasks listed, the developer's word with no plan, a Build sub-ticket's branch as a link, text built only from the plan, branch names and PR links, new sub-tickets listed for the developer to add to the sprint, and a read-back after a failed write. Check: it reads right against design.md
- [x] 1.3 One step each in `plan-draft`, `plan-review`, `start-feature`, `tests-from-plan` and `self-review` that runs `/ticket-sync`. Check: each names the moment it runs and what moves, and `plan-review`'s covers an amendment's `-Plan` PR. `start-feature` names the branch link, and `plan-review` the Amend sub-ticket
- [x] 1.4 ADR-034, its row in `docs/adrs/README.md`, and the paragraphs in `CLAUDE.md` and `CONTRIBUTING.md`. Check: they agree with the skill and the hook
- [ ] 1.5 `make check`, `/self-review`, and the final PR into `develop`, which archives this change. Check: CI is green

## 2. Before the merge

- [ ] 2.1 Thahsan tells the team how it works, before the final PR merges, since a pull of `develop` turns it on. Check: the note is linked on AURO-198
- [ ] 2.2 The "(walkthrough)" scenarios, up to the final PR. Check: AURO-198's sub-tickets and their states in Plane after each step, and the AURO-192 and AURO-163 runs changing nothing. "The final merge" is read in Plane after the merge
