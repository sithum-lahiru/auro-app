## MODIFIED Requirements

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

### Requirement: The Authorizer runs in the local stack

The local stack SHALL run the Authorizer built from the checkout as `authorizer`, on the compose network only, with a login that holds `auro_authorizer`. On a laptop the gateway SHALL publish only its model and MCP ports.

#### Scenario: the services

- **WHEN** `docker compose --env-file deploy/.env.example -f deploy/compose/compose.yaml config --format json` runs
- **THEN** `services.authorizer` builds `cmd/authorizer/Dockerfile` from the repo root with `pull_policy` `build`, has no `ports`, a healthcheck that runs `/authorizer -healthcheck`, a `DATABASE_URL` for user `auro_authorizer_login` at host `postgres`, and waits for `postgres` to be healthy, and `services.agentgateway.ports` is exactly `127.0.0.1:4000` to 4000 and `127.0.0.1:4002` to 4002
