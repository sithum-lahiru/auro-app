## ADDED Requirements

### Requirement: A stopping notifier gives its lock up at once

When `Run`'s context ends, the `Notifier` SHALL release the advisory lock before `Run` returns, so another notifier's next tick can take it. A tick that starts after its context has ended SHALL keep the lock's connection, and SHALL log no `approvals.tick_failed` line. A lock whose connection fails, or whose check takes over 10 seconds, SHALL still be given up.

#### Scenario: the second takes over (unit test)

- **GIVEN** two notifiers on one database, the first running and waiting between ticks
- **WHEN** the first is stopped, and the second runs one tick
- **THEN** the second holds the lock, in each of 50 runs

#### Scenario: a tick whose context ended keeps the lock (unit test)

- **GIVEN** a notifier that holds the lock
- **WHEN** it runs one tick with a context that has ended, then one with a live context
- **THEN** the first returns the context's error and logs no `approvals.tick_failed` line, the same session holds the lock throughout, and the second holds it with no `approvals.notifier_lock` line

### Requirement: A panic stops only its own send or its own pass

A panic in one `Send`, `Tell` or `UpdateCard` SHALL count as a failed send. It SHALL back off as a failed send does, logged with `error_kind` `panic`, and the pass SHALL go on to the next item. A panic elsewhere in the card, notice or update pass SHALL end only that pass, logged as `approvals.tick_failed` with `error_kind` `panic` and the pass's name, and the passes after it SHALL still run. The tick SHALL return the first error. No line SHALL hold the panic's value.

#### Scenario: a card that always panics (unit test)

- **GIVEN** two open approvals, and Maya's approval approved by Jordan
- **WHEN** the `Sender` panics on every send of the first approval's card, and the notifier runs one tick
- **THEN** the second approval's card and Maya's notice are sent, the tick returns no error, and one `approvals.notify_failed` line holds the first card's notification id and `error_kind` `panic`
- **AND** once the clock moves 3 seconds, the next tick tries the first card again

#### Scenario: a pass that panics (unit test)

- **WHEN** the `Sender`'s `Channel` panics while Maya's notice and a card's update are due, and the notifier runs one tick
- **THEN** the notice and the update are sent, the tick returns an error, and one `approvals.tick_failed` line holds `error_kind` `panic` and `pass` `cards`

### Requirement: A notice's last try falls inside its window

When a failed notice's next try would fall after one minute before its window closes, `RetryWindow` after the decision, the notifier SHALL try it once more at that minute instead. Cards and card updates SHALL keep their backoff.

#### Scenario: the bot comes back late (unit test)

- **GIVEN** Jordan approves Maya's approval at time T, and the stub answers every notice with 500 until T plus 11 minutes 22 seconds, then with 200
- **WHEN** the notifier ticks every 3 seconds until T plus 15 minutes
- **THEN** the stub received tries at T plus 0, 3, 9, 21, 45, 93, 189, 381, 681 and 840 seconds, and the notice row is sent

#### Scenario: the last try fails too (unit test)

- **WHEN** the stub answers every notice with 500 until T plus 15 minutes, while the notifier ticks every 3 seconds
- **THEN** the try at T plus 840 seconds is the last, and the notice row has `sent_at` null

### Requirement: The update pass stops at its deadline

Once 3 seconds by the Service's clock have passed since the update pass began, it SHALL start no more updates in that tick, except that its first `UpdateCard` call SHALL always start. A card skipped for its backoff makes no call. The updates it doesn't reach SHALL stay due for the next tick, with no backoff and no `approvals.update_failed` line, and the pass SHALL log one `approvals.updates_deferred` line with their count.

#### Scenario: Teams is slow (unit test)

- **GIVEN** ten delivered cards whose approvals closed one after another, and an `Updater` that takes 8 seconds of the clock for each update
- **WHEN** the notifier runs one tick, then another
- **THEN** each tick's update pass ends within 11 seconds of its start, the updates go out one per tick in `closed_at` order, and the first tick logs `approvals.updates_deferred` with `count` 9 and no `approvals.update_failed` line

#### Scenario: Teams is quick (unit test)

- **WHEN** the same ten updates are due, and each takes no time
- **THEN** one tick sends all ten, and logs no `approvals.updates_deferred` line

## MODIFIED Requirements

### Requirement: The notifier tells the person while asking again still works

