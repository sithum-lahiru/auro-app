# model-gateway Specification

## Purpose
The gateway's model routes: one OpenAI-compatible endpoint, where each registered model's name reaches the backend its config names, configured only from files in the repo, and safe to run before any caller check exists.

## Requirements

### Requirement: A registered name reaches whichever backend the config names

agentgateway SHALL serve Chat Completions at `/v1/chat/completions`, and send each call the Authorizer allows to the backend its config names for the registry key the Authorizer returns as the route: Azure OpenAI, Anthropic, OpenAI or Ollama. The caller SHALL send a token from the deployment's issuer and no provider credential, and every answer SHALL be in the Chat Completions shape.

People run the "(walkthrough)" scenarios and CI's `secret-scan` job the secret-scan one. AURO-7 locked the rest before the gateway checked callers. AURO-8 restated the ones its token and its Authorizer changed, and didn't lock them again (ADR-008).

AURO-8's design.md defines "the end-to-end stack" and "a valid token". The stack's gateway is AURO-7's stubbed gateway: a copy of the shipped `config.yaml` whose providers point at the stack's stub upstream, with a fourth provider, `local`. It runs with the three JWT values at the stack's key server, the laptop's claim names, `azp`, `sub` and `sid`, and the stack's Authorizer at `authorizer:9090`. Where a scenario starts the pinned image on its own, "a key server" serves the key set the gateway fetches at start.

#### Scenario: the same request, four backends

- **WHEN** the end-to-end stack is started four times, with `target-model-x` referencing `openai`, then `anthropic`, then `azure`, then `local`, changing only its `reference` and `params.model`, and each time its gateway receives the same Chat Completions body for `model-x` with a valid token
- **THEN** each call returns HTTP 200 with a non-empty `choices[0].message.content`, and the stub upstream received `gpt-4o-2024-11-20` on `/v1/chat/completions`, `claude-sonnet-4-5-20250929` on `/v1/messages`, `gpt-4o` on `/openai/v1/chat/completions`, and the `params.model` the test set for `local` on `/v1/chat/completions`, in that order

#### Scenario: the shipped routes

- **WHEN** the end-to-end stack's gateway, unchanged apart from the stub upstream, receives one Chat Completions body for `model-x` and one for `model-y`, each with a valid token
- **THEN** both return HTTP 200, and the stub upstream received `gpt-4o-2024-11-20` on `/v1/chat/completions` and `gpt-4o` on `/openai/v1/chat/completions`

#### Scenario: Anthropic's request and reply are translated

- **WHEN** the end-to-end stack's gateway, with `target-model-x` referencing `anthropic`, receives with a valid token a body for `model-x` with a system message and a user message, then the same with `"stream": true`, then the same with one function in `tools` and a `tool_choice` naming it
- **THEN** the stub upstream received the system text in `system`, a `max_tokens`, and the tool with an `input_schema`. The caller got a `chat.completion`, then `chat.completion.chunk` events ending in `[DONE]`, then that function's name in `choices[0].message.tool_calls[0].function.name`

#### Scenario: a live call to each backend (walkthrough)

- **WHEN** `make up` and `make db-reset` have run, real values for OpenAI, Anthropic and Azure are exported in the shell, and the plain request in the README's "Check the hosted routes" is sent with the intake agent's token to `model-x` on OpenAI, to `model-x` on Anthropic, and to `model-y` on Azure, as that section runs each
- **THEN** each call returns HTTP 200 with a non-empty `choices[0].message.content`

#### Scenario: streaming and a tool call (walkthrough)

- **WHEN** the README's streamed request and its forced-tool request are sent the same three ways
- **THEN** the streamed call returns `chat.completion.chunk` events ending in `[DONE]`, and the other returns the tool's name in `choices[0].message.tool_calls[0].function.name`

### Requirement: Only registered names answer

Callers SHALL reach a model only by a public name in the gateway's config file, and every public name SHALL be a registry key. The targets behind those names SHALL be internal. The gateway SHALL refuse any other name, and a request that names no model, without calling an upstream.

#### Scenario: an unknown model

- **WHEN** the end-to-end stack's gateway receives, with a valid token, a Chat Completions request whose `model` is `not-a-model`, and another whose `model` is `gpt-4o-2024-11-20`
- **THEN** both return HTTP 403 with `error.code` `unknown_resource`, and the stub upstream receives no request

#### Scenario: the models are listed

- **WHEN** both config files are parsed
- **THEN** the names callers can ask for, under `llm.virtualModels`, are exactly `model-x` and `model-y`, and every model under `llm.models` is `visibility: internal` and named `target-` followed by one of them

#### Scenario: a listing is refused

- **WHEN** the end-to-end stack's gateway receives `GET /v1/models` with a valid token
- **THEN** it returns HTTP 403 with `error.code` `invalid_request`, and the stub upstream receives no request

### Requirement: The laptop's config is the shipped config with local targets

`config/agentgateway/config.local.yaml` SHALL equal `config/agentgateway/config.yaml` apart from `frontendPolicies.tracing`, `llm.providers`, and each model's `provider` and `params`, so what a laptop runs is what ships. Every laptop model SHALL reference the one local provider.

#### Scenario: the two files agree

