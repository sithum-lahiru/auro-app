## MODIFIED Requirements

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