With a `Teller`, whether or not it also has a `Sender`, each tick of `approvals.Notifier` SHALL send, after the tick's cards and under the same lock, one `RequesterNotice` for every unsent notice created less than `RetryWindow` ago, except an approved one whose token is already used. It SHALL retry a failed send on a later tick, with the cards' backoff kept apart from theirs, except that its last try is held inside its window, as "A notice's last try falls inside its window" says, and SHALL record each accepted send's channel, `sent_at`, `delivered_at` and `refs`. `teamsbot.Client` SHALL send to `<url>/api/notify-requester` with the notify token. Without a `Teller`, no notice SHALL be sent.

#### Scenario: Maya is told

- **GIVEN** a stub that answers 200 `{"delivered": true, "refs": {"conversation": "c-163"}}`
- **WHEN** Jordan approves Maya's approval at time T, and a notifier with that stub as its `Teller` runs one tick
- **THEN** the stub has received exactly one request at `POST /api/notify-requester`, carrying the notify token and a `RequesterNotice`. In it:
  - `noticeId` is the notice row's id, and `approvalId` the approval's
  - `recipient` is Maya's seeded identity
  - `status` is `approved`, `decidedBy` is Jordan Blake, and `decidedAt` is T
  - `actor` is the Applicant helper, `action` is `call`, and `resource` is `case-system.update-case`
  - `retryExpiresAt` is T plus 15 minutes
- **AND** the notice row has `channel` `teams`, `sent_at` and `delivered_at` set, and `refs` `{"conversation": "c-163"}`

#### Scenario: a deny

- **WHEN** Jordan denies Maya's approval, and the notifier runs one tick
- **THEN** the stub's one request for it has `status` `denied` and no `retryExpiresAt`

#### Scenario: a failed send is retried

- **WHEN** the stub answers the notice's first request with 500, the clock moves 3 seconds, and the notifier ticks again while the stub answers 200
- **THEN** the stub has received two requests with the same `noticeId`, and the notice row is sent once

#### Scenario: too late to ask again

- **WHEN** the stub answers every request with 500 while the clock moves 16 minutes over many ticks, then answers 200 and the notifier ticks again
- **THEN** no request reached the stub after the clock passed T plus 15 minutes, and the notice row has `sent_at` null

#### Scenario: already asked again

- **WHEN** Jordan approves Maya's approval, its token is used before the notifier ticks, and the notifier then ticks
- **THEN** no request for that notice reached the stub, and the notice row has `sent_at` null

#### Scenario: a person the channel can't reach

- **WHEN** the stub answers 200 `{"delivered": false, "refs": {}}`, then the clock moves 5 minutes over five more ticks
- **THEN** the notice row has `sent_at` set and `delivered_at` null, and the stub received only the one request for it

#### Scenario: no teller

- **WHEN** a notifier with a `Sender` and no `Teller` runs one tick after Jordan approves Maya's approval
- **THEN** no request reached `/api/notify-requester`, and the notice row is unsent

#### Scenario: a notice holds metadata only

- **GIVEN** Maya's approval's pending decision written with the ref `correlation_id` `canary-ref-163` and the finding `arguments_hmac` `canary-hmac-163`, and Jordan's note `canary-note-163`
- **WHEN** Jordan approves it with that note, and its notice is sent
- **THEN** the request body holds no canary, and no key outside `RequesterNotice`'s fields

#### Scenario: one replica tells

- **WHEN** two notifiers on the same database and stub each run one tick, then one more, after Jordan approves Maya's approval
- **THEN** the stub received exactly one request for that notice

#### Scenario: the logs

- **WHEN** "Maya is told" and "a failed send is retried" run under one log capture given to the notifier
- **THEN** for each notice there is exactly one `approvals.told` line, holding the notice id, the approval id and `delivered`, and "a failed send is retried" adds one `approvals.tell_failed` line holding its notice id and status 500
- **AND** no line holds Maya's subject, her name, the note or the notify token

#### Scenario: a teller without a sender (unit test)

- **WHEN** a notifier with a `Teller` and no `Sender` runs one tick after Jordan approves Maya's approval
- **THEN** the notice is sent, and no card is

#### Scenario: the backoff (unit test)

- **WHEN** a notice's send fails five times in a row, while cards are sent on the same ticks
- **THEN** the notice waits 3, 6, 12, 24 and 48 seconds between tries, as a card does

#### Scenario: a failed card pass (unit test)

