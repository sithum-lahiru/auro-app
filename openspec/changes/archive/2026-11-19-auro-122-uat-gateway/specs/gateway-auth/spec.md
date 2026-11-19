## ADDED Requirements

### Requirement: The demo tenant's tokens pass the same check

With the three values set to the demo tenant's, the gateway SHALL accept a token that the intake agent app gets for the gateway API app, and one that Maya gets for it through the Applicant helper's connector app, and refuse any other. Entra SHALL refuse a token for the gateway API to an app or a person not assigned to it.

#### Scenario: an Entra token (walkthrough)

- **WHEN** on a laptop with `make up` running, the README's `docker run` starts the pinned image on the compose network with `config.local.yaml`, port 4000 published as `127.0.0.1:4001`, the three values for the demo tenant's v2.0 issuer, its `discovery/v2.0/keys` URL and the gateway API app's client ID, and Entra's claim map, `azp`, `oid` and `scp`, and the say-hello request to port 4001 carries a client-credentials token that the intake agent app got for the gateway API app
- **THEN** the call's log line has a `reason` other than `JwtAuth` or `Authorization`, and its `auro.subject` is the intake agent app's client ID

#### Scenario: a token for another audience (walkthrough)

- **WHEN** the same request carries a token the same app got for Microsoft Graph
- **THEN** it returns HTTP 401

#### Scenario: an unassigned app (walkthrough)

- **WHEN** an app in the demo tenant that isn't assigned to the gateway API app asks for a client-credentials token for it
- **THEN** Entra refuses it

#### Scenario: a user's token (walkthrough)

- **WHEN** the same `docker run` receives the say-hello request with a token Maya got for the gateway API app through the Applicant helper's connector app, by the authorization code flow
- **THEN** the call's log line has a `reason` other than `JwtAuth` or `Authorization`, its `auro.subject` is the connector app's client ID, and no line holds Maya's object ID

#### Scenario: an unassigned person (walkthrough)

- **WHEN** a person in the demo tenant who isn't assigned to the gateway API app, and isn't a Global Administrator, signs in through the connector app for a token for it
- **THEN** Entra refuses it

### Requirement: UAT trusts the demo tenant

On UAT, the gateway SHALL trust the demo tenant's Entra v2.0 issuer, fetch its keys from the tenant's v2.0 key set, take the Auro gateway app's client ID as its audience, and not wait for Keycloak, which UAT doesn't run.

#### Scenario: on UAT

- **WHEN** `docker compose --env-file deploy/compose/coolify.uat.env.example -f deploy/compose/coolify.uat.yaml config --format json` runs
- **THEN** `services.agentgateway.environment` holds `AGENTGATEWAY_JWT_ISSUER` `https://login.microsoftonline.com/<t>/v2.0`, `AGENTGATEWAY_JWKS_URL` `https://login.microsoftonline.com/<t>/discovery/v2.0/keys` and `AGENTGATEWAY_JWT_AUDIENCE` equal to the example's `ENTRA_GATEWAY_CLIENT_ID`, where `<t>` is the example's `ENTRA_TENANT_ID`, and `services.agentgateway` has no dependency on `keycloak`

#### Scenario: a missing gateway app

- **WHEN** the same command runs with `ENTRA_GATEWAY_CLIENT_ID` set to the empty string
- **THEN** it exits non-zero naming the variable

## MODIFIED Requirements

### Requirement: Each deployment names its issuer's claims

Each deployment SHALL set three claim names for the one issuer it trusts: `AGENTGATEWAY_AGENT_CLAIM`, the client that is the agent; `AGENTGATEWAY_PERSON_CLAIM`, the person on a person's token; and `AGENTGATEWAY_DELEGATION_CLAIM`, a claim only a person's token carries. The shipped files SHALL give none of them a default, and the gateway SHALL NOT start without all three.

#### Scenario: Keycloak's names

- **WHEN** `docker compose config --format json` runs for `deploy/compose/compose.yaml` with `deploy/.env.example`, then for `deploy/compose/coolify.yaml` with `deploy/compose/coolify.env.example`
- **THEN** each file's `services.agentgateway.environment` holds `AGENTGATEWAY_AGENT_CLAIM` `azp`, `AGENTGATEWAY_PERSON_CLAIM` `sub` and `AGENTGATEWAY_DELEGATION_CLAIM` `sid`

#### Scenario: a missing name

- **WHEN** the pinned image starts with `config.yaml` and every value it needs but `AGENTGATEWAY_PERSON_CLAIM`
- **THEN** the container exits non-zero within 30 seconds, and its log names `AGENTGATEWAY_PERSON_CLAIM`

#### Scenario: Entra's names

- **WHEN** `docker compose --env-file deploy/compose/coolify.uat.env.example -f deploy/compose/coolify.uat.yaml config --format json` runs
- **THEN** `services.agentgateway.environment` holds `AGENTGATEWAY_AGENT_CLAIM` `azp`, `AGENTGATEWAY_PERSON_CLAIM` `oid` and `AGENTGATEWAY_DELEGATION_CLAIM` `scp`
