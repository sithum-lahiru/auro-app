## MODIFIED Requirements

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
