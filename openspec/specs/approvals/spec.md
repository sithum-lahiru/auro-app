# approvals Specification

## Purpose
What the approvals service guarantees (AURO-28, ADR-024, ADR-032): the Authorizer opens an approval and its pool in the pending decision's transaction, the pool being the group's active people less the actor and the person acted for; only someone in the pool decides, in the console or through the Teams bot's answer to their own card on a listener that isn't published; an approval is decided once and never after it expires, and approving issues one token for 15 minutes; one notifier at a time expires due approvals and sends each approver one card; and the logs carry ids, never identities or content.

## Requirements

### Requirement: Open writes an approval and its pool in the caller's transaction

`approvals.Open` SHALL insert one `approvals.approval` row and one `approvals.approver` row for each active person in the `@approvers` group, less the actor and the person acted for. It SHALL do this in the transaction it is given, as `auro_authorizer`, and SHALL write nothing and return `ErrNoApprovers` when nobody is left.

#### Scenario: scene 4's approval

- **WHEN** `Open` runs with scene 4's opening, as `auro_authorizer`, in a transaction the test then commits
- **THEN** the approval has status `pending`, `requested_at` T, `expires_at` T plus 24 hours, the given ids, and `context` holding only `reason`, and its pool is exactly Jordan Blake

#### Scenario: rolled back with its caller

- **WHEN** `Open` runs with scene 4's opening and the test rolls the transaction back
- **THEN** no `approvals.approval` or `approvals.approver` row holds its id

#### Scenario: the person acted for can't approve their own request

- **GIVEN** the seed, with Maya Chen added to `finance-leads`
- **WHEN** `Open` runs with scene 4's opening, changed to the Applicant helper acting for Maya
- **THEN** the pool is exactly Jordan Blake

#### Scenario: nobody left to decide

- **WHEN** `Open` runs with scene 4's opening changed to approvers `auditors` and the Applicant helper acting for Priya Nair, that group's only member; then with approvers `no-such-group`; then unchanged, after Jordan Blake's principal is retired
- **THEN** each returns `ErrNoApprovers`, and no approval row holds its id

### Requirement: Only someone in the pool decides in the console

`POST /api/v1/approvals/{id}/approve` and `/deny` SHALL decide a pending approval for a session with the `admin` or `approver` role whose principal is an active person in the approval's pool, and SHALL answer 200 with its `ApprovalSummary`. They SHALL refuse anyone else, as design.md's status table says.

#### Scenario: Jordan approves

- **GIVEN** scene 4's approval, opened and committed
- **WHEN** `jordan.blake` signs in and posts `{}` to its `approve`
- **THEN** the answer is 200 with status `approved`, `decidedBy` Jordan Blake and `decidedAt` set, and the row agrees

#### Scenario: Jordan denies, with a note

- **WHEN** `jordan.blake` posts `{"note": "Add the case number first."}` to a pending approval's `deny`
- **THEN** the answer is 200 with status `denied`, the row's `note` is that text, and no `approvals.token` row holds its id

#### Scenario: an admin outside the pool

- **WHEN** `maya.chen`, whose roles include `admin`, posts to a pending approval's `approve`
- **THEN** the answer is 403 `not-an-approver`, and the approval stays `pending`

#### Scenario: an auditor

- **WHEN** `priya.nair`, an auditor, posts to a pending approval's `approve`
- **THEN** the answer is 403 `no-role`

#### Scenario: no session, or a bearer token

- **WHEN** a request with no session posts to `approve`, then one with the bot's token and no session
- **THEN** each answer is 401 `no-session`

#### Scenario: no such approval, and a note too long

- **WHEN** `jordan.blake` posts to `approve` for an id with no row, then posts a 501-character note to a pending approval
- **THEN** the first is 404 `not-found` and the second is 400 `invalid-request`, and nothing changes

### Requirement: An approval is decided once, and never after it expires

An approval SHALL leave `pending` exactly once. A decision on one that's `approved`, `denied` or `cancelled` SHALL answer 409 `already-decided`. One on an approval that's `expired`, or still `pending` past `expires_at`, SHALL answer 409 `expired`. Both checks SHALL come after the pool check.

#### Scenario: twice

- **WHEN** Jordan approves an approval, then approves it again, then denies it
- **THEN** the second and third answers are 409 `already-decided`, and `decided_at` is unchanged

