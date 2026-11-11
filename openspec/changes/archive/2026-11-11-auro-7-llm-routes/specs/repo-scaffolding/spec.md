# repo-scaffolding

## MODIFIED Requirements

### Requirement: A chat request reaches the local model through agentgateway

agentgateway SHALL serve an OpenAI-compatible chat completions endpoint on `127.0.0.1:4000`, configured only from `config/agentgateway/config.local.yaml`, where the registered names `model-x` and `model-y` both reach the local model named by `OLLAMA_MODEL`. No provider credential SHALL be needed for either.

These scenarios run by hand, as they did under AURO-5, because they need Ollama and a pulled model.

#### Scenario: say hello

- **WHEN** `make up` has returned and `curl -s http://127.0.0.1:4000/v1/chat/completions -H 'content-type: application/json' -d '{"model":"model-x","messages":[{"role":"user","content":"Say hello"}]}'` runs, and again with `model-y`
- **THEN** each returns HTTP 200 with a non-empty `choices[0].message.content`

#### Scenario: a call works without the collector

- **WHEN** `make up` has returned without `OBSERVE`, so no collector is running, and the say-hello request runs
- **THEN** it returns HTTP 200, and `agentgateway` is still running afterwards

#### Scenario: the local model's own name is refused

- **WHEN** `make up` has returned and the say-hello request names the value of `OLLAMA_MODEL` instead of `model-x`
- **THEN** it returns HTTP 404 with `error.code` `model_not_found`
