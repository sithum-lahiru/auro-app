# repo-scaffolding

## MODIFIED Requirements

### Requirement: The local stack starts with one command

`make up` SHALL start Postgres 16, Keycloak, Ollama and agentgateway from `deploy/compose/compose.yaml`, each image pinned by digest. It SHALL import the `auro` realm from `config/keycloak/auro-realm.json` and pull the model named by `OLLAMA_MODEL` on first start, return only once every service is ready, and fail fast on a missing required variable.

#### Scenario: up on a laptop

- **WHEN** `.env` is copied from `deploy/.env.example` and `make up` runs on a laptop with Docker
- **THEN** `docker compose ps` shows `postgres`, `keycloak`, `ollama` and `agentgateway` running, each one with a healthcheck reports `healthy`, and `http://127.0.0.1:8081/realms/auro/.well-known/openid-configuration` returns an issuer ending in `/realms/auro`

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

## ADDED Requirements

### Requirement: A chat request reaches the local model through agentgateway

agentgateway SHALL serve an OpenAI-compatible chat completions endpoint on `127.0.0.1:4000`, with one route to Ollama, configured only from `config/agentgateway/`.

#### Scenario: say hello

- **WHEN** `make up` has returned and `curl -s http://127.0.0.1:4000/v1/chat/completions -H 'content-type: application/json' -d '{"model":"qwen2.5:0.5b","messages":[{"role":"user","content":"Say hello"}]}'` runs, with the model set to `OLLAMA_MODEL`
- **THEN** it returns HTTP 200 with a non-empty `choices[0].message.content`

#### Scenario: a call works without the collector

- **WHEN** `make up` has returned without `OBSERVE`, so no collector is running, and the say-hello request runs
- **THEN** it returns HTTP 200, and `agentgateway` is still running afterwards

### Requirement: Calls through agentgateway show up in Langfuse

`make up OBSERVE=1` SHALL also start the OpenTelemetry collector and Langfuse v4, with its organisation, project, API keys and first user created from `.env` on first start. agentgateway SHALL send each call's trace through the collector to Langfuse, with the model, token counts and latency, and without prompt or completion text (ADR-022).

#### Scenario: the call is a trace

- **WHEN** `make up OBSERVE=1` has returned and the say-hello request runs
- **THEN** within 60 seconds, `GET http://127.0.0.1:3000/api/public/v2/observations?fields=core,basic,model,usage`, with the project's public and secret keys as basic auth, lists an observation for the call naming the model, with input and output token counts

#### Scenario: no prompt content in the trace

- **WHEN** every observation with that call's `traceId` is fetched from the same API with `fields=core,io,metadata`
- **THEN** none of them contains the text `Say hello` or the model's reply

#### Scenario: sign in

- **WHEN** a developer opens `http://127.0.0.1:3000` and signs in with the user from `.env`
- **THEN** the project from `.env` is listed and shows the trace

### Requirement: Local state survives a restart

Langfuse's project and traces SHALL live in its own Postgres container and named volumes, apart from Auro's database. `make down` SHALL stop every service in every profile and keep those volumes, `make down VOLUMES=1` SHALL drop them, and `make db-reset` SHALL leave them alone.

#### Scenario: db-reset leaves Langfuse alone

- **WHEN** a trace exists and `make db-reset` runs
- **THEN** the v2 observations API still lists that trace's observations

#### Scenario: Langfuse survives

- **WHEN** a trace exists, then `make down` and `make up OBSERVE=1` run
- **THEN** the v2 observations API still lists that trace's observations, and the project's keys still work

#### Scenario: down stops every profile

- **WHEN** `make down` runs after `make up OBSERVE=1`
- **THEN** `docker ps -a --filter label=com.docker.compose.project=auro` lists no container

#### Scenario: VOLUMES=1 starts clean

- **WHEN** a trace exists, then `make down VOLUMES=1` and `make up OBSERVE=1` run
- **THEN** the v2 observations API, with the keys from `.env`, lists no observations

### Requirement: The local stack is documented where it runs

`deploy/compose/README.md` SHALL list every service with its address and how to sign in, the smoke test, `OBSERVE=1`, and what to do when Ollama has no model yet.

#### Scenario: the README's smoke test runs as written

- **WHEN** a developer runs the README's smoke test from a fresh clone with `.env` copied from `deploy/.env.example`
- **THEN** every command in it succeeds and the trace is found in Langfuse
