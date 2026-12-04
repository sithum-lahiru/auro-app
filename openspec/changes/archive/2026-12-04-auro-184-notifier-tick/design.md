# Design: AURO-184 a sturdier notifier tick

## Interfaces

No contract change. Inside `internal/approvals`, everything new is unexported except a test hook:

```go
// notifier.go
const (
	// lastTry is how long before a notice's window closes its last try is
	// held, when its backoff would land after that (AURO-184).
	lastTry = time.Minute
	// updatesWithin is how long the update pass starts updates for, from its
	// start, by the Service's clock (AURO-218).
	updatesWithin = 3 * time.Second
)

// errPanicked is a send that panicked. It backs off as a failed send does.
var errPanicked = errors.New("approvals: the send panicked")

// recovered calls one send, and turns a panic in it into errPanicked.
func recovered(send func() error) (err error)

// pass runs one of a tick's passes, and turns a panic in it into an error,
// logged as approvals.tick_failed with error_kind panic and the pass's name.
func (n *Notifier) pass(ctx context.Context, name string, run func(context.Context) error) (err error)

// export_test.go, package approvals
// SetWait sets n.after, the hook watch_internal_test.go already sets, so the
// external tests can make Run and Watch wait on wait. It adds no second hook.
func SetWait(n *Notifier, wait func(time.Duration) <-chan time.Time)
```

Log lines:
- `approvals.tick_failed` with `error_kind` `panic` gains `pass`: `cards`, `notices` or `updates`.
- `approvals.notify_failed`, `approvals.tell_failed` and `approvals.update_failed` can hold `error_kind` `panic`.
- `retry_in` is the time to the next try, so a held last try shows its real wait.
- A new `approvals.updates_deferred` holds `count`.

## Decisions

