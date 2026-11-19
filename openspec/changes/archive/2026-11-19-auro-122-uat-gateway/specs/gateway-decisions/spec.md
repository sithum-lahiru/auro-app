## ADDED Requirements

### Requirement: UAT runs the gateway with Entra and its managed identity

On UAT, the gateway SHALL check tokens from the demo tenant, SHALL name the person on a user's token, and SHALL reach Azure OpenAI in Canada East as the `auro-uat-gateway` managed identity, with no client secret.

#### Scenario: UAT's gateway holds no secret

- **WHEN** `docker compose --env-file deploy/compose/coolify.uat.env.example -f deploy/compose/coolify.uat.yaml config --format json` runs
- **THEN** `services.agentgateway` uses the `auro-agentgateway` image with `pull_policy: always`, `restart: unless-stopped` and no `ports`, it exposes exactly `4000` and `4002`, its environment holds `AZURE_CLIENT_ID` and `AZURE_OPENAI_RESOURCE` equal to the example's values, and no variable of its environment has a name ending in `_SECRET`

#### Scenario: a call on UAT (walkthrough)

- **WHEN** UAT runs `agentgateway` with the demo tenant's three values, Entra's claim map and `AZURE_CLIENT_ID` set to the gateway identity's client ID, and the intake agent app's token is sent with a say-hello request for `model-y`
- **THEN** it returns HTTP 200 with a non-empty `choices[0].message.content`, and the response's `model` is `gpt-4o-2024-11-20`

#### Scenario: a person on UAT (walkthrough)

- **WHEN** UAT's seed holds the demo tenant's people (AURO-76) and the Applicant helper's client ID, and a say-hello request for `model-y` carries a token Maya got for the gateway API app through the Applicant helper's connector app
- **THEN** its `decisions.decision` row's `actor_id` is the principal keyed `applicant-helper`, its `on_behalf_of_id` the principal keyed `maya.chen`, and its `reason_code` isn't `unknown_principal`, whatever else the answer is
