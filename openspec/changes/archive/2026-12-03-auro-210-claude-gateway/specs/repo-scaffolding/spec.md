## MODIFIED Requirements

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
