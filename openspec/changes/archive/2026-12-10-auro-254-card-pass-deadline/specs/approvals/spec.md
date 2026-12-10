## ADDED Requirements

### Requirement: The card pass stops at its deadline

Once 20 seconds by the Service's clock have passed since the card pass began, it SHALL start no more sends in that tick, except that its first `Send` call SHALL always start. A card skipped for its backoff makes no call. The cards it doesn't reach SHALL stay due for the next tick, with no backoff and no `approvals.notify_failed` line, and the pass SHALL log one `approvals.cards_deferred` line with their count.

#### Scenario: Teams is slow for cards (unit test)

- **GIVEN** ten open approvals, each with one card due, and a `Sender` that takes 8 seconds of the clock for each send
- **WHEN** the notifier runs one tick, then another
- **THEN** each tick's card pass ends within 28 seconds of its start, the cards go out three per tick in the order their approvals were requested, and the two ticks log `approvals.cards_deferred` with `count` 7, then 4, and no `approvals.notify_failed` line

#### Scenario: Teams is quick for cards (unit test)

- **WHEN** the same ten cards are due, and each send takes no time
- **THEN** one tick sends all ten, and logs no `approvals.cards_deferred` line

#### Scenario: a slow claim still sends the first card (unit test)

- **GIVEN** two cards due, and a `Sender` whose `Channel` takes 21 seconds of the clock, as a slow `Claim` would
- **WHEN** the notifier runs one tick
- **THEN** one card is sent, and the tick logs `approvals.cards_deferred` with `count` 1

#### Scenario: a card skipped for its backoff isn't the first call (unit test)

- **GIVEN** a card whose send has failed four times, so it's backing off for 24 seconds, a second card due, and a `Sender` whose `Channel` takes 21 seconds of the clock
- **WHEN** the notifier runs one tick at once
- **THEN** the first card isn't tried, and the second is sent

## MODIFIED Requirements

### Requirement: The notifier sends each approver one card

With a `Sender`, each tick of `approvals.Notifier` SHALL send each approver of a pending, unexpired approval one `ApprovalCard`, recorded in `approvals.notification` on the sender's channel, until the card pass's deadline. The cards it doesn't reach SHALL be sent on a later tick, as "The card pass stops at its deadline" says. It SHALL retry a failed send on a later tick until the approval closes, and SHALL send nothing for a closed approval. `teamsbot.Client` SHALL send to `<url>/api/notify` with the notify token as its bearer token. Without a `Sender`, no notification row SHALL be written.

#### Scenario: one card

- **GIVEN** a stub that answers 200 `{"delivered": true, "refs": {"conversation": "c-1"}}`, and a notifier whose `PublicURL` is `https://auro.northwind.test`
- **WHEN** scene 4's approval is opened and committed, and the notifier runs one tick
- **THEN** the stub has received exactly one request for that approval, carrying the notify token and an `ApprovalCard`. In it:
  - `approvalId` is the approval's id, and `notificationId` is the new notification row's
  - `recipient` is Jordan's seeded identity
  - `actor` is the intake agent, `action` is `write`, `resource` is the case system and `rule` is `case-writes-need-approval`
  - `reason`, `requestedAt` and `expiresAt` are the approval's
  - `inboxUrl` is `https://auro.northwind.test/approvals`
- **AND** that notification row has `sent_at` and `delivered_at` set, and `refs` `{"conversation": "c-1"}`

#### Scenario: a failed send is retried

- **WHEN** the stub answers that approval's first request with 500, the clock moves 3 seconds, and the notifier ticks again while the stub answers 200
- **THEN** the stub has received two requests with the same `notificationId`, and there is one notification row for Jordan on that approval, sent

#### Scenario: an approver the channel can't reach

- **WHEN** the stub answers 200 `{"delivered": false, "refs": {}}`, then the clock moves 10 minutes over ten more ticks
- **THEN** the notification has `sent_at` set and `delivered_at` null, and the stub received only the one request for that approval

#### Scenario: decided before it was sent

- **WHEN** the stub answers that approval's first request with 500, Jordan approves it in the console, and the clock moves 10 minutes over ten more ticks
- **THEN** the stub received no second request for that approval

#### Scenario: no sender

- **WHEN** a notifier without a `Sender` runs one tick after scene 4's approval is opened
- **THEN** no notification row is written for it, and Jordan can still approve it in the console

#### Scenario: a card holds metadata only

- **GIVEN** scene 4's pending decision written with the ref `correlation_id` `canary-ref-41` and the finding `arguments_hmac` `canary-hmac-41`
- **WHEN** its card is sent
- **THEN** the request body holds neither canary, and no key outside `ApprovalCard`'s fields

#### Scenario: a stalled notifier is logged, not failed (unit test)

- **WHEN** `Watch` runs for three minutes of a fake clock while the notifier's `LastTick` stays at its start
- **THEN** it logs `approvals.notifier_stalled` once in each of the second and third minutes and not in the first, and the registry's `/healthz` answers 200 throughout
