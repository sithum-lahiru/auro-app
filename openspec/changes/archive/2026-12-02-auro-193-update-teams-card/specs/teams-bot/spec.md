## ADDED Requirements

### Requirement: Only the registry's token updates a card

`POST /api/update-card` SHALL be served only on the private listener, SHALL accept only a bearer token whose SHA-256 matches `AURO_TEAMS_BOT_NOTIFY_TOKEN_SHA256`, and SHALL answer 404 while the bot is unconfigured. A body that isn't a `CardUpdate`, whose `status` isn't approved, denied or expired, or whose `refs` lack `conversation` or `activity`, SHALL be 400.

Scenarios marked "(unit test)" are the implementer's. The rest are locked.

#### Scenario: no token, and a wrong token

- **GIVEN** "Jordan's update": a `CardUpdate` with `refs` `{"conversation": "conv-29", "activity": "card-29"}`, `status` `approved`, `decidedBy` Jordan Blake, `decidedAt` set, `actor` the Applicant helper, `onBehalfOf` Maya Chen, `action` `call`, `resource` "Update a case" and `rule` `case-updates-need-approval`
- **WHEN** Jordan's update is posted with no `Authorization` header, then with a token whose hash differs
- **THEN** each answer is 401, and the fake Teams was asked to change nothing

#### Scenario: on the public listener

- **WHEN** Jordan's update is posted on the public listener with the right token
- **THEN** the answer is 404, and the fake Teams was asked to change nothing

#### Scenario: not an update

- **WHEN** the right token posts `{"notificationId": "not-a-uuid"}`, then Jordan's update with `status` `pending`, then Jordan's update with `refs` `{"conversation": "conv-29"}`
- **THEN** each answer is 400, and the fake Teams was asked to change nothing

#### Scenario: unconfigured

- **WHEN** the bot starts with none of its own values, and Jordan's update is posted
- **THEN** the answer is 404

### Requirement: A card shows its approval's outcome once it closes

The bot SHALL replace the card the update's `refs` name with an Adaptive Card 1.5 that has no `Action.Execute`, built only from the update's fields: the card a press gets today for approved or denied, and the expired card for expired. It SHALL answer 200 with a `CardDelivery` holding the request's `refs`, `delivered` false when Teams can no longer change the card, and 502 when Teams fails in a way worth retrying.

#### Scenario: approved elsewhere

- **WHEN** the registry's token posts Jordan's update
- **THEN** the fake Teams was asked once to update activity `card-29` in conversation `conv-29`, with a card of version `1.5` whose text holds `Approved` and `Jordan Blake`, and that has no `Action.Execute`
- **AND** the answer is 200 with `delivered` true and `refs` `{"conversation": "conv-29", "activity": "card-29"}`

#### Scenario: denied elsewhere

- **WHEN** Jordan's update is posted with `status` `denied`
- **THEN** the card the fake Teams was given says `Denied` and `Jordan Blake`, and has no `Action.Execute`

#### Scenario: expired

- **WHEN** Jordan's update is posted with `status` `expired` and no `decidedBy` or `decidedAt`
- **THEN** the card the fake Teams was given says `Expired`, doesn't hold `Jordan Blake`, and has no `Action.Execute`

#### Scenario: sent twice

- **WHEN** Jordan's update is posted twice
- **THEN** both answers are 200 with the same body, and the fake Teams was asked to update twice, with the same card

#### Scenario: a card Teams can't change

- **WHEN** Jordan's update is posted while the fake Teams answers that `card-29` can't be found
- **THEN** the answer is 200 with `delivered` false

#### Scenario: Teams fails

- **WHEN** Jordan's update is posted while the fake Teams raises a timeout, then is posted again while it works
- **THEN** the first answer is 502 and the second is 200 with `delivered` true

#### Scenario: nothing beyond the contract

- **WHEN** Jordan's update is posted with extra fields `arguments` of `canary-args-193`, `note` of `canary-note-193` and `reason` of `canary-reason-193`
- **THEN** nothing the fake Teams was given holds any of the three canaries

#### Scenario: no names (unit test)

- **WHEN** an approved update with no `displayName` on `decidedBy`, `actor` or `resource`, and no `decidedAt`, is built
- **THEN** the card says `Approved`, has no `By` fact and no `On` line, and holds no empty name

#### Scenario: how Teams refuses (unit test)

- **WHEN** the real `Teams.update_card` gets the one refusal tasks.md's task 0.3 recorded, 403 `ActivityDeletedInConversation` for a card the bot deleted, then a 403 with another code, 404, 429 and 500
- **THEN** it returns not reachable with `no-such-card` for the deleted card, and raises `TeamsUnavailable` for the rest

### Requirement: The bot logs an update's ids, never identities or content

Every line the bot logs for an update SHALL hold only event names, the notification id, `delivered`, reasons and error kinds.

#### Scenario: an update's canaries

- **GIVEN** a log capture on the bot
- **WHEN** Jordan's update is posted with the notify token `canary-notify-193`
- **THEN** no captured line holds `Jordan Blake`, `Maya Chen`, `Update a case` or `canary-notify-193`, and one `teams_bot.update_card` line holds the notification id

### Requirement: Approving in the console changes the card in Teams

On a deployment with the registry and the bot configured, deciding an approval anywhere but its card SHALL change each approver's card in Teams to the outcome.

#### Scenario: approve in the console (walkthrough)

- **GIVEN** UAT, with Auro Approvals installed for Jordan
- **WHEN** Maya asks the Applicant helper to update case A-1042, the card reaches Jordan's Teams, and Jordan approves from `/approvals`
- **THEN** within about 10 seconds his card shows `Approved` with his name, and has no Approve or Deny button
