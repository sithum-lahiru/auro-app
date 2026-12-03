# gateway-decisions Specification

## Purpose
How the gateway asks the Authorizer about every model call, what it tells the Authorizer about the caller, and how it honours the answer, so only an allowed call reaches a model.

## Requirements

### Requirement: Every model call asks the Authorizer, and fails closed

The gateway's model listener, `gateways.default`, SHALL send every call that passes the caller check, with its body, to the Authorizer at `authorizer:9090` over gRPC. It SHALL block the call when the Authorizer is down, slow past 500 ms or erroring, and SHALL never cache an answer. The MCP listener asks the Authorizer through ExtMcp instead (`mcp-route`).

design.md's test strategy defines "the end-to-end stack" and "a valid token". A person runs the scenarios marked "(walkthrough)", and the rest are locked.

#### Scenario: the block

- **WHEN** both config files are parsed
- **THEN** `gateways.default.extAuthz` has host `authorizer:9090`, gRPC, `failureMode` `deny`, `includeRequestBody.maxRequestBytes` 8388608, `policies.http.requestTimeout` `500ms` and no `cache`, and `frontendPolicies.http.maxBufferSize` is 16777216

#### Scenario: the Authorizer is stopped

- **WHEN** the end-to-end stack's Authorizer container is stopped, and the gateway receives a Chat Completions request for `model-x` with a valid token
- **THEN** it returns HTTP 403 with the plain-text body `authorization failed` within 1 second, and the stub upstream receives no request

### Requirement: The Authorizer gets the agent from the token's client

The model listener SHALL pass the Authorizer four values through `extAuthz`: `auro_issuer` from the token's `iss`, `auro_subject` from the claim `AGENTGATEWAY_AGENT_CLAIM` names, and the person's two, `auro_obo_issuer` and `auro_obo_subject`, as "The Authorizer gets the person from a user's token" gives them. The MCP route passes the same four through its processor (`mcp-route`).

#### Scenario: the config

- **WHEN** both config files are parsed
- **THEN** `gateways.default.extAuthz` metadata names one namespace, `auro`, whose expression builds exactly four keys: `auro_issuer` from `jwt.iss`, `auro_subject` from `jwt["${AGENTGATEWAY_AGENT_CLAIM}"]`, `auro_obo_issuer` and `auro_obo_subject`

#### Scenario: the decision names the agent

- **WHEN** the end-to-end stack's gateway receives a say-hello request for `model-x` with a valid token, and returns HTTP 200
- **THEN** within 5 seconds `decisions.decision` holds a row for it whose `actor_id` is the principal keyed `intake-agent` and whose `on_behalf_of_id` is null

### Requirement: The Authorizer gets the person from a user's token

The gateway SHALL send the person an agent acts for only on a person's token: one that carries the claim `AGENTGATEWAY_DELEGATION_CLAIM` names, and a non-empty value for the claim `AGENTGATEWAY_PERSON_CLAIM` names, and whose `idtyp`, if it has one, isn't `app`. Then `auro_obo_issuer` SHALL be the token's `iss`, and `auro_obo_subject` the person claim's value. On any other token both SHALL be empty strings. The gateway SHALL never send one without the other.

#### Scenario: the config

- **WHEN** both config files are parsed
- **THEN** in `gateways.default.extAuthz`'s `auro` expression, `auro_obo_issuer` is `jwt.iss` and `auro_obo_subject` is `jwt["${AGENTGATEWAY_PERSON_CLAIM}"]` under one condition, `"${AGENTGATEWAY_DELEGATION_CLAIM}" in jwt && "${AGENTGATEWAY_PERSON_CLAIM}" in jwt && jwt["${AGENTGATEWAY_PERSON_CLAIM}"] != "" && !(has(jwt.idtyp) && jwt.idtyp == "app")`, and each is `""` otherwise, as design.md's decision 4 writes it

#### Scenario: the decision names the person

- **WHEN** the end-to-end stack runs with the laptop's claim map, `azp`, `sub` and `sid`, and its gateway receives a say-hello request for `model-x` with a valid token that also carries `sid` and has `sub` `a0000000-0000-4000-8000-000000000001`, the subject the seed gives `maya.chen`
- **THEN** within 5 seconds `decisions.decision` holds a row for it whose `actor_id` is the principal keyed `intake-agent` and whose `on_behalf_of_id` is the principal keyed `maya.chen`, whatever the call's answer

#### Scenario: Entra's claim map