#### Scenario: at once

- **WHEN** ten requests from `jordan.blake`, half approving and half denying, reach one pending approval together
- **THEN** exactly one answers 200, the other nine answer 409 `already-decided`, and at most one `approvals.token` row holds its id

#### Scenario: past its expiry

- **GIVEN** a pending approval whose `expires_at` has passed, which no tick has expired yet
- **WHEN** Jordan approves it
- **THEN** the answer is 409 `expired`, and no token row holds its id

#### Scenario: past its expiry, after a tick

- **GIVEN** a pending approval whose `expires_at` has passed, and a notifier tick that has set it to `expired`
- **WHEN** Jordan approves it, then denies it
- **THEN** each answer is 409 `expired`, not `already-decided`, and no token row holds its id

#### Scenario: outside the pool, on a decided approval

- **WHEN** `maya.chen` posts to `approve` for an approval Jordan already denied
- **THEN** the answer is 403 `not-an-approver`, because the pool check comes before the state checks

### Requirement: Approving issues one token for 15 minutes

Approving SHALL insert exactly one `approvals.token` row in the same transaction. Its `token_hash` SHALL be the SHA-256 of the approval id's lower-case canonical text, its `issued_at` the decision's time, and its `expires_at` 15 minutes later. Denying SHALL insert none.

#### Scenario: the token row

- **WHEN** Jordan approves an approval at time T
- **THEN** one token row holds its id, with `token_hash` equal to `sha256("<id>")`, `issued_at` T, `expires_at` T plus 15 minutes, and `used_at` null

### Requirement: The bot answers only for the card's approver

`POST /api/v1/approval-notifications/{id}/approve` and `/deny` SHALL take only the bot's token, only on the internal listener. They SHALL decide the notification's approval only when the identity in the body belongs to the notification's approver. They SHALL record the answer on the notification as `responded_at` and a `response` of the verb and the answer's two refs. The same pool, state and expiry rules apply as in the console.

#### Scenario: Jordan's card

- **GIVEN** scene 4's approval, and a `teams` notification for it to Jordan Blake
- **WHEN** the bot's token posts to that notification's `approve` on the internal listener, with Jordan's seeded identity, `answerRef` `act-41` and `conversationRef` `conv-41`
- **THEN** the answer is 200 with status `approved` and `decidedBy` Jordan Blake. The notification has `responded_at` set and `response` `{"verb": "approve", "answer_ref": "act-41", "conversation_ref": "conv-41"}`

#### Scenario: someone else's identity

- **WHEN** the bot posts to Jordan's notification with Priya Nair's identity, then with an identity no principal holds
- **THEN** each answer is 403 `not-an-approver`, and the approval stays `pending`

#### Scenario: the wrong token

- **WHEN** a request posts to Jordan's notification with no token, then with a wrong token, then with Jordan's console session and no token
- **THEN** each answer is 401 `no-session`

#### Scenario: on the public listener

- **WHEN** the bot's token posts to Jordan's notification on the public listener
- **THEN** the answer is 404 `not-found`, and the approval stays `pending`

#### Scenario: no such card, and a bad hash

- **WHEN** the bot posts to a notification id with no row, then posts with an `answerRef` of 257 characters, then with an empty `conversationRef`
- **THEN** the first is 404 `not-found`, and the second and third are 400 `invalid-request`

#### Scenario: the bot's principal (unit test)

- **WHEN** the registry starts with `AURO_TEAMS_BOT_TOKEN_SHA256` set on a database that has no `teams-bot` principal
- **THEN** an active `app` principal with key `teams-bot` exists, and a bot request's `api.request` line carries its id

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

### Requirement: One notifier ticks at a time

Only the `Notifier` holding the session-level advisory lock SHALL tick, and it SHALL hold the lock across its sends and for as long as it runs.

#### Scenario: one replica sends

- **WHEN** two notifiers on the same database and stub each run one tick, then one more, after scene 4's approval is opened
- **THEN** only one of them held the lock, and the stub received exactly one request for that approval's notification

### Requirement: Due approvals expire

Each tick, with or without a `Sender`, SHALL first set every pending approval past its `expires_at` to `expired`, and SHALL change no other approval.

#### Scenario: expiry

- **GIVEN** one pending approval past its expiry, one pending approval that isn't, and one approved past its expiry
- **WHEN** a notifier without a `Sender` runs one tick
- **THEN** only the first is `expired`, with `updated_at` set, and the other two are unchanged

