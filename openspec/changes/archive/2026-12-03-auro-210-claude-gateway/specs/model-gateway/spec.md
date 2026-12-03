## MODIFIED Requirements

### Requirement: A registered name reaches whichever backend the config names

agentgateway SHALL serve Chat Completions at `/v1/chat/completions`, and send each call the Authorizer allows to the backend its config names for the registry key the Authorizer returns as the route: Azure OpenAI, Anthropic, OpenAI or Ollama. The caller SHALL send a token from the deployment's issuer and no provider credential, and every answer SHALL be in the Chat Completions shape.

People run the "(walkthrough)" scenarios and CI's `secret-scan` job the secret-scan one. AURO-7 locked the rest before the gateway checked callers. AURO-8 restated the ones its token and its Authorizer changed, and didn't lock them again (ADR-008). AURO-210 restated "the shipped routes" for `model-c`.

AURO-8's design.md defines "the end-to-end stack" and "a valid token". The stack's gateway is AURO-7's stubbed gateway: a copy of the shipped `config.yaml` whose providers point at the stack's stub upstream, with a fourth provider, `local`. It runs with the three JWT values at the stack's key server, the laptop's claim names, `azp`, `sub` and `sid`, and the stack's Authorizer at `authorizer:9090`. Where a scenario starts the pinned image on its own, "a key server" serves the key set the gateway fetches at start.

#### Scenario: the same request, four backends

- **WHEN** the end-to-end stack is started four times, with `target-model-x` referencing `openai`, then `anthropic`, then `azure`, then `local`, changing only its `reference` and `params.model`, and each time its gateway receives the same Chat Completions body for `model-x` with a valid token
- **THEN** each call returns HTTP 200 with a non-empty `choices[0].message.content`, and the stub upstream received `gpt-4o-2024-11-20` on `/v1/chat/completions`, `claude-sonnet-4-5-20250929` on `/v1/messages`, `gpt-4o` on `/openai/v1/chat/completions`, and the `params.model` the test set for `local` on `/v1/chat/completions`, in that order

#### Scenario: the shipped routes

- **WHEN** the end-to-end stack's gateway, unchanged apart from the stub upstream, receives one Chat Completions body for `model-x`, one for `model-y` and one for `model-c`, each with a valid token
- **THEN** all three return HTTP 200, and the stub upstream received `gpt-4o-2024-11-20` on `/v1/chat/completions`, `gpt-4o` on `/openai/v1/chat/completions`, and `claude-sonnet-5-5` on `/v1/messages` with the test's Anthropic key in `x-api-key`

#### Scenario: Anthropic's request and reply are translated

- **WHEN** the end-to-end stack's gateway, with `target-model-x` referencing `anthropic`, receives with a valid token a body for `model-x` with a system message and a user message, then the same with `"stream": true`, then the same with one function in `tools` and a `tool_choice` naming it
- **THEN** the stub upstream received the system text in `system`, a `max_tokens`, and the tool with an `input_schema`. The caller got a `chat.completion`, then `chat.completion.chunk` events ending in `[DONE]`, then that function's name in `choices[0].message.tool_calls[0].function.name`

#### Scenario: a live call to each backend (walkthrough)

- **WHEN** `make up` and `make db-reset` have run, real values for OpenAI, Anthropic and Azure are exported in the shell, and the plain request in the README's "Check the hosted routes" is sent with the intake agent's token to `model-x` on OpenAI, to `model-c` on Anthropic, and to `model-y` on Azure, as that section runs each
- **THEN** each call returns HTTP 200 with a non-empty `choices[0].message.content`

#### Scenario: streaming and a tool call (walkthrough)

- **WHEN** the README's streamed request and its tool request are sent the same three ways, the tool request forced to `model-x` and `model-y`, and to `model-c` with `tool_choice: "auto"` and a prompt asking for the tool, because current Claude models refuse a forced `tool_choice`
- **THEN** the streamed call returns `chat.completion.chunk` events ending in `[DONE]`, and the tool request returns the tool's name in `choices[0].message.tool_calls[0].function.name`

### Requirement: Only registered names answer

Callers SHALL reach a model only by a public name in the gateway's config file, and every public name SHALL be a registry key. The targets behind those names SHALL be internal. The gateway SHALL refuse any other name, and a request that names no model, without calling an upstream.

#### Scenario: an unknown model

- **WHEN** the end-to-end stack's gateway receives, with a valid token, a Chat Completions request whose `model` is `not-a-model`, and another whose `model` is `gpt-4o-2024-11-20`, and a third whose `model` is `claude-sonnet-5-5`
- **THEN** all three return HTTP 403 with `error.code` `unknown_resource`, and the stub upstream receives no request

#### Scenario: the models are listed

- **WHEN** both config files are parsed
- **THEN** the names callers can ask for, under `llm.virtualModels`, are exactly `model-x`, `model-y` and `model-c`, and every model under `llm.models` is `visibility: internal` and named `target-` followed by one of them

#### Scenario: a listing is refused

- **WHEN** the end-to-end stack's gateway receives `GET /v1/models` with a valid token
- **THEN** it returns HTTP 403 with `error.code` `invalid_request`, and the stub upstream receives no request
