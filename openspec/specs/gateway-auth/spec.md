# gateway-auth Specification

## Purpose
Who may call the gateway, and what it writes about the caller in its logs and traces. Each deployment trusts one issuer, and an agent is named by its token's client.

## Requirements

### Requirement: A call without a valid token is refused

The gateway SHALL refuse, with HTTP 401 and before any route, decision or upstream, a request with no bearer token, or with a token that is malformed, expired, unsigned, signed by a key outside the issuer's key set, or issued by another issuer or for another audience.

design.md's test strategy defines "the caller-check gateway", "the end-to-end stack", "the key server" and "a valid token". Every scenario in this spec is locked.

#### Scenario: no token

- **WHEN** the caller-check gateway receives a Chat Completions request for `model-x` with no `Authorization` header, then `GET /v1/models` with none
- **THEN** both return HTTP 401, and the stub upstream receives no request

#### Scenario: a bad token

- **WHEN** the caller-check gateway receives the same request once with each of these as the bearer token: `abc.def.ghi`; a valid token whose `exp` passed five minutes ago; a valid token's claims with `alg` `none` and no signature; a valid token signed by a key outside the set; a valid token whose `iss` is `https://other.example/realms/auro`; and a valid token whose `aud` is `account`
- **THEN** each returns HTTP 401, and the stub upstream receives no request

#### Scenario: no token, with the Authorizer behind the gateway

- **WHEN** the end-to-end stack's gateway receives a say-hello request for `model-x` with no `Authorization` header
- **THEN** it returns HTTP 401, the stub upstream receives no request, and `decisions.decision` gains no row

### Requirement: A valid token reaches the model, and the token doesn't

A request with a valid token SHALL reach its route. The gateway SHALL remove the token first, so no provider sees it.

#### Scenario: a valid token

- **WHEN** the caller-check gateway receives the Chat Completions request with a valid token
- **THEN** it returns HTTP 200, the stub upstream received the request, and the token's text appears in none of the headers or the body the stub received

### Requirement: A token must name its client

The gateway SHALL refuse a valid token that has no agent claim, the one `AGENTGATEWAY_AGENT_CLAIM` names, or an empty one, with HTTP 403, before any route, decision or upstream. On laptops, DAE and UAT that claim is `azp`.

#### Scenario: no client in the token

- **WHEN** the caller-check gateway receives the Chat Completions request once with a valid token that has no `azp`, and once with one whose `azp` is the empty string
- **THEN** both return HTTP 403, and the stub upstream receives no request

### Requirement: Every gateway checks tokens from one configured issuer

Every gateway in `config/agentgateway/config.yaml` and `config.local.yaml` SHALL set `jwtAuth` in `strict` mode with exactly one provider, whose issuer, audience and key set URL come from `AGENTGATEWAY_JWT_ISSUER`, `AGENTGATEWAY_JWT_AUDIENCE` and `AGENTGATEWAY_JWKS_URL`. It SHALL never keep the token, and SHALL require a non-empty agent claim, the one `AGENTGATEWAY_AGENT_CLAIM` names.

#### Scenario: the files set the check

- **WHEN** both config files are parsed
- **THEN** every entry under `gateways` has `jwtAuth.mode` `strict` and one provider with issuer `${AGENTGATEWAY_JWT_ISSUER}`, audiences exactly `["${AGENTGATEWAY_JWT_AUDIENCE}"]` and `jwks.url` `${AGENTGATEWAY_JWKS_URL}`, no `preserveToken: true`, and an `authorization` rule that requires `"${AGENTGATEWAY_AGENT_CLAIM}" in jwt && jwt["${AGENTGATEWAY_AGENT_CLAIM}"] != ""`
- **AND** no listener, route or `llm` policy in either file sets a `jwtAuth` or `authorization` of its own

### Requirement: Each deployment trusts its own Keycloak

On a laptop and on DAE, the gateway SHALL trust the deployment's Keycloak realm, fetch its keys inside the compose network, and start only once Keycloak is healthy, because it can't start without the keys.

#### Scenario: on a laptop

