# repo-scaffolding

## MODIFIED Requirements

### Requirement: The local stack starts with one command

`make up` SHALL start Postgres 16, Keycloak, Ollama, agentgateway and the Authorizer from `deploy/compose/compose.yaml`. Every image but the Authorizer's SHALL be pinned by digest, and the Authorizer's SHALL be built from this checkout. It SHALL import the `auro` realm and pull the `OLLAMA_MODEL` model on first start, return only once every service is ready, even on a database with no rules, and fail fast on a missing required variable.

#### Scenario: up on a laptop

- **WHEN** `.env` is copied from `deploy/.env.example` and `make up` runs on a laptop with Docker
- **THEN** `docker compose ps` shows `postgres`, `keycloak`, `ollama`, `agentgateway` and `authorizer` running, each one with a healthcheck reports `healthy`, and `http://127.0.0.1:8081/realms/auro/.well-known/openid-configuration` returns an issuer ending in `/realms/auro`

#### Scenario: a missing variable

- **WHEN** a required variable is removed from `.env` and `make up` runs
- **THEN** Compose exits non-zero naming the variable

#### Scenario: the model is pulled on first start

- **WHEN** `make up` runs with no Ollama volume
- **THEN** it returns only after `docker compose exec ollama ollama list` would list the model named by `OLLAMA_MODEL`

#### Scenario: Langfuse stays off by default

- **WHEN** `make down` has run and `make up` runs without `OBSERVE`
- **THEN** `docker ps -a --filter label=com.docker.compose.project=auro` lists no `otel-collector`, Langfuse, `langfuse-db`, ClickHouse, Redis or MinIO container

#### Scenario: the registry's port stays free

- **WHEN** `make up` has returned
- **THEN** nothing in the stack listens on `127.0.0.1:8080`, so `cmd/registry` can start there

#### Scenario: the Authorizer isn't published

- **WHEN** `make up` has returned
- **THEN** nothing on the laptop answers on `127.0.0.1:9090`, and `docker compose exec authorizer /authorizer -healthcheck` exits 0

### Requirement: A chat request reaches the local model through agentgateway

agentgateway SHALL serve an OpenAI-compatible chat completions endpoint on `127.0.0.1:4000`, configured only from `config/agentgateway/config.local.yaml`, where the registered names `model-x` and `model-y` both reach the local model named by `OLLAMA_MODEL`. No provider credential SHALL be needed for either. A call SHALL need a token from the local realm and the Authorizer's allow.

These scenarios run by hand, as they did under AURO-5, because they need Ollama and a pulled model. "The token" is the `access_token` from the first scenario, and each runs after `make db-reset`.

#### Scenario: get a token

- **WHEN** `make up` and `make db-reset` have returned and `curl -s http://127.0.0.1:8081/realms/auro/protocol/openid-connect/token -d grant_type=client_credentials -d client_id=intake-agent -d client_secret="$KEYCLOAK_INTAKE_AGENT_SECRET"` runs, with the secret from `.env`
- **THEN** it returns HTTP 200 with a non-empty `access_token`

#### Scenario: say hello

- **WHEN** `curl -s http://127.0.0.1:4000/v1/chat/completions -H "authorization: Bearer $TOKEN" -H 'content-type: application/json' -d '{"model":"model-x","messages":[{"role":"user","content":"Say hello"}]}'` runs with `TOKEN` set to the token, and again with `model-y`
- **THEN** each returns HTTP 200 with a non-empty `choices[0].message.content`

#### Scenario: no token

- **WHEN** the say-hello request runs without its `authorization` header
- **THEN** it returns HTTP 401, and `agentgateway` is still running afterwards

#### Scenario: no rules yet

- **WHEN** `make down VOLUMES=1` and `make up` have run, without `make db-reset`, and the say-hello request runs with a token
- **THEN** it returns HTTP 403 with `error.code` `unavailable`, and `agentgateway` and `authorizer` are still running afterwards

#### Scenario: a call works without the collector

- **WHEN** `make up` has returned without `OBSERVE`, so no collector is running, and the say-hello request runs
- **THEN** it returns HTTP 200, and `agentgateway` is still running afterwards

#### Scenario: the local model's own name is refused

- **WHEN** the say-hello request names the value of `OLLAMA_MODEL` instead of `model-x`
- **THEN** it returns HTTP 403 with `error.code` `invalid_request`, because the Authorizer is asked before the model is resolved, and the name's `:` tag can't be in a registry key

### Requirement: Calls through agentgateway show up in Langfuse

`make up OBSERVE=1` SHALL also start the OpenTelemetry collector and Langfuse v4, with its organisation, project, API keys and first user created from `.env` on first start. agentgateway SHALL send each call's trace through the collector to Langfuse, with the model, token counts, latency and the caller's issuer and client, and without prompt or completion text or the token's subject (ADR-022).

#### Scenario: the call is a trace

- **WHEN** `make up OBSERVE=1` has returned and the say-hello request runs
- **THEN** within 60 seconds, `GET http://127.0.0.1:3000/api/public/v2/observations?fields=core,basic,model,usage`, with the project's public and secret keys as basic auth, lists an observation for the call naming the model, with input and output token counts

#### Scenario: no prompt content in the trace

- **WHEN** every observation with that call's `traceId` is fetched from the same API with `fields=core,io,metadata`
- **THEN** none of them contains the text `Say hello` or the model's reply

#### Scenario: sign in

- **WHEN** a developer opens `http://127.0.0.1:3000` and signs in with the user from `.env`
- **THEN** the project from `.env` is listed and shows the trace

#### Scenario: the caller is on the trace

- **WHEN** the same observations are read, and the token's `sub` is decoded from its payload
- **THEN** the call's server observation carries `auro.issuer` `http://127.0.0.1:8081/realms/auro` and `auro.subject` `intake-agent`, and none of them contains the token's `sub` or a `jwt.sub` attribute
