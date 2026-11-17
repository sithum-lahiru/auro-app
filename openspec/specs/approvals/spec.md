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

With a `Sender`, each tick of `approvals.Notifier` SHALL send each approver of a pending, unexpired approval one `ApprovalCard`, recorded in `approvals.notification` on the sender's channel. It SHALL retry a failed send on a later tick until the approval closes, and SHALL send nothing for a closed approval. `teamsbot.Client` SHALL send to `<url>/api/notify` with the notify token as its bearer token. Without a `Sender`, no notification row SHALL be written.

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