- **WHEN** `docker compose --env-file deploy/.env.example -f deploy/compose/compose.yaml config --format json` runs
- **THEN** `services.agentgateway.environment` holds `AGENTGATEWAY_JWT_ISSUER` `http://127.0.0.1:8081/realms/auro`, `AGENTGATEWAY_JWKS_URL` `http://keycloak:8080/realms/auro/protocol/openid-connect/certs` and `AGENTGATEWAY_JWT_AUDIENCE` `auro-gateway`, and `services.agentgateway.depends_on.keycloak.condition` is `service_healthy`

#### Scenario: on DAE

- **WHEN** `docker compose --env-file deploy/compose/coolify.env.example -f deploy/compose/coolify.yaml config --format json` runs
- **THEN** `services.agentgateway.environment` holds `AGENTGATEWAY_JWT_ISSUER` equal to the example's `KEYCLOAK_PUBLIC_URL` followed by `/realms/auro`, and the same key set URL and audience as a laptop, and `services.agentgateway.depends_on.keycloak.condition` is `service_healthy`

#### Scenario: the keys can't be fetched

- **WHEN** the pinned image starts with `config.yaml`, the gateway's values from `deploy/compose/coolify.env.example`, `AGENTGATEWAY_JWT_ISSUER`, `AGENTGATEWAY_JWT_AUDIENCE` and the laptop's claim map set, and `AGENTGATEWAY_JWKS_URL` at a port where nothing listens
- **THEN** the container exits non-zero within 30 seconds, and its log holds `failed to load JWKS`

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

### Requirement: Log lines name the agent, never the subject

Each authenticated request's log line SHALL carry `auro.issuer` and `auro.subject`, the token's issuer and client. No log line SHALL carry a token, its `sub`, its `oid` or any other claim's value (ADR-022).

#### Scenario: what the log holds

- **WHEN** the scenarios above have run, the caller-check gateway has also received the Chat Completions request with a valid token that carries `scp` `Gateway.CallForUser` and `oid` `oid-canary-7a3f`, and its log is read
- **THEN** the line for the valid call holds `auro.issuer` with the key server's issuer and `auro.subject` `intake-agent`, and no line holds `subject-canary-91c2`, `oid-canary-7a3f`, the text of any token sent, or a `jwt.sub` or `jwt.oid` field

#### Scenario: the logging block

- **WHEN** both config files are parsed
- **THEN** `frontendPolicies.logging.remove` holds `jwt.sub` and `jwt.oid`, and `frontendPolicies.logging.add` maps `auro.issuer` to `jwt.iss` and `auro.subject` to `jwt["${AGENTGATEWAY_AGENT_CLAIM}"]`

### Requirement: Traces name the agent, never the subject

Where the gateway sends traces, each span SHALL carry `auro.issuer` and `auro.subject` from the token, and SHALL NOT carry `jwt.sub` or `jwt.oid`.

#### Scenario: the tracing block

- **WHEN** `config/agentgateway/config.local.yaml` is parsed
- **THEN** `frontendPolicies.tracing.attributes` maps `auro.issuer` to `jwt.iss` and `auro.subject` to `jwt["${AGENTGATEWAY_AGENT_CLAIM}"]`, and `frontendPolicies.tracing.remove` holds `jwt.sub` and `jwt.oid`

### Requirement: The intake agent can get a token from Keycloak

Both realm files SHALL hold a confidential `intake-agent` client that can use only two grants: client credentials, for the agent acting alone, and the OAuth device grant, for a person who signs in to it (ADR-035). Its secret SHALL come from `KEYCLOAK_INTAKE_AGENT_SECRET`, and its access tokens SHALL carry the audience `auro-gateway`, whichever grant issued them.

#### Scenario: the realm files

- **WHEN** `config/keycloak/auro-realm.json` and `auro-realm.dae.json` are parsed
- **THEN** each has a client `intake-agent` with `publicClient` false, `serviceAccountsEnabled` true, `standardFlowEnabled`, `implicitFlowEnabled` and `directAccessGrantsEnabled` false, `secret` `${KEYCLOAK_INTAKE_AGENT_SECRET}`, and a mapper that adds `auro-gateway` to the access token's audience, and the two clients are equal