- **WHEN** an end-to-end stack runs with Entra's claim map, `azp`, `oid` and `scp`, and its gateway receives the say-hello request with a valid token whose `azp` is `applicant-helper`, the subject the seed gives the Applicant helper, and that also carries `scp` `Gateway.CallForUser` and `oid` `a0000000-0000-4000-8000-000000000001`
- **THEN** within 5 seconds that call's row has `actor_id` the principal keyed `applicant-helper`, `on_behalf_of_id` the principal keyed `maya.chen`, and a `reason_code` that isn't `unknown_principal`, whatever else the answer is

#### Scenario: an app's own token names no person

- **WHEN** that Entra-map stack's gateway receives the say-hello request once with a valid token that carries `oid` `sp-oid-canary-2b9c` and `roles` `["Gateway.Call"]` but no `scp`, and once with a valid token that carries that `oid`, `scp` `/` and `idtyp` `app`
- **THEN** within 5 seconds `decisions.decision` holds a row for each call, and both rows' `on_behalf_of_id` is null

### Requirement: Only an allow lets a call through

The gateway SHALL let a model call reach a provider only when the Authorizer allows it, and SHALL pass the Authorizer's status, headers and body to the caller on any other answer.

#### Scenario: an unknown agent

- **WHEN** the end-to-end stack's gateway receives the say-hello request with a valid token whose `azp` is `unknown-agent`
- **THEN** it returns HTTP 403 with `error.type` `auro_denied` and `error.code` `unknown_principal`, and the stub upstream receives no request

#### Scenario: a token without a client

- **WHEN** the end-to-end stack's gateway receives the say-hello request with a valid token that has no `azp`
- **THEN** it returns HTTP 403, the stub upstream receives no request, and `decisions.decision` gains no row

#### Scenario: no model named

- **WHEN** the end-to-end stack's gateway receives `GET /v1/models` with a valid token
- **THEN** it returns HTTP 403 with `error.code` `invalid_request`, and the stub upstream receives no request

### Requirement: The Authorizer's route picks the model

Callers SHALL ask for `model-x`, `model-y` or `model-c`, and the gateway SHALL send each allowed call to the internal target for the registry key the Authorizer returns as `route`. No target SHALL answer when no `route` matches, and no target SHALL be reachable by name.

#### Scenario: the routes

- **WHEN** both config files are parsed
- **THEN** `llm.virtualModels` is exactly `model-x`, `model-y` and `model-c`, each with one conditional target per registered key, three in all, every target with a `when` on `extauthz.route`, and every model under `llm.models` is `visibility: internal`

#### Scenario: a call is moved

- **WHEN** the end-to-end stack's gateway receives a Chat Completions request for `model-x` with a valid token and `x-auro-data-classes: pii`
- **THEN** the call returns HTTP 200, the stub upstream received it on `model-y`'s target's path and model, not on `model-x`'s, and the call's `decisions.decision` row has `routed_to_id` set to the resource keyed `model-y`

#### Scenario: a call to Model C is moved

- **WHEN** the end-to-end stack's gateway receives a Chat Completions request for `model-c` with a valid token and `x-auro-data-classes: pii`
- **THEN** the call returns HTTP 200, the stub upstream received it on `/openai/v1/chat/completions` with `gpt-4o` and nothing on `/v1/messages`, and the call's `decisions.decision` row has `resource_id` set to the resource keyed `model-c` and `routed_to_id` to the resource keyed `model-y`

#### Scenario: Model C is allowed

- **WHEN** the end-to-end stack's gateway receives a Chat Completions request for `model-c` with a valid token and no `x-auro-data-classes`
- **THEN** the call returns HTTP 200, the stub upstream received it on `/v1/messages`, and the call's `decisions.decision` row has `result` `allow`, `resource_id` set to the resource keyed `model-c`, and `routed_to_id` null

#### Scenario: a target by name

- **WHEN** the end-to-end stack's gateway receives a request for `target-model-x`, then one for `target-model-c`, each with a valid token
- **THEN** each returns HTTP 403 with `error.code` `unknown_resource`, and the stub upstream receives no request

### Requirement: Auro's headers never reach a model

The gateway SHALL remove `x-auro-data-classes`, `x-auro-purpose` and `x-auro-approval-token` before a call reaches a provider, after the Authorizer has read them.

#### Scenario: the caller's declarations

- **WHEN** the end-to-end stack's gateway receives an allowed say-hello request for `model-x` carrying `x-auro-data-classes: internal` and `x-auro-purpose: case_intake`
- **THEN** the stub upstream received neither header

#### Scenario: an approval token, before approvals exist

- **WHEN** the end-to-end stack's gateway receives the say-hello request with a valid token and `x-auro-approval-token: token-canary-5e1d`
- **THEN** it returns HTTP 403 with `error.code` `approval_invalid`, and the stub upstream receives no request

### Requirement: The Authorizer runs in the local stack

