## ADDED Requirements

### Requirement: Only the registry's token sends a notice

`POST /api/notify-requester` SHALL be served only on the private listener, and SHALL accept only a bearer token whose SHA-256 matches `AURO_TEAMS_BOT_NOTIFY_TOKEN_SHA256`. A body that isn't a `RequesterNotice`, or whose `status` is neither `approved` nor `denied`, SHALL be 400. With the bot unconfigured, the route SHALL answer 404.

Scenarios marked "(unit test)" are the implementer's. The rest are locked. "Maya's notice" is a `RequesterNotice` with `recipient` `maya-oid` under the bot's tenant, `status` `approved`, `decidedBy` Jordan Blake, `actor` the Applicant helper, `action` `call`, and `resource` "Update a case".

#### Scenario: no token, and a wrong token

- **WHEN** Maya's notice is posted with no `Authorization` header, then with a token whose hash differs
- **THEN** each answer is 401, and the fake Teams was asked to send nothing

#### Scenario: on the public listener

- **WHEN** Maya's notice is posted on the public listener with the right token
- **THEN** the answer is 404, and the fake Teams was asked to send nothing

#### Scenario: not a notice

- **WHEN** the right token posts `{"noticeId": "not-a-uuid"}`, then Maya's notice with `status` `pending`
- **THEN** each answer is 400, and the fake Teams was asked to send nothing

#### Scenario: unconfigured

- **WHEN** the bot starts with none of its own values, and Maya's notice is posted
- **THEN** the answer is 404

### Requirement: The person who asked is told once

The bot SHALL send one Adaptive Card 1.5, with no actions, to the one-to-one chat of the recipient's identity in the bot's tenant, trying each identity under its issuer within one send budget, as for a card. It SHALL be built only from the notice's fields, and SHALL hold no note or argument. It SHALL answer 200 with a `CardDelivery`, answer a repeated `noticeId` with its first answer and send nothing, answer `delivered` false when it can't reach the person, and answer 502 when Teams fails in a way worth retrying.

#### Scenario: Maya is approved

- **WHEN** the registry's token posts Maya's notice
- **THEN** the fake Teams was asked once to send to `maya-oid`, a card of version `1.5` with no actions, whose text holds `Jordan Blake approved`, `Applicant helper`, `Update a case`, `Nothing has happened yet` and `again within 15 minutes`
- **AND** the answer is 200 with `delivered` true and `refs` holding the fake's `conversation` and `activity` ids

#### Scenario: Maya is denied

- **WHEN** Maya's notice is posted with `status` `denied` and no `retryExpiresAt`
- **THEN** the card's text holds `Jordan Blake denied`, `Applicant helper`, `Update a case` and `Nothing was changed`, and doesn't hold `again`

#### Scenario: sent twice

- **WHEN** Maya's notice is posted, then posted again with the same `noticeId`
- **THEN** both answers are 200 with the same body, and the fake Teams was asked to send once

#### Scenario: the app isn't installed for Maya

- **WHEN** Maya's notice is posted while the fake Teams answers that `maya-oid` can't be reached
- **THEN** the answer is 200 `{"delivered": false, "refs": {}}`

#### Scenario: Teams fails

- **WHEN** Maya's notice is posted while the fake Teams raises a timeout, then is posted again while it works
- **THEN** the first answer is 502 and the second is 200 with `delivered` true

#### Scenario: nothing beyond the contract

- **WHEN** Maya's notice is posted with extra fields `arguments` of `canary-args-163` and `note` of `canary-note-163`
- **THEN** nothing the fake Teams was given holds either canary

#### Scenario: no names (unit test)

- **WHEN** a notice with no `displayName` on `decidedBy`, `actor` or `resource`, and no `resource`, is built
- **THEN** the text reads "An approver approved the agent's request: call." and the rest of its sentences, with no empty name

### Requirement: Maya hears in Teams that Jordan decided

On a deployment with the registry and the bot configured, and Auro Approvals installed for the person acted for, deciding an approval SHALL send that person a message in Teams.

#### Scenario: approve, then ask again (walkthrough)

- **GIVEN** UAT, with Auro Approvals installed for Maya and Jordan
- **WHEN** Maya asks the Applicant helper to update case A-1042, Jordan approves the card in Teams, and Maya asks again when the message arrives
- **THEN** the Applicant helper's reply told her Auro Approvals would message her, her message arrived within about 10 seconds of Jordan's press, and the second call is an `allow` on `case-system.update-case` with `approval` true

#### Scenario: deny (walkthrough)

- **WHEN** Maya asks again for a new update, and Jordan denies it in the console
- **THEN** Maya's message says Jordan Blake denied it, and nothing was changed

## MODIFIED Requirements

### Requirement: The bot logs ids, never identities or content

Every line the bot logs SHALL hold only event names, notification and notice ids, the channel's refs, verbs, statuses and error kinds.

"The canaries" is AURO-29's scenario, unchanged and already locked in `tests/acceptance/auro-29-teams-bot/test_teamsbot_logs.py`. Only "a notice's canaries" is new, and locked by this change.

#### Scenario: the canaries

- **GIVEN** a log capture on the bot
- **WHEN** Jordan's card is posted with the notify token `canary-notify-29`, and Jordan approves it while the bot's token is `canary-bot-29`
- **THEN** no captured line holds `jordan-oid`, `Jordan Blake`, `Maya Chen`, the reason, `canary-notify-29` or `canary-bot-29`
- **AND** one `teams_bot.notify` line holds the notification id, and one `teams_bot.answer` line holds it with `act-29` and `conv-29`

#### Scenario: a notice's canaries

- **GIVEN** a log capture on the bot
- **WHEN** Maya's notice is posted with the notify token `canary-notify-163`
- **THEN** no captured line holds `maya-oid`, `Maya Chen`, `Jordan Blake`, `Update a case` or `canary-notify-163`, and one `teams_bot.notify_requester` line holds the notice id
