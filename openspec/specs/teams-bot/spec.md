# teams-bot Specification

## Purpose
How an approval reaches its approver in Teams and comes back: only the registry's token sends a card, the card shows metadata only, and a press reaches the registry only when the Bot Framework signed it, in the client's tenant, with who pressed taken from Teams and never from the card.

## Requirements

### Requirement: Only the registry's token sends a card

`POST /api/notify` SHALL be served only on the private listener, and SHALL accept only a bearer token whose SHA-256 matches `AURO_TEAMS_BOT_NOTIFY_TOKEN_SHA256`.

#### Scenario: no token, and a wrong token

- **WHEN** Jordan's card is posted to `/api/notify` with no `Authorization` header, then with a token whose hash differs
- **THEN** each answer is 401, and the fake Teams was asked to send nothing

#### Scenario: on the public listener

- **WHEN** Jordan's card is posted to `/api/notify` on the public listener with the right token
- **THEN** the answer is 404, and the fake Teams was asked to send nothing

#### Scenario: not a card

- **WHEN** the right token posts `{"notificationId": "not-a-uuid"}`
- **THEN** the answer is 400, and the fake Teams was asked to send nothing

### Requirement: Each card reaches its approver once

The bot SHALL send one Adaptive Card to the one-to-one chat of the recipient's identity in the bot's tenant, and answer 200 with a `CardDelivery`. With several identities under its issuer, it SHALL try each in order inside one send budget, stopping at the first Teams takes. It SHALL answer a repeated `notificationId` with its first answer and send nothing. It SHALL answer `delivered` false when it can't reach the approver, and 502 when Teams fails in a way worth retrying.

#### Scenario: Jordan's card

- **WHEN** the registry's token posts Jordan's card
- **THEN** the fake Teams was asked once to send a card to `jordan-oid`, and the answer is 200 with `delivered` true and `refs` holding the fake's `conversation` and `activity` ids

#### Scenario: sent twice

- **WHEN** Jordan's card is posted, then posted again with the same `notificationId`
- **THEN** both answers are 200 with the same body, and the fake Teams was asked to send once

#### Scenario: no identity in this tenant

- **WHEN** a card is posted whose `recipient` holds only an identity under `https://keycloak.northwind.test/realms/auro`
- **THEN** the answer is 200 `{"delivered": false, "refs": {}}`, and the fake Teams was asked to send nothing

#### Scenario: the app isn't installed for the approver

- **WHEN** Jordan's card is posted while the fake Teams answers that `jordan-oid` can't be reached
- **THEN** the answer is 200 `{"delivered": false, "refs": {}}`

#### Scenario: Teams fails

- **WHEN** Jordan's card is posted while the fake Teams raises a timeout, then is posted again while it works
- **THEN** the first answer is 502 and the second is 200 with `delivered` true

#### Scenario: a test identity beside the real one (unit test)

- **WHEN** a card is posted whose `recipient` holds two identities under the bot's issuer, `a0000000-0000-4000-8000-000000000002` then `jordan-oid`, while the fake Teams answers that the first can't be reached, once as no such person and once as the app not being installed
- **THEN** each time the fake Teams was asked to send to the first, then to `jordan-oid`, and the answer is 200 with `delivered` true and `refs` from the second send

#### Scenario: no identity Teams can reach (unit test)

- **WHEN** the same card is posted while the fake Teams answers that neither can be reached, then posted again
- **THEN** both answers are 200 `{"delivered": false, "refs": {}}`, and the fake Teams was asked to send twice in all

#### Scenario: Teams fails on a later identity (unit test)

- **WHEN** the same card is posted while the fake Teams answers that the first is no such person, then raises a timeout, and is posted again while the first is still no such person and the second works
- **THEN** the first answer is 502, and the second post is sent to both again and answers 200 with `delivered` true

#### Scenario: one budget for every try (unit test)

- **WHEN** the same card is posted while each send takes longer than half the budget and the first is no such person
- **THEN** the fake Teams was asked to send to both, and the answer is 502

### Requirement: A card shows metadata only

The Adaptive Card SHALL be version 1.5 and SHALL be built only from the `ApprovalCard`'s fields. Its two `Action.Execute` actions SHALL carry the verbs `approve` and `deny`, and data holding the `notificationId` and nothing else.

#### Scenario: what Jordan sees

- **WHEN** Jordan's card is posted
- **THEN** the card the fake Teams was given has version `1.5`, and its text holds `Applicant helper`, `Maya Chen`, `write`, `Case system`, `case-writes-need-approval` and the reason
- **AND** its actions are an `Action.Execute` with verb `approve`, an `Action.Execute` with verb `deny`, each with data `{"notificationId": "<the card's>"}`, and an `Action.OpenUrl` to `https://auro.northwind.test/approvals`

#### Scenario: nothing beyond the contract