The local stack SHALL run the Authorizer built from the checkout as `authorizer`, on the compose network only, with a login that holds `auro_authorizer`. On a laptop the gateway SHALL publish only its model and MCP ports.

#### Scenario: the services

- **WHEN** `docker compose --env-file deploy/.env.example -f deploy/compose/compose.yaml config --format json` runs
- **THEN** `services.authorizer` builds `cmd/authorizer/Dockerfile` from the repo root with `pull_policy` `build`, has no `ports`, a healthcheck that runs `/authorizer -healthcheck`, a `DATABASE_URL` for user `auro_authorizer_login` at host `postgres`, and waits for `postgres` to be healthy, and `services.agentgateway.ports` is exactly `127.0.0.1:4000` to 4000 and `127.0.0.1:4002` to 4002

### Requirement: The demo's model path runs through the real Authorizer

On a laptop, the gateway and the real Authorizer SHALL allow, route and deny scene 3's calls, and block every call while the Authorizer is stopped. The walkthrough SHALL record the p95 of 300 calls through the gateway.

#### Scenario: scene 3 on a laptop (walkthrough)

- **WHEN** `make up` and `make db-reset` have run, and the README's walkthrough sends with the intake agent's token: say hello to `model-x`; the same with `x-auro-data-classes: pii`; a call that a seeded rule denies; one more after `docker compose stop authorizer`; and, with the Authorizer started again, 300 say-hello calls
- **THEN** the first returns HTTP 200; the second returns HTTP 200 and its decision row's `routed_to_id` is the resource keyed `model-y`, which is how a laptop shows the move, since both targets reach Ollama; the third returns HTTP 403 with Auro's error body; the fourth returns HTTP 403 with `authorization failed`; and the Authorizer's next `authorizer.latency` line for `gateway` gives the p95, which goes on AURO-8's ticket

### Requirement: DAE gets real provider credentials only behind the checks

On DAE, the intake agent's identity row SHALL be inserted before its client is added. The provider credentials SHALL stay placeholders until both are there, `keycloak` is shown to resolve only to DAE's own Keycloak, and the deployed gateway refuses a call without a token, sends a tokened call to the Authorizer, and blocks calls while the Authorizer is stopped.

#### Scenario: the order on DAE (walkthrough)

- **WHEN** DAE runs this change with placeholder provider values, the runbook has inserted the intake agent's identity row with DAE's issuer and then added the `intake-agent` client in DAE's admin console, and the runbook's commands, from the `connect` container, resolve `keycloak`, then send the say-hello request without a token, with the intake agent's token from `http://keycloak:8080`, and again with the token while `authorizer` is stopped
- **THEN** `keycloak` resolves only to the address Coolify's host gives for DAE's own Keycloak container, the first request returns HTTP 401, the second reaches a provider and gets its refusal of the placeholder, and the third returns HTTP 403
- **AND** only then are the real values set in Coolify, and after a redeploy the tokened call returns HTTP 200 with a non-empty `choices[0].message.content`

### Requirement: UAT runs the gateway with Entra and its managed identity

On UAT, the gateway SHALL check tokens from the demo tenant, SHALL name the person on a user's token, and SHALL reach Azure OpenAI in Canada East as the `auro-uat-gateway` managed identity, with no client secret.

#### Scenario: UAT's gateway holds no secret

- **WHEN** `docker compose --env-file deploy/compose/coolify.uat.env.example -f deploy/compose/coolify.uat.yaml config --format json` runs
- **THEN** `services.agentgateway` uses the `auro-agentgateway` image with `pull_policy: always`, `restart: unless-stopped` and no `ports`, it exposes exactly `4000` and `4002`, its environment holds `AZURE_CLIENT_ID` and `AZURE_OPENAI_RESOURCE` equal to the example's values, and no variable of its environment has a name ending in `_SECRET`

#### Scenario: a call on UAT (walkthrough)

- **WHEN** UAT runs `agentgateway` with the demo tenant's three values, Entra's claim map and `AZURE_CLIENT_ID` set to the gateway identity's client ID, and the intake agent app's token is sent with a say-hello request for `model-y`
- **THEN** it returns HTTP 200 with a non-empty `choices[0].message.content`, and the response's `model` is `gpt-4o-2024-11-20`

#### Scenario: a person on UAT (walkthrough)

- **WHEN** UAT's seed holds the demo tenant's people (AURO-76) and the Applicant helper's client ID, and a say-hello request for `model-y` carries a token Maya got for the gateway API app through the Applicant helper's connector app
- **THEN** its `decisions.decision` row's `actor_id` is the principal keyed `applicant-helper`, its `on_behalf_of_id` the principal keyed `maya.chen`, and its `reason_code` isn't `unknown_principal`, whatever else the answer is
