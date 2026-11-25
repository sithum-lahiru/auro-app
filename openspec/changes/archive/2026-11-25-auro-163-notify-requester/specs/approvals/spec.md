## ADDED Requirements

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

With a `Teller`, whether or not it also has a `Sender`, each tick of `approvals.Notifier` SHALL send, after the tick's cards and under the same lock, one `RequesterNotice` for every unsent notice created less than `RetryWindow` ago, except an approved one whose token is already used. It SHALL retry a failed send on a later tick, with the cards' backoff kept apart from theirs, and SHALL record each accepted send's channel, `sent_at`, `delivered_at` and `refs`. `teamsbot.Client` SHALL send to `<url>/api/notify-requester` with the notify token. Without a `Teller`, no notice SHALL be sent.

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
