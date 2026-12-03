# repo-scaffolding Specification

## Purpose

What the repository's scaffold guarantees on every laptop and runner (AURO-68, ADR-002, ADR-006): every toolchain pinned and installed by mise, one `make check` across Go, Python and the console, generated code that comes only from the generators, console rules held by lint, one image per shipped service, a one-command local stack, a bootstrap CI workflow on every pull request, and dependencies watched by Dependabot.

## Requirements

### Requirement: Toolchains are pinned and installable

`.mise.toml` SHALL pin every toolchain the repository needs (go, python, node, uv, yarn, lefthook, jq, golangci-lint, buf, openspec) to an exact version, and a fresh clone SHALL get all of them from `mise install`.

#### Scenario: fresh clone

- **WHEN** a fresh clone runs `mise install` and `lefthook install`
- **THEN** both exit 0 and `mise ls --current` lists every tool in `.mise.toml` as installed

### Requirement: One check runs every language

`make check` SHALL run lint, types and unit tests for Go, Python and the console, plus the generated-code check, and SHALL exit non-zero if any of them fails.

#### Scenario: green on a fresh clone

- **WHEN** `make check` runs on a fresh clone after `mise install`
- **THEN** it exits 0 and its output shows gofmt, go vet, golangci-lint and go test; uv sync, ruff check, ruff format, pyright and pytest for all four services; biome ci, tsc, vitest and vite build

#### Scenario: a failing language fails the check

- **WHEN** a Go test is made to fail and `make check` runs
- **THEN** it exits non-zero

#### Scenario: the languages run apart

- **WHEN** `make check-go`, `make check-python`, `make check-console` and `make check-generated` run one at a time
- **THEN** each exits 0 without invoking the other languages' toolchains

### Requirement: Generated code comes only from the generators

`make generate` SHALL produce every generated path from `api/typespec`, `proto/` and the generator configs, and `make check` SHALL fail when a generated path is dirty, untracked or hand-edited.

#### Scenario: generate is idempotent

- **WHEN** `make generate` runs twice
- **THEN** after the second run `git status --porcelain` is empty for `api/openapi`, `api/jsonschema`, `internal/api/generated`, `internal/generated`, `console/src/shared/api`, `console/src/generated` and `python/models/src/auro_models/generated`

#### Scenario: a hand edit is caught

- **WHEN** one line under `api/openapi/` is changed by hand and `make check` runs
- **THEN** `check-generated` exits non-zero naming the dirty path

### Requirement: Console rules are enforced by lint

Biome SHALL fail on a `style` prop, on `react-aria-components` imported outside `console/src/shared/components/ui/`, and on the generated API client imported outside `services/` and `hooks/` folders.

#### Scenario: a primitive outside the ui folder

- **WHEN** a file under `console/src/features/` imports `react-aria-components` and `make check-console` runs
- **THEN** biome exits non-zero on that import

#### Scenario: an inline style

- **WHEN** a component sets a `style` prop and `make check-console` runs
- **THEN** biome exits non-zero on that prop

### Requirement: Every shipped service has an image

`make images` SHALL build one image per shipped service, named `registry.typeb-lab.online/auro-<service>:dev`, from a Dockerfile beside the service, with base images pinned by digest, and SHALL never push.

#### Scenario: seven images

- **WHEN** `make images` runs
- **THEN** `docker image ls` lists `auro-authorizer`, `auro-registry`, `auro-hooks`, `auro-connect`, `auro-evidence`, `auro-redact` and `auro-teams-bot` tagged `:dev`, and `docker run --rm registry.typeb-lab.online/auro-registry:dev -version` prints a version and a commit

#### Scenario: the registry image carries the console

- **WHEN** the registry image runs
- **THEN** a request to the console's fixed path returns the built `index.html`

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

### Requirement: A chat request reaches the local model through agentgateway

agentgateway SHALL serve an OpenAI-compatible chat completions endpoint on `127.0.0.1:4000`, configured only from `config/agentgateway/config.local.yaml`, where the registered names `model-x`, `model-y` and `model-c` each reach the local model named by `OLLAMA_MODEL`. No provider credential SHALL be needed for any of them. A call SHALL need a token from the local realm and the Authorizer's allow.

These scenarios run by hand, as they did under AURO-5, because they need Ollama and a pulled model. "The token" is the `access_token` from the first scenario, and each runs after `make db-reset`.

#### Scenario: get a token

- **WHEN** `make up` and `make db-reset` have returned and `curl -s http://127.0.0.1:8081/realms/auro/protocol/openid-connect/token -d grant_type=client_credentials -d client_id=intake-agent -d client_secret="$KEYCLOAK_INTAKE_AGENT_SECRET"` runs, with the secret from `.env`
- **THEN** it returns HTTP 200 with a non-empty `access_token`

#### Scenario: say hello

- **WHEN** `curl -s http://127.0.0.1:4000/v1/chat/completions -H "authorization: Bearer $TOKEN" -H 'content-type: application/json' -d '{"model":"model-x","messages":[{"role":"user","content":"Say hello"}]}'` runs with `TOKEN` set to the token, then again with `model-y`, then with `model-c`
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

### Requirement: A bootstrap workflow runs the checks on every pull request

`.github/workflows/ci.yml` SHALL run on pull requests on `[self-hosted, Linux]`, with every action pinned to a commit SHA, and SHALL run `scripts/check-branch.sh`, `scripts/check-pr-title.sh`, `scripts/check-pr-size.sh` and `make check`.

#### Scenario: green sub PR

- **WHEN** a sub PR of this change opens
- **THEN** the `CI / check` job runs and reports success

#### Scenario: a bad branch name

- **WHEN** a draft PR opens from a branch named `wrong-name`
- **THEN** the job fails on `check-branch.sh`

### Requirement: Dependencies are watched

`.github/dependabot.yml` SHALL cover `github-actions`, `docker`, `gomod`, `uv` and `npm` weekly, with minor and patch updates grouped.

#### Scenario: a valid Dependabot config

- **WHEN** the file is on the default branch
- **THEN** the repository's Dependabot page lists the five ecosystems with no configuration error
