# Tasks: AURO-254 a deadline on the notifier's card pass

About 200 changed lines, so direct commits on `AURO-254/kasun/CardPassDeadline`, then one final PR into `develop`. AURO-74 and L-001 are both on `develop` (9 Dec), so nothing waits on them.

## 0. Before code

- [x] 0.1 Thahsan approves the plan PR, opened after the 8 Dec demo, and answers "I'm not sure about". Check: his approval is on the PR

## 1. The card pass

- [x] 1.1 `passDeadline`, holding its pass's budget, and `cardsWithin` (design.md, decision 2): `updates` moves onto the helper with `updatesWithin`, unchanged. Check: `TestNotifierUpdates`' deadline subtests and `TestUpdateDeadlineGuards` pass unchanged
- [x] 1.2 `send` reports whether it called the Sender, and `cards` stops at `cardsWithin` with `approvals.cards_deferred` (decisions 2 to 4). Then the delta's four scenarios as unit tests, each guard checked by taking it out. Check: they pass, and `TestNotifierSends` and `TestNotifierPanics` pass unchanged
- [x] 1.3 `cmd/registry/README.md`:
  - The notifier bullet says the card pass stops at 20 seconds and the update pass at 3, and the notice pass doesn't stop, with why.
  - The log table gains `approvals.cards_deferred`.
  - The "A stalled notifier" paragraph says that a slow bot now shows as `cards_deferred` and `updates_deferred` on every tick. It also says that a tick runs past a minute only with notices due to a slow bot, or when the notifier has stopped.

  Check: the section states each, and the table lists the line

## 2. Close

- [x] 2.1 `make check` is green, and the locked suites of AURO-28, AURO-163 and AURO-193 pass locally
- [ ] 2.2 `/self-review`, then the final PR into `develop`, which archives this change. Done when Thahsan has squash-merged it
