## ADDED Requirements

### Requirement: The notifier updates each card once its approval closes

With an `Updater`, each tick of `approvals.Notifier` SHALL send one `CardUpdate`, after the tick's cards and notices and under the same lock, for every card on the `Updater`'s channel that was delivered with refs, pressed or not, whose approval is approved, denied or expired. `teamsbot.Client` SHALL send it to `<url>/api/update-card` with the notify token. Without an `Updater`, none SHALL be sent.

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