1. **Keep the connection when the tick's context ended.** `lock(ctx)` makes its own step context for `Ping`. If `Ping` fails and `ctx` itself has ended, it returns `ctx.Err()` and keeps `n.conn`. `Run` then returns, and `release()` unlocks at once, then closes. If the step's own 10 seconds ran out, or the connection failed, it gives the lock up, as today. When the context ended before the lock check, `Once` logs no `approvals.tick_failed`, because stopping isn't a failure. A cancel that lands later, mid-tick, still fails the step in flight, and that step logs its `approvals.tick_failed` as it does today (`notifier.go:176`, `:205`, `:237`, `:264`). The ticket's other option was to unlock before closing. That doesn't help: an unlock on a failed connection can't reach the server, and one on a healthy connection is already what `release()` does.
2. **The lock test parks the first notifier.** The takeover subtest gives the first notifier a wait that never fires, through `SetWait`, which sets the notifier's existing `after` field. Its `Run` ticks once, then waits, and the test cancels it there, with no tick in flight. `release()` unlocks before `Run` returns, so the second notifier's `Once` takes the lock with nothing left to chance. A new subtest covers decision 1 directly: a held lock, then `Once` with an ended context. `pg_locks` still shows the same session holding it, and the next `Once` holds it without logging `approvals.notifier_lock`.
3. **A panicking send is a failed send.** `send`, `tell` and `update` call the channel through `recovered`. A panic backs off as any failure does, logged with `error_kind` `panic`, and the pass goes on to the next item. The panic's value is never logged or returned (ADR-022).
4. **Each pass recovers on its own.** `tick` runs the cards, notices and updates through `pass`. A panic outside a send, such as in `Channel()` or a database step, ends only that pass. The passes after it still run, as they already do after a failed pass, and the tick returns the first error. `Expire` stays under the tick's own `recover`, so a panic there still ends the tick, as its failure does.
5. **A notice's last try is held one minute before its window closes.** After a failed tell, `nextTry` gives the next try's time. If that's after `DecidedAt + RetryWindow - lastTry`, and now is before that minute, the next try moves to that minute. The wait isn't changed. So if that try fails too, the next is due after the window, and it isn't sent. With the bot down from T, the tries are at 0, 3, 9, 21, 45, 93, 189, 381, 681 and 840 seconds, the last at T+14:00. The bot's message then says "within a minute" (`teams-bot`'s "a late message keeps its countdown"). Cards and updates have no such window, so their backoff is unchanged.
6. **The update pass stops at 3 seconds.** `updates` notes the Service's clock as it starts. Before each `UpdateCard` call after the pass's first, it stops once 3 seconds have passed. A row skipped for its backoff, or past its window, makes no call, so it doesn't use up the first. So a tick with any update due and not backing off sends at least one, however slow the `DueUpdates` read was. The rest stay due: `DueUpdates` reads them again on the next tick, in `closed_at` order, with their backoffs as they were. The pass logs one `approvals.updates_deferred` line, holding the count it didn't reach. When sends are quick, every due update still goes out in the first tick.

## Test strategy

T1, so there are no locked tests. Each "(unit test)" scenario in the delta is a test against Postgres in `internal/approvals`:

- **The lock:** the rewritten takeover subtest, and "a tick whose context ended keeps the lock". `go test -count=50 -run TestOneNotifierHoldsTheLock ./internal/approvals/` passes, and so does CI.
- **Panics:** "a tick recovers from a panic" changes, because a panicking `Send` is now a failed send. The first `Once` returns no error and logs `approvals.notify_failed` with `error_kind` `panic`, and the card goes again 3 seconds later. New tests cover a card that always panics beside a second card and a notice, and a `Channel()` that panics.
- **The last try:** the bot is down from T until T+11:22, and the notice goes at T+14:00. Another test keeps it down for all 15 minutes. "the backoff" (3, 6, 12, 24 and 48 seconds) passes unchanged.
- **The deadline:** ten due updates with 8 seconds each, then with none.

The locked suites of AURO-28, AURO-163 and AURO-193 run unchanged.

By hand on `make up`: stop the bot, have Jordan approve Maya's approval, and start the bot 12 minutes later. Maya's notice arrives at about T+14:00.

## Non-functional requirements

- **Performance:** a tick's update pass now starts no update after 3 seconds, so it ends within 3 seconds plus one update and its record, where it had no bound. The other passes don't change.
- **Security:** N/A. The lock still lets one notifier tick. A stopping one only gives it up sooner.
- **Accessibility:** N/A.
- **Privacy:** the new log attributes are a pass's name, a kind and a count. A panic's value is never logged (ADR-022).

## Rollout and rollback

Registry image only. It merges after Friday 4 Dec's cut, and reaches UAT in the first cut after it. Rollback is reverting the squash commit. There's no data or config to undo.

## Observability

Within the hour on UAT, after the cut that carries it:
- A console decision on a seeded approval still updates the card and tells Maya within a tick.
- `approvals.tick_failed` with `error_kind` `panic` names its `pass`.
- `notify_failed`, `tell_failed` or `update_failed` with `error_kind` `panic` means a channel client panicked on one item.
- `approvals.updates_deferred` means the update pass hit its deadline.

## Risks

- **A send that panics after the bot took it** is sent again after its backoff, as a timed-out send is today. The bot sends a card or a notice only once, however often it's posted (`teams-bot`'s "sent twice"), unless it has restarted since. An update posted again changes the card again, to the same outcome (`cmd/registry/README.md`).
- **A slow `DueUpdates` read** can use up the 3 seconds before any update starts. Decision 6 always starts the pass's first `UpdateCard` call, and a row skipped for its backoff doesn't count as it, so the pass can't stall.
- **A cancel that interrupts a `Ping` in flight.** pgx then closes the connection itself, so decision 1 can't keep it. With a context that had already ended, `Ping` returns before it touches the connection (pgx v5.13.0, `pgconn.go:1285-1291`), so only this narrower case is left. Postgres then ends the session, so the other replica takes the lock a tick later at most, and two notifiers never hold it at once (Thahsan, #541).

## Stop and amend, specific to this plan

- The lock fix needs `Run`, `release()` or the registry's shutdown to change beyond decision 1.
- A locked test of AURO-28, AURO-163 or AURO-193 fails.

## I'm not sure about

Kasun's open points, with Thahsan's answers from #541:

- **The card and notice passes have no deadline either.** A hung Teams holds a tick for up to 10 seconds per card. AURO-218 left them out as higher-priority work, so this plan does too. Answer: agreed, leave them out. They're worth a ticket of their own after the demo, F1, which task 0.4 files.
- **A cancel that lands mid-`Ping`.** Decision 1 keeps the connection when the context ended. But if the cancel interrupts `Ping` in flight, pgx may close the connection itself, and the lock is then freed only when the session ends. Answer: accept it. A context that had already ended never reaches the connection, so only a cancel during a `Ping` is left, and it costs a tick at most. It's under Risks.
- **The lock test's shape.** It parks the first notifier with a wait that never fires, through a new `export_test.go`, rather than racing a real timer. So decision 1's path is tested in its own subtest, not in the takeover one. Answer: good, as long as `SetWait` sets the existing `after` field rather than adding a second hook. It does (Interfaces).
- **The deadline uses the Service's clock.** The update pass measures its 3 seconds that way, so tests can move it, as every other window in the notifier does. In production that's the wall clock. Answer: fine, that's how every other window in the notifier is measured.
