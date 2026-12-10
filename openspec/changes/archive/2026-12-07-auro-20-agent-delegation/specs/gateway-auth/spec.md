## MODIFIED Requirements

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
