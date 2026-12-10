Tier: T1

# AURO-254: a deadline on the notifier's card pass

Plane: AURO-254, F1 from Thahsan's review of #541 (AURO-184). Author: Kasun (`kasun`). Reviewer: Thahsan. Drafted on 7 Dec, as Thahsan asked, to fill the gap while L-001 waits for AURO-74. The plan PR opens after the 8 Dec demo. Once AURO-74 is on `develop`, this is put down and L-001 comes first.

## The ticket's question: do the card and notice passes need a deadline?

**The notice pass: no.** Only a little work can ever be due in it. A notice is due only for an approval that acted for a person, only while unsent, and only for 15 minutes after the decision (`RetryWindow`, `DueNotices`). So the window drains what's due. A slow notice pass delays only the update pass, which has its own deadline, and the next tick.

**The card pass: yes.** A card stays due until it's sent or its approval closes, and `DueCards` returns every one. An approval closes when it's decided or at its gate's `@expires`, a day in the Privacy Act starter (`@expires("1d")`), and a client's own gate can set longer. While Teams hangs, each send fails after the bot's 8 seconds, and the registry waits up to 10. So n cards whose backoff has run out hold one tick for about 8n seconds.

The backoff caps at 5 minutes. With about 40 due cards (8 × 40 = 320 s, more than 300), the card pass is still running when the first of them is due again. The tick then hardly ever finishes:
- the notices get a turn once every few minutes, and can age out of their 15 minutes
- expiry runs late
- `approvals.notifier_stalled` fires

A deadline costs nothing when sends are quick. When they're slow, the bot gets somewhat fewer a minute. A tick starts sends for 20 seconds, which at 8 seconds each is three cards. It then runs the notices and the updates, and `Run` waits 3 seconds before the next tick. So three cards go out about every 27 seconds or more, where today one goes out every 8. In exchange, the other passes get their turn every tick.

## What changes

- **The card pass stops at a deadline of its own, 20 seconds.** Once 20 seconds by the Service's clock have passed since it began, no more sends start. The pass's first `Send` call always starts, and a card skipped for its backoff makes no call.
- **The cards it doesn't reach** stay due for the next tick, in `DueCards`' order: oldest request first, then id. They get no backoff and no `approvals.notify_failed` line. The pass logs one `approvals.cards_deferred` line with their count.
- **One helper, two budgets.** The card pass gets `cardsWithin`, 20 seconds, and the update pass keeps `updatesWithin`, 3 seconds. One helper checks both. A card asks for a decision, and an update only changes how a card looks, so a card gets longer (Thahsan, #586).
- **The notice pass is unchanged.** design.md, decision 1, says why.
- **`cmd/registry/README.md`:** the notifier bullet, the log table and the stalled-notifier paragraph.

## Non-goals

- A deadline on the notice pass.
- Changing the update pass's 3 seconds, the backoff, the order of the passes, the bot, the contract or the database.
- Sending in parallel.

## Blast radius

| Kind | Touched |
|---|---|
| Go | `internal/approvals/notifier.go`, and tests in `internal/approvals` |
| Docs | `cmd/registry/README.md`: the notifier bullet, the log table and the stalled-notifier paragraph |
| Specs | `approvals`: one requirement added, and "The notifier sends each approver one card" modified by one sentence, with its scenarios unchanged |
| Contracts, tables, endpoints, jobs, flags | None |

Tier T1: a background job in the registry, not on the request path, with no contract or schema change. The new scenarios are unit tests, and the locked scenarios of AURO-28, AURO-163 and AURO-193 still hold.

Clashes: none. AURO-74 and L-001 don't touch `internal/approvals`. AURO-64's old `-Seed` branch touches `approvals.go` and the queries, but not `notifier.go`.