#### Scenario: the device grant

- **WHEN** both realm files are parsed
- **THEN** each `intake-agent` client's `attributes` hold `oauth2.device.authorization.grant.enabled` `"true"`, and no other attribute whose name contains `grant` or `token.exchange` is `"true"`

#### Scenario: a real token

- **WHEN** the pinned Keycloak image imports `auro-realm.json` with `KC_HOSTNAME` `http://127.0.0.1:8081` and the test's secret, and the test asks its token endpoint for a client-credentials token as `intake-agent`
- **THEN** the token's `iss` is `http://127.0.0.1:8081/realms/auro`, its `aud` includes `auro-gateway`, and its `azp` is `intake-agent`

#### Scenario: a real device authorization

- **WHEN** that Keycloak runs, and the test posts the intake agent's client ID and the test's secret to its device endpoint, `/realms/auro/protocol/openid-connect/auth/device`
- **THEN** it answers HTTP 200 with a `device_code`, a `user_code` and a `verification_uri`, and the token endpoint answers that device code with `authorization_pending`

#### Scenario: a person's token from the device grant (walkthrough)

- **WHEN** on a laptop stack, the intake agent's device sign-in is finished as `maya.chen` at Keycloak's verification page
- **THEN** the token's `azp` is `intake-agent`, its `sub` is `a0000000-0000-4000-8000-000000000001`, it carries `sid`, and its `aud` includes `auro-gateway`

#### Scenario: a real token through the gateway

- **WHEN** the caller-check gateway runs beside that Keycloak, with the three JWT values and the three claim names set as a laptop's compose file sets them, and receives the Chat Completions request with that token
- **THEN** it returns HTTP 200, and its log line holds `auro.subject` `intake-agent`

#### Scenario: a missing secret

- **WHEN** `docker compose --env-file deploy/.env.example -f deploy/compose/compose.yaml config -q` runs with `KEYCLOAK_INTAKE_AGENT_SECRET` set to the empty string, then the same for `deploy/compose/coolify.yaml` with `deploy/compose/coolify.env.example`
- **THEN** each exits non-zero, naming the variable

### Requirement: The intake agent's client names its seeded principal

The Northwind seed SHALL give the principal keyed `intake-agent` an identity whose issuer is the seed's issuer, and whose subject is `intake-agent` unless `auro.seed_intake_agent_client_id` names another client.

#### Scenario: on a laptop

- **WHEN** the seed runs on a fresh database with neither setting
- **THEN** `registry.principal_identity` holds, for the principal keyed `intake-agent`, issuer `http://127.0.0.1:8081/realms/auro`, subject `intake-agent`, kind `oidc` and source `seeded`

#### Scenario: with another issuer

- **WHEN** the seed runs on a fresh database with `auro.seed_issuer` `https://login.microsoftonline.com/00000000-0000-4000-8000-00000000d3a0/v2.0` and `auro.seed_intake_agent_client_id` `00000000-0000-4000-8000-00000000a6e1`
- **THEN** that principal's identity has that issuer and that subject

### Requirement: The Applicant helper's connector app names its seeded principal

The Northwind seed SHALL give the principal keyed `applicant-helper` an identity whose issuer is the seed's issuer, and whose subject is `applicant-helper` unless `auro.seed_applicant_helper_client_id` names the client ID of its connector app.

#### Scenario: on a laptop

- **WHEN** the seed runs on a fresh database with neither setting
- **THEN** `registry.principal_identity` holds, for the principal keyed `applicant-helper`, issuer `http://127.0.0.1:8081/realms/auro`, subject `applicant-helper`, kind `oidc` and source `seeded`

#### Scenario: with another issuer

- **WHEN** the seed runs on a fresh database with `auro.seed_issuer` `https://login.microsoftonline.com/00000000-0000-4000-8000-00000000d3a0/v2.0` and `auro.seed_applicant_helper_client_id` `00000000-0000-4000-8000-00000000c0a1`
- **THEN** that principal's identity has that issuer and that subject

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