### Requirement: Approvals log ids, never identities or content

The registry SHALL log `approvals.decided` with the approval id, status, deciding principal and channel for each decision, and SHALL NOT log an identity's issuer or subject, a note, a token or token hash, or a card's body.

#### Scenario: the canaries

- **WHEN** the scenarios "Jordan's card", "Jordan denies, with a note" and "one card" run under a log capture given to the handlers and the notifier, with the note `canary-note-41`
- **THEN** each decision logs `approvals.decided` with those four fields, and no line holds the note, Jordan's subject, the bot's tokens or any token hash

### Requirement: The bot's configuration is checked at start (unit test)

The registry SHALL refuse to start, naming the value, when `AURO_TEAMS_BOT_URL` is set without `AURO_TEAMS_BOT_NOTIFY_TOKEN`, is not an `http` or `https` URL, or when `AURO_TEAMS_BOT_TOKEN_SHA256` is not 64 hex characters.

#### Scenario: a URL without its token (unit test)

- **WHEN** the registry starts with `AURO_TEAMS_BOT_URL=http://teams-bot:8080` and no notify token
- **THEN** it exits before listening, naming `AURO_TEAMS_BOT_NOTIFY_TOKEN`

### Requirement: Deciding for a person writes one notice

When an approval whose `on_behalf_of_id` is an active `person` is approved or denied, `Service.Decide` SHALL write exactly one `approvals.requester_notice` row for it, in the decision's transaction, with that person as `person_id`, `created_at` the decision's time, and `channel`, `sent_at` and `delivered_at` null. It SHALL write none for an approval that acts for nobody, and none when the decision fails.

Scenarios marked "(unit test)" are the implementer's. The rest are locked. "Maya's approval" is opened as Demo 1's pending beat opens it: the Applicant helper acting for Maya Chen, `call` on `case-system.update-case`, under `case-updates-need-approval`, with Jordan Blake in its pool.

#### Scenario: approved in the console

- **WHEN** Jordan approves Maya's approval in the console at time T
- **THEN** one `requester_notice` row holds that approval's id, `person_id` Maya Chen, `created_at` T, and `channel`, `sent_at` and `delivered_at` null

#### Scenario: denied on a card

- **WHEN** the bot's token posts a deny to Jordan's notification for Maya's approval, with his seeded identity
- **THEN** one `requester_notice` row holds that approval's id and `person_id` Maya Chen

#### Scenario: nobody acted for

- **WHEN** Jordan approves scene 4's approval, the intake agent's, which acts for nobody
- **THEN** no `requester_notice` row holds its id

#### Scenario: a refused decision

- **WHEN** Priya Nair, who isn't in the pool, tries to approve Maya's approval, then Jordan approves it after it has expired
- **THEN** no `requester_notice` row holds its id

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

### Requirement: A card's update is retried for an hour and recorded once

The notifier SHALL retry a failed update on a later tick, with a backoff apart from the cards' and the notices', until `UpdateWithin`, one hour after the approval closed. It SHALL record `update_sent_at` for each update the channel accepted, whether it could change the card or not, and SHALL send that card no update again.

#### Scenario: a failed update is retried

- **WHEN** Jordan approves in the console after his card was sent, the stub answers the first update request with 500, the clock moves 3 seconds, and the notifier ticks again while the stub answers 200
- **THEN** the stub has received two update requests with the same `notificationId`, and the row's `update_sent_at` is set

#### Scenario: too late to update

- **WHEN** Jordan approves in the console at time T, and the stub answers every update request with 500 while the clock moves 61 minutes over many ticks, then answers 200 and the notifier ticks again
- **THEN** no update request reached the stub after the clock passed T plus one hour, and the row's `update_sent_at` is null

#### Scenario: a card the channel can't change

- **WHEN** Jordan approves in the console, the stub answers the update request 200 `{"delivered": false, "refs": {}}`, and the clock moves 5 minutes over five more ticks
- **THEN** the row's `update_sent_at` is set, and the stub received only the one update request for it

#### Scenario: the updates' backoff (unit test)

- **WHEN** one card's update fails three times while another's succeeds
- **THEN** the failing one waits 3, 6 and 12 seconds between tries, and the other is sent on the first tick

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
