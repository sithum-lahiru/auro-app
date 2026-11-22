## MODIFIED Requirements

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