- **WHEN** `Claim` fails on a tick while a notice is due
- **THEN** the notice is still sent, `approvals.tick_failed` is logged with `error_kind` `claim`, and the tick returns that error

### Requirement: The notifier updates each card once its approval closes

With an `Updater`, each tick of `approvals.Notifier` SHALL send one `CardUpdate`, after the tick's cards and notices and under the same lock, for every card on the `Updater`'s channel that was delivered with refs, pressed or not, whose approval is approved, denied or expired, until the update pass's deadline. The cards it doesn't reach SHALL be sent on a later tick, as "The update pass stops at its deadline" says. `teamsbot.Client` SHALL send it to `<url>/api/update-card` with the notify token. Without an `Updater`, none SHALL be sent.

Scenarios marked "(unit test)" are the implementer's. The rest are locked.

#### Scenario: approved in the console

- **GIVEN** a stub that answers each card and each update 200 `{"delivered": true, "refs": {"conversation": "c-193", "activity": "a-193"}}`, and "Jordan's card": scene 4's approval, opened and committed, with its card sent to Jordan by one tick of a notifier with the stub as its `Sender`, `Teller` and `Updater`
- **WHEN** Jordan approves scene 4's approval in the console at time T, and the notifier runs one tick
- **THEN** the stub has received exactly one request at `POST /api/update-card`, carrying the notify token and a `CardUpdate`. In it:
  - `notificationId` is Jordan's notification's id, and `approvalId` the approval's
  - `refs` is `{"conversation": "c-193", "activity": "a-193"}`
  - `status` is `approved`, `decidedBy` is Jordan Blake, and `decidedAt` is T
  - `actor` is the intake agent, `action` is `write`, `resource` is the case system and `rule` is `case-writes-need-approval`
- **AND** Jordan's notification row has `update_sent_at` set

#### Scenario: denied in the console

- **WHEN** Jordan denies scene 4's approval in the console after his card was sent, and the notifier runs one tick
- **THEN** the stub's one update request for it has `status` `denied` and `decidedBy` Jordan Blake

#### Scenario: expired

- **WHEN** the clock moves past scene 4's approval's `expires_at` after Jordan's card was sent, and the notifier runs one tick
- **THEN** the approval is `expired`, and the stub's one update request for it has `status` `expired` and no `decidedBy` or `decidedAt`

#### Scenario: decided on the card

- **WHEN** the bot's token posts an approve to Jordan's notification, with his seeded identity, and the notifier runs ten more ticks
- **THEN** the stub received exactly one update request, for Jordan's notification, with `status` `approved` and `decidedBy` Jordan Blake, and Jordan's notification row has `responded_at` and `update_sent_at` set

#### Scenario: a second approver

- **GIVEN** scene 4's approval with a second approver in its pool, Maya Chen, whose card was sent in the same tick as Jordan's
- **WHEN** the bot's token posts an approve to Jordan's notification, and the notifier runs one tick
- **THEN** the stub received exactly two update requests, one for Jordan's notification and one for Maya's, each with `status` `approved` and `decidedBy` Jordan Blake

#### Scenario: a card that was never delivered

- **WHEN** the stub answers Jordan's card 200 `{"delivered": false, "refs": {}}`, then Jordan approves in the console, and the notifier runs one tick
- **THEN** no update request reached the stub

#### Scenario: no updater

- **WHEN** a notifier with a `Sender` and a `Teller` and no `Updater` sends Jordan's card, Jordan approves in the console, and the notifier runs one tick
- **THEN** no request reached `/api/update-card`, and the row's `update_sent_at` is null

#### Scenario: an update holds metadata only

- **GIVEN** scene 4's pending decision written with the ref `correlation_id` `canary-ref-193` and the finding `arguments_hmac` `canary-hmac-193`
- **WHEN** Jordan denies it in the console with the note `canary-note-193`, under a log capture given to the handlers and the notifier, and the notifier runs one tick
- **THEN** the update's request body holds none of the canaries, nor the pending reason, nor any key outside `CardUpdate`'s fields
- **AND** no captured line holds the note or Jordan's subject, and one `approvals.card_updated` line holds the notification id, the approval id and `delivered`

#### Scenario: an updater with no sender (unit test)

- **WHEN** a notifier with only an `Updater` runs one tick over a delivered card whose approval was just approved
- **THEN** it sends that card's update, and claims no card
