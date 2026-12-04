Tier: T1

# AURO-184: a sturdier notifier tick

Plane: AURO-184, with AURO-218 folded in at Thahsan's request (3 Dec). Author: Kasun (`kasun`). Reviewer: Thahsan. It merges after Friday 4 Dec's UAT cut, not before.

## Problem

The registry's notifier (`internal/approvals/notifier.go`) ticks every 3 seconds on the one replica that holds its advisory lock. Each tick first expires overdue approvals, then sends cards, notices and card updates, in that order. The reviews of #418 (AURO-163) and #504 (AURO-193) left four faults in it. None showed in Demo 1, which has one card and one notice.

1. **A stopping notifier can keep its lock.** If `Run`'s context ends as a tick starts, `lock()`'s `Ping` fails, and `lock()` closes the connection without unlocking (`notifier.go:414-419`). Postgres frees a session's advisory lock only once that backend exits, and `release()` then finds no connection to unlock. So another replica can briefly find the lock still held. In a failover that delays the takeover by one tick. It also makes `TestOneNotifierHoldsTheLock` flaky: it failed 2 of 4 CI runs on `AURO-163/mthahzan/NotifyRequester-Registry`.
2. **One panic stops more than its own work.** One `recover` covers the whole tick (`:166-171`), and a panicking send sets no backoff. A card whose `Send` always panics ends every tick in the card pass. Then no card after it, no notice and no update is ever sent, and Maya's notice ages out unsent. AURO-193's update pass has the same exposure.
3. **A notice's backoff can skip its last chance.** Notices use the cards' backoff: 3 seconds, doubling up to 5 minutes (`nextTry`, `:383`). With the bot down from the decision, tries go at 0, 3, 9, 21, 45, 93, 189, 381 and 681 seconds. The next would be at 981, past the 900-second window, so a bot that's back at 11m22s is never tried.
4. **The update pass has no deadline (AURO-218).** It sends each due update in turn, each allowed 10 seconds. When Teams hangs on card edits, k due updates hold the tick for about 8k seconds, and expiry, new cards and notices all wait. No decision goes wrong, because `Decide` checks `expires_at` itself (`decide.go:79`).

Tier T1: a background job in the registry, not on the request path, with no contract, schema or endpoint change. The new behaviour is in four added requirements, and all their scenarios are unit tests. Two current requirements change one sentence each, and keep every scenario word for word. The locked scenarios of AURO-28, AURO-163 and AURO-193 still hold, and their suites run unchanged.

## What changes

- **The lock.** A tick whose context has ended leaves the lock's connection alone, so `release()` unlocks it before `Run` returns. A `Ping` that fails for any other reason still gives the lock up, and so does one that runs out its own 10 seconds.
- **Panics.** Each send recovers its own panic. The panic counts as a failed send: it backs off, logged with `error_kind` `panic`. Each pass, for cards, notices and updates, also recovers on its own, so the passes after it still run, and the tick returns the first error.
- **A notice's last try.** If a retry would land after one minute before the window closes, it's held at that minute, T+14:00, once. Cards and updates keep their backoff.
- **The update pass's deadline.** 3 seconds from the pass's start, by the Service's clock. After that, no update starts in that tick, and the rest stay due for the next, with no backoff and no `approvals.update_failed` line. An update already in flight finishes within its own 10 seconds.
- **`cmd/registry/README.md`.** Its notifier section and log table say each of these.

## Non-goals

- A deadline on the card and notice passes. That's F1, a ticket of its own after the demo (task 0.4).
- Sending in parallel. Changing the tick's schedule, the cards' or updates' backoff, the bot, the contract or the database.

## Blast radius

| Kind | Touched |
|---|---|
| Go | `internal/approvals/notifier.go`. Tests in `notifier_lock_test.go`, `notifier_test.go`, `notice_test.go` and `update_test.go`, and a new `export_test.go` |
| Docs | `cmd/registry/README.md`: the notifier section and its log table |
| Specs | `approvals`: four requirements added. "The notifier tells the person while asking again still works" and "The notifier updates each card once its approval closes" modified, one sentence each, with their scenarios unchanged |
| Contracts, tables, endpoints, jobs, flags | None |

Clashes: no other plan touches `notifier.go`. AURO-238's `-Registry` (Kishon) edits `approvals.go`, `decide.go`, `open.go` and the queries in the same package. AURO-148's plan (Kishon) sends fewer cards per approval, without changing the notifier.
