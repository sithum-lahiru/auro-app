## MODIFIED Requirements

### Requirement: The local stack starts with one command

`make up` SHALL start Postgres 16, Keycloak, Ollama, agentgateway, the Authorizer and the case system from `deploy/compose/compose.yaml`. Every image but the Authorizer's and the case system's SHALL be pinned by digest, and those two SHALL be built from this checkout. It SHALL import the `auro` realm and pull the `OLLAMA_MODEL` model on first start, return only once every service is ready, even on a database with no rules, and fail fast on a missing required variable.

#### Scenario: up on a laptop

- **WHEN** `.env` is copied from `deploy/.env.example` and `make up` runs on a laptop with Docker
- **THEN** `docker compose ps` shows `postgres`, `keycloak`, `ollama`, `agentgateway`, `authorizer` and `case-system` running, each one with a healthcheck reports `healthy`, and `http://127.0.0.1:8081/realms/auro/.well-known/openid-configuration` returns an issuer ending in `/realms/auro`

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
