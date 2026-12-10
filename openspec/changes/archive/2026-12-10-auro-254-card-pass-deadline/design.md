# Design: AURO-254 a deadline on the notifier's card pass

## Interfaces

No contract change. Inside `internal/approvals`, all unexported:

```go
// notifier.go
const (
	// cardsWithin is how long the card pass starts sends for, from its start,
	// by the Service's clock. A card asks for a decision, so it gets longer
	// than an update, but a hung bot still can't hold expiry and the notices
	// for more than about 30 seconds a tick (AURO-254).
	cardsWithin = 20 * time.Second
	// updatesWithin is unchanged, at 3 seconds (AURO-218).
)

// passDeadline stops a pass once its budget has passed since it began, but
// only after its first call: a card or update skipped for its backoff makes
// no call, so a slow read can't stop every send (AURO-184, AURO-254).
type passDeadline struct {
	start  time.Time
	within time.Duration // cardsWithin or updatesWithin
	called bool
}

func (d *passDeadline) reached(now time.Time) bool

// send now reports whether it called the Sender, as update does.
func (n *Notifier) send(ctx context.Context, c Card) (called bool)
```

There's one new log line, `approvals.cards_deferred`, holding `count`.

## Decisions

1. **The notice pass gets no deadline.**
   - Its due work is bounded: unsent notices from the last 15 minutes, for approvals that acted for a person. So the window drains it.
   - Cutting it short could only delay a notice past its window, which is the one harm the pass exists to avoid.
   - A long notice pass delays only the update pass, which already stops at its deadline, and the next tick.
2. **The card pass gets a deadline of its own, 20 seconds.**
   - `cards` notes the Service's clock as it starts, before `Claim`.
   - Before each `Send` after the pass's first call, it stops once `cardsWithin` has passed, logs `approvals.cards_deferred` with the count it didn't reach, and returns.
   - Why 20 seconds, not the update pass's 3: a card asks for a decision, and an update only changes how a card looks (Thahsan, #586).
     - When sends are slow, 20 seconds starts three 8-second sends a tick, where 3 seconds would start one.
     - A hung bot holds the card pass for at most 30 seconds: 20, plus one send's `sendWithin`. So a hung tick with no notice due still ends inside the 60-second stall line, and well inside the 5-minute backoff.
   - `updates` moves onto the same `passDeadline`, with `updatesWithin`. Its behaviour, its tests and its log line don't change.
3. **`send` reports whether it called the Sender,** as `update` does. A card skipped for its backoff returns `false` before any call. So it doesn't use up the first call, and a slow `Claim` can't stop the pass from sending anything. A `Send` that panics still counts as a call: AURO-184's `recovered` turns the panic into a failed send, which backs off. `stepWithin` caps `Claim` at 10 seconds, so today a slow `Claim` alone can't use up the cards' 20. The guard is the helper's, though, and the update pass needs it.
4. **What a deferred card does next.**
   - `Claim` reads it again on the next tick, and `DueCards` orders by `requested_at, id`, so the oldest request still goes first.
   - Its backoff is untouched.
   - A card at the head that always fails backs off after its first try, so it can't take the first call every tick.

## Test strategy

T1, so there are no locked tests. Unit tests against Postgres in `internal/approvals`, one per "(unit test)" scenario in the delta, as AURO-184's update tests do:
- **"Teams is slow for cards":** ten cards at 8 seconds each go out three a tick, oldest first, with `cards_deferred` counting 7 then 4, and no `notify_failed` line.
- **"Teams is quick for cards":** all ten go out in one tick.
- **The two guards,** each shown to fail without its guard:
  - a slow `Claim`, faked by moving the clock 21 seconds in the Sender's `Channel()`, still sends one card
  - a card in backoff isn't the first call. Its backoff is 24 seconds, after four failed sends, so it outlasts that 21-second read
- **Unchanged:** `TestNotifierUpdates`' deadline tests and `TestUpdateDeadlineGuards` pass as they are. The locked suites of AURO-28, AURO-163 and AURO-193 run unchanged. Their clocks don't move during a tick, so no card is deferred there.

There's no by-hand walk. Nothing a person sees changes unless Teams hangs, and the unit tests drive that with the fake clock.

## Non-functional requirements

- **Performance:** a tick's card pass now starts no send after 20 seconds, so it ends within 20 seconds plus one send and its record. A burst of new approvals with quick sends spills into the next tick only past what fits in 20 seconds.
- **Security:** N/A. The lock, the approvals and who's sent what don't change.
- **Accessibility:** N/A.
- **Privacy:** the new line holds a count only (ADR-022).

## Rollout and rollback

Registry image only. It reaches UAT in the first cut after it merges. Rollback is reverting the squash commit. There's no data or config to undo.

## Observability

`approvals.cards_deferred` on every tick means the bot is slow to send cards. Its `notify_failed` lines, with `error_kind` `timeout` or `status` 502, say why. Within the hour on UAT after a cut, a card sent to Jordan still arrives within a tick.

## Risks

- **`approvals.notifier_stalled` fires less.** With both passes cut short, a tick during a Teams hang ends within about 45 seconds unless notices are due, so the stall line can fire only when they are. The signal of a hung bot is then the `*_failed` timeout lines, with `cards_deferred` and `updates_deferred` on every tick. Task 1.3 says so in the README's stalled-notifier paragraph.
- **Slow but working sends arrive later.** At 8 seconds a send, three cards go out a tick. The notices and the updates run next, and `Run` waits 3 seconds after each tick (`notifier.go`). So 20 cards' last arrives after about 180 seconds, rather than 160 with no deadline, and after about 226 if an update is due every tick. A card waits up to a day, so that's accepted (Thahsan, #586).
- **A burst of quick sends spreads over ticks** once it passes 20 seconds of sends, and each extra tick adds `Run`'s 3-second wait. For example, 200 new approvals' cards at 0.3 seconds a send take three ticks, about 66 seconds, rather than 60 in one.

## Stop and amend, specific to this plan

- A locked test of AURO-28, AURO-163 or AURO-193 fails.
- The notice pass turns out to need a deadline after all.

## I'm not sure about

Kasun's open points, for Thahsan:

- **The stall alarm fires less.** Ticks stay short during a Teams hang, so `approvals.notifier_stalled` may never fire. The signal becomes the `notify_failed` timeout lines and `cards_deferred`.
- **The threshold of about 40 cards** is worked out from the bot's 8-second budget and the 5-minute backoff cap, not measured. We've never seen a real Teams hang.
- **20 seconds for cards** is worked out, not measured: three 8-second sends a tick, and a hung tick that stays under the stall line. It replaced one 3-second budget shared with the update pass, after Thahsan's question on #586, so `updatesWithin` keeps its name. Its check still moves into the helper, which touches code you've just reviewed.
- **`Claim` counts toward the card pass's budget.** The budget starts before `Claim`, which also inserts missing card rows, as the update pass's starts before `DueUpdates`. A slow `Claim` still sends one card.
