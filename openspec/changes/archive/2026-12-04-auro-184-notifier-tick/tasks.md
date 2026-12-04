# Tasks: AURO-184 a sturdier notifier tick

About 400 changed lines, so direct commits on `AURO-184/kasun/NotifierTick`, then one final PR into `develop` after Friday 4 Dec's UAT cut.

## 0. Before code

- [x] 0.1 Thahsan approves the plan PR, and answers "I'm not sure about". Check: his approval is on the PR. Done 4 Dec: #541, round 2
- [x] 0.2 In Plane, relate AURO-218 to AURO-184, and comment on AURO-218 that it's planned under AURO-184. Kasun does it. Check: AURO-218 links AURO-184. Done 4 Dec
- [x] 0.3 A baseline for item 1: on `develop`, in WSL as CI runs, `go test -count=50 -run TestOneNotifierHoldsTheLock ./internal/approvals/`. Check: `deviations.md` holds how many of the 50 failed. Done 4 Dec: 0 of 50
- [x] 0.4 F1: a ticket for deadlines on the card and notice passes, after the demo (Thahsan, #541), linked on AURO-184. Kasun raises it. Check: AURO-184 links it. Done 4 Dec: AURO-254, related to AURO-184

## 1. The notifier

- [x] 1.1 The lock (decisions 1 and 2): `lock(ctx)` keeps the connection when the tick's context ended, `Once` logs nothing for it, and `export_test.go` adds `SetWait`. Then the rewritten takeover subtest, and "a tick whose context ended keeps the lock". Check: `go test -count=50 -run TestOneNotifierHoldsTheLock ./internal/approvals/` passes in WSL
- [x] 1.2 Panics (decisions 3 and 4): `recovered` in `send`, `tell` and `update`, `pass` around the three passes, and `error_kind` `panic` in `failure`. Change "a tick recovers from a panic" to the new behaviour, and add the delta's two panic scenarios. Check: they pass, and "a failed card pass" and "a failed notice pass before the updates" pass unchanged
- [x] 1.3 A notice's last try (decision 5), with `retry_in` as the time to the next try. Check: the two last-try scenarios pass, and "the backoff, while cards are sent on the same ticks" and "the updates' backoff" pass unchanged
- [x] 1.4 The update pass's deadline (decision 6) and `approvals.updates_deferred`. Check: "Teams is slow" and "Teams is quick" pass
- [x] 1.5 `cmd/registry/README.md`: the notifier section says each pass recovers on its own, a panicking send backs off, a notice's last try is held at T+14:00, and the update pass stops after 3 seconds. The log table gains `approvals.updates_deferred`. Check: the section states each, and the table lists the new line

## 2. Close

- [x] 2.1 `make check` is green, and the locked suites of AURO-28, AURO-163 and AURO-193 pass locally
- [x] 2.2 By hand on `make up`: stop the bot, have Jordan approve Maya's approval, and start the bot 12 minutes later. Check: Maya's notice arrives at about T+14:00, and the registry logs one `approvals.told` line for it
- [ ] 2.3 `/self-review`, then the final PR into `develop`, after Friday 4 Dec's cut, which archives this change. Done when Thahsan has squash-merged it
