# Tasks: AURO-153 the Teams bot tries each of an approver's identities

One PR, about 60 changed lines, committed on `AURO-153/piyal/CardIdentities`, then the final PR into `develop`. Group 3 runs after the final PR, on UAT, as AURO-122's group 5 did. Its tasks stay unticked in the archive, and AURO-153 stays open in Plane until their results are on it.

## 0. Before code

- [ ] 0.1 The tech lead confirms the tier and names the frozen branch. Check: his answer is on the plan PR or on AURO-153, not only the plan PR's approval
- [ ] 0.2 Kasun confirms on UAT that Jordan holds two identities under the Entra issuer and that the test ID sorts first. Check: his answer is on AURO-153, as a yes or no, with no ID

## 1. The bot

- [x] 1.1 `notify.py`: `_object_ids`, and the loop in `_send` inside the one budget. Check: the four new unit tests fail before the change and pass after
- [x] 1.2 `tests/test_notify.py`: the four unit scenarios. Check: `make check` passes, and AURO-29's locked folder gives 22 passed, run by hand with design.md's command

## 2. Close

- [x] 2.1 `/self-review`, then the final PR into `develop`, which archives this change and lists group 3 as running after the merge

## 3. UAT, after the final PR

- [ ] 3.1 Piyal opens the twin PR to the frozen branch 0.1 named (ADR-003). Check: the two PRs' diffs of `python/teams-bot` are the same
- [ ] 3.2 The release, as design.md's rollout has it. Then Kasun re-runs AURO-123's task 4.3 as design.md's walkthrough. Check: its result is on AURO-153 and AURO-123