- **WHEN** both files are parsed, `frontendPolicies.tracing` is removed from the laptop's, then its `frontendPolicies` if that leaves it empty, and `llm.providers` and each model's `provider` and `params` are removed from both
- **THEN** the two documents are equal, and every model in the laptop's file references a provider whose `provider` is `ollama`

#### Scenario: the shipped file names no laptop host

- **WHEN** `config/agentgateway/config.yaml` is searched for `ollama` and `otel-collector`
- **THEN** neither appears

### Requirement: The gateway runs one pinned release, from files in git

Every place that names agentgateway SHALL name the same release and digest. Both config files SHALL set `config.storage.mode` to `readOnly`, and SHALL load in that release with the values from their env example, the three JWT values and the three claim names. A request without a token answered with 401 shows a file loaded, because the check needs nothing outside the gateway but the key set.

#### Scenario: one pin

- **WHEN** the `agentgateway` image in `deploy/compose/compose.yaml`, the `FROM` line of `deploy/agentgateway/Dockerfile` and the schema comment at the top of each config file are read
- **THEN** the two images are the same `tag@sha256:digest`, and both comments name that tag

#### Scenario: storage is read-only

- **WHEN** both config files are parsed
- **THEN** each sets `config.storage.mode` to `readOnly`

#### Scenario: both files load

- **WHEN** the pinned image starts with `config.yaml` and the gateway's values from `deploy/compose/coolify.env.example`, and again with `config.local.yaml` and the gateway's values from `deploy/.env.example`, each time with the three JWT values at a key server and the laptop's claim names
- **THEN** each answers `GET /v1/models` without a token with HTTP 401 within 30 seconds

#### Scenario: a missing value stops the start

- **WHEN** the pinned image starts with `config.yaml`, the three JWT values at a key server, the laptop's claim names, and every other value but `AZURE_OPENAI_RESOURCE`
- **THEN** the container exits non-zero, and its log names `AZURE_OPENAI_RESOURCE`

#### Scenario: the image runs the shipped file

- **WHEN** the test builds `deploy/agentgateway/Dockerfile` from the repo root and starts the result with the gateway's values from `deploy/compose/coolify.env.example`, the three JWT values at a key server and the laptop's claim names
- **THEN** `/config.yaml` copied out of it is byte for byte `config/agentgateway/config.yaml`, and it answers `GET /v1/models` without a token with HTTP 401 within 30 seconds

### Requirement: Every hosted provider names its credential

Provider credentials SHALL reach the gateway only as environment variables. Every Anthropic and OpenAI provider SHALL set `params.apiKey` from a variable, and the shipped file SHALL set no `baseUrl`, `hostOverride` or `pathOverride` on any provider or model, because an overridden host drops Azure's default credential (ADR-018).

#### Scenario: each keyed provider names its key

- **WHEN** both config files are parsed
- **THEN** every provider whose `provider` is `anthropic` or `openAI` sets `params.apiKey` to a `${...}` variable. No provider or model in the shipped file sets `params.baseUrl`, `params.hostOverride` or `params.pathOverride`, and in the laptop's file only the Ollama provider sets `params.baseUrl`

#### Scenario: the configured key goes upstream, and the caller's doesn't

- **WHEN** the end-to-end stack's gateway receives a request for `model-x` with a valid token, once with `target-model-x` referencing `openai` and once referencing `anthropic`
- **THEN** the stub upstream received the test's OpenAI key as the bearer token, then the test's Anthropic key in `x-api-key` with no `Authorization` header, and never the caller's token

#### Scenario: a missing laptop value

- **WHEN** `docker compose --env-file deploy/.env.example -f deploy/compose/compose.yaml config -q` runs once with `OLLAMA_MODEL` and once with `AGENTGATEWAY_SESSION_KEY` set to the empty string
- **THEN** each run exits non-zero naming the variable

#### Scenario: placeholders pass the secret scan

- **WHEN** `trivy fs --scanners secret --secret-config trivy-secret.yaml .` runs
- **THEN** it finds nothing in `config/agentgateway/`, `deploy/.env.example` or `deploy/compose/coolify.env.example`

### Requirement: Only the model port is reachable

On a laptop the gateway SHALL publish port 4000 on `127.0.0.1` and nothing else. Its admin, stats and readiness ports, 15000, 15020 and 15021, SHALL never be published.

#### Scenario: a laptop's ports

- **WHEN** `docker compose --env-file deploy/.env.example -f deploy/compose/compose.yaml config --format json` runs
- **THEN** `services.agentgateway.ports` holds one entry, `127.0.0.1:4000` to 4000

### Requirement: MCP session IDs are encrypted

The gateway SHALL start with a session key taken from its environment, on a laptop and on DAE.

#### Scenario: a key is configured

- **WHEN** the pinned image starts with each config file and its env example's values, with the three JWT values at a key server and the laptop's claim names, and once more with `SESSION_KEY` left out
- **THEN** the log of the run without the key holds "no session key configured", and the logs of the two runs with it don't

### Requirement: Prompts stay out of the gateway's logs

The gateway SHALL record a call's model, token counts and timings, and SHALL never write a prompt, a reply or a credential to its log (ADR-022).

#### Scenario: nothing sensitive in the log

- **WHEN** every call above to the end-to-end stack's gateway carries one canary string in its prompt, the stub upstream's replies carry another, and the gateway container's log is read afterwards
- **THEN** neither canary and none of the test's keys appears in it
