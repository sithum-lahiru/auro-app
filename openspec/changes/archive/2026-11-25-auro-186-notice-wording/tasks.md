# Tasks: AURO-186 warmer wording for the requester's Teams message

One PR, about 100 changed lines, committed on `AURO-186/piyal/NoticeWording`, then the final PR into `develop`. Group 4 runs after the final PR, on UAT. Its tasks stay unticked in the archive, and AURO-186 stays open in Plane until 4.2's result is on it.

## 0. Before code

- [x] 0.1 Thahsan approves the plan PR. Check: his approval is on the PR
- [x] 0.2 Piyal tells Kasun that the walkthrough's quoted message and "A deny" pass mark change, and that the release has to be on UAT before his acceptance reset. Check: the note is on AURO-123

## 1. The bot

- [x] 1.1 `tests/test_notice_card.py`: the approved and denied texts, no names for both outcomes, a resource with no `displayName`, the tool's name as written, and the countdown with the new sentence. Check: the rewritten tests fail against today's `notice_card.py`
- [x] 1.2 `notice_card.py`: the two lines for each outcome, the request as the person's, the tool's name in quotes as given, and the fallbacks for missing names. `_time_left` isn't touched. Check: `make check` passes

## 2. The walkthrough

- [x] 2.1 `demo/northwind/WALKTHROUGH.md`: the quoted message in "Pending, then approve", and the pass mark in "A deny". Check: each reads as design.md's table

## 3. Close

- [x] 3.1 `/self-review`, then the final PR into `develop`, to Thahsan, which archives this change and lists group 4 as running after the merge

## 4. UAT, after the final PR

- [ ] 4.1 Thahsan cuts the next UAT version with this change, Kasun points `auro-uat` at it, and Thahsan deploys, before Kasun's acceptance reset on Fri 27 Nov
- [ ] 4.2 Piyal, on UAT: Maya's approved and denied messages read as design.md's table, and what her Teams banner shows is noted. Check: the result is on AURO-186
- [ ] 4.3 Thahsan gives the cue cards and the recording brief the new words