- **WHEN** a card is posted with an extra field `arguments` of `canary-args-29`
- **THEN** nothing the fake Teams was given holds `canary-args-29`

#### Scenario: an agent acting for nobody (unit test)

- **WHEN** a card with no `onBehalfOf` and no `resource` is built
- **THEN** it has no `For` or `Resource` fact

### Requirement: The bot reports who pressed, as Teams verified them

For a signed invoke, the bot SHALL post a `CardResponse` to the registry's `/api/v1/approval-notifications/{notificationId}/approve` or `/deny`, by the action's verb, with its own token. The approver SHALL be the bot's tenant issuer and the invoke's `from.aadObjectId`, `answerRef` SHALL be the invoke activity's id, and `conversationRef` SHALL be its conversation's id. The approver SHALL never come from the card's data.

#### Scenario: Jordan approves

- **GIVEN** a registry stub that answers 200 with an `ApprovalSummary` of status `approved`, decided by Jordan Blake
- **WHEN** a signed invoke arrives from `jordan-oid` with id `act-29`, conversation `conv-29`, verb `approve` and Jordan's card's `notificationId`
- **THEN** the stub received one `POST /api/v1/approval-notifications/<that id>/approve` with the bot's token and the body `{"approver": {"issuer": "https://login.microsoftonline.com/northwind-tenant/v2.0", "subject": "jordan-oid"}, "answerRef": "act-29", "conversationRef": "conv-29"}`
- **AND** the invoke's answer replaces the card with one that says `Approved` and `Jordan Blake`, and has no `Action.Execute`

#### Scenario: Jordan denies

- **WHEN** the same invoke arrives with verb `deny`, and the stub answers 200 with status `denied`
- **THEN** the stub received the post on `/deny`, and the replacement card says `Denied`

#### Scenario: an identity in the card's data is ignored

- **WHEN** a signed invoke arrives from `priya-oid` whose data also holds `"approver": "jordan-oid"`
- **THEN** the body the stub received has `subject` `priya-oid`

### Requirement: An invoke the bot can't trust decides nothing

The bot SHALL call the registry only for an invoke whose token has the Bot Framework's issuer, the bot's client id as its audience and a signature by a published key, whose `serviceUrl` matches the token's claim, whose channel is `msteams` and whose tenant is the bot's.

#### Scenario: a forged invoke

- **WHEN** an invoke arrives with no token, then with a token signed by a key the validator doesn't hold, then with a valid signature and another audience, then with another issuer, then with a signed token that Entra issued for `northwind-tenant` to the Agent 365 platform's app, with the bot's client id as its audience, then with a signed token whose `serviceurl` claim differs from the activity's `serviceUrl`
- **THEN** each answer is 401, and the registry stub received nothing

#### Scenario: the wrong channel or tenant

- **WHEN** a signed invoke arrives from channel `webchat`, then one whose tenant is `fabrikam-tenant`
- **THEN** neither reaches the registry stub, and each logs one `teams_bot.invoke_refused` line naming the check

#### Scenario: not an action the bot sent

- **WHEN** a signed invoke arrives with verb `delete`, then with a `notificationId` of `not-a-uuid`, then with no `from.aadObjectId`
- **THEN** none of the three reaches the registry stub

### Requirement: The person who pressed sees what happened

The bot SHALL answer each invoke according to the registry's answer, and SHALL leave the card in place whenever the answer wasn't recorded.

#### Scenario: a forwarded card

- **WHEN** a signed invoke arrives from `priya-oid` for Jordan's card, and the stub answers 403 `not-an-approver`
- **THEN** the invoke's answer is a message that the approval wasn't sent to this person, and it replaces no card

#### Scenario: already decided, and expired

- **WHEN** the stub answers 409 `already-decided`, then 409 `expired`
- **THEN** each invoke's answer replaces the card with one that says so and has no `Action.Execute`

#### Scenario: the registry is down

- **WHEN** the stub answers 500, then doesn't answer within 5 seconds
- **THEN** each invoke's answer is a message that the answer wasn't recorded, and it replaces no card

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

### Requirement: The bot does nothing until it's configured

With none of its five own values set, the bot SHALL serve `/healthz` on both listeners and nothing else, whether or not `ENTRA_TENANT_ID` is set. Its own values are `TEAMS_BOT_CLIENT_ID`, `TEAMS_BOT_CLIENT_SECRET`, `AURO_TEAMS_BOT_NOTIFY_TOKEN_SHA256`, `AURO_INTERNAL_API_URL` and `AURO_TEAMS_BOT_TOKEN`. With any of them set and another of the six missing or malformed, it SHALL stop at start-up, naming the setting and never a value.

#### Scenario: nothing set

- **WHEN** the bot starts with none of the six values, then with only `ENTRA_TENANT_ID` set
- **THEN** each time `GET /healthz` answers 200 `{"status": "ok", "service": "teams-bot", "version": "<its version>"}` on both listeners, and `POST /api/notify` and `POST /api/messages` answer 404

#### Scenario: half set (unit test)

- **WHEN** the settings are read with `TEAMS_BOT_CLIENT_ID` set and `TEAMS_BOT_CLIENT_SECRET` missing, then with `AURO_TEAMS_BOT_NOTIFY_TOKEN_SHA256` of 10 characters
- **THEN** each raises an error whose message names that setting and holds none of the values

### Requirement: Approve in Teams resumes the call

On a deployment with the registry and the bot configured, an approver's press on a card in Teams SHALL decide the approval, and only for the approver the card was sent to.

#### Scenario: Jordan's card in Teams (walkthrough)

- **GIVEN** DAE with the registry's and the bot's values set, and the Teams app installed for Jordan
- **WHEN** an approval opens for Jordan, and he presses Approve on the card in Teams
- **THEN** the card arrived within 10 seconds, it changes to `Approved`, the approval is `approved` with `decidedBy` Jordan Blake, and its notification's `response` holds the verb and two refs

#### Scenario: a forwarded card in Teams (walkthrough)

- **WHEN** Jordan forwards a card to Priya Nair, and she presses Approve
- **THEN** she sees that it wasn't sent to her, and the approval stays `pending`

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

The bot SHALL send one Adaptive Card 1.5, with no actions, to the one-to-one chat of the recipient's identity in the bot's tenant, trying each identity under its issuer within one send budget, as for a card. It SHALL be built only from the notice's fields, and SHALL hold no note or argument. It SHALL call the request the recipient's, name the tool in quotes as the notice gives it, and never show the raw action. It SHALL answer 200 with a `CardDelivery`, answer a repeated `noticeId` with its first answer and send nothing, answer `delivered` false when it can't reach the person, and answer 502 when Teams fails in a way worth retrying.

AURO-186 reworded "Maya is approved" and "Maya is denied". AURO-163's locked `test_maya_is_approved` and `test_maya_is_denied` still look for the old words, so they fail if that suite is run by hand; they aren't edited or run again (ADR-008). `python/teams-bot/tests/test_notice_card.py` checks the new words.

#### Scenario: Maya is approved

- **WHEN** the registry's token posts Maya's notice
- **THEN** the fake Teams was asked once to send to `maya-oid`, a card of version `1.5` with no actions, whose text holds `Jordan Blake approved`, `your “Update a case” request`, `Ask Applicant helper to try again within 15 minutes` and `It hasn't done anything yet`
- **AND** the answer is 200 with `delivered` true and `refs` holding the fake's `conversation` and `activity` ids

#### Scenario: Maya is denied

- **WHEN** Maya's notice is posted with `status` `denied` and no `retryExpiresAt`
- **THEN** the card's text holds `Jordan Blake denied`, `your “Update a case” request`, `Applicant helper didn't do it` and `nothing has changed`, and doesn't hold `again`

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

- **WHEN** an approved notice with no `displayName` on `decidedBy`, `actor` or `resource`, and no `resource`, is built
- **THEN** the text reads "An approver approved your request." and "Ask the agent to try again within 15 minutes. It hasn't done anything yet.", with no empty name, no quotes and no `call`

#### Scenario: a resource with no name (unit test)

- **WHEN** an approved notice whose `resource` is present but has no `displayName` is built
- **THEN** the first line ends "your request.", with no quotes and no `call`

#### Scenario: no names, denied (unit test)

- **WHEN** the same notice is built with `status` `denied`
- **THEN** the text reads "An approver denied your request." and "The agent didn't do it, and nothing has changed."

#### Scenario: the tool's name as written (unit test)

- **WHEN** a notice whose `resource` has the `displayName` `Update a Case File` is built
- **THEN** the first line holds `“Update a Case File”`, with its capitals kept

#### Scenario: a late message keeps its countdown (unit test)

- **WHEN** an approved notice is built 11 minutes and 21 seconds after the decision, then 14 minutes and 30 seconds after it
- **THEN** the second line holds `within 4 minutes`, then `within a minute`

### Requirement: Maya hears in Teams that Jordan decided

On a deployment with the registry and the bot configured, and Auro Approvals installed for the person acted for, deciding an approval SHALL send that person a message in Teams.

#### Scenario: approve, then ask again (walkthrough)

- **GIVEN** UAT, with Auro Approvals installed for Maya and Jordan
- **WHEN** Maya asks the Applicant helper to update case A-1042, Jordan approves the card in Teams, and Maya asks again when the message arrives
- **THEN** the Applicant helper's reply told her Auro Approvals would message her, her message arrived within about 10 seconds of Jordan's press, and the second call is an `allow` on `case-system.update-case` with `approval` true

#### Scenario: deny (walkthrough)

- **WHEN** Maya asks again for a new update, and Jordan denies it in the console
- **THEN** Maya's message says Jordan Blake denied her request, the Applicant helper didn't do it, and nothing has changed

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
