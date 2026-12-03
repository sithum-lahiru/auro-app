## MODIFIED Requirements

### Requirement: Models are keyless Standard deployments in Canada East

UAT's Azure OpenAI models SHALL be `gpt-4.1-mini` 2025-04-14 and `gpt-4o` 2024-11-20 as Standard deployments on an Azure OpenAI account in Canada East with local auth off, reachable only with the gateway identity's Entra token. Model C, the one model outside Azure and outside Canada, is Claude through Anthropic's API, under ADR-036 and "Model C is Claude, for internal and public data only".

#### Scenario: the deployments (walkthrough)

- **WHEN** the account's deployments are listed
- **THEN** there are exactly two, `gpt-4.1-mini` at version 2025-04-14 and `gpt-4o` at 2024-11-20, both with the SKU `Standard`, the account's location is `canadaeast`, and `disableLocalAuth` is true

#### Scenario: the gateway identity calls a model (walkthrough)

- **WHEN** a shell on the VM gets a token for `https://cognitiveservices.azure.com` as the gateway identity, and calls `gpt-4.1-mini`'s chat completions with the prompt "Say hello to Northwind Housing Agency"
- **THEN** the answer is 200 with a completion

#### Scenario: a key doesn't work (walkthrough)

- **WHEN** the same call is made with an `api-key` header instead of a token
- **THEN** it is refused with 401 or 403

#### Scenario: the console identity has no model access (walkthrough)

- **WHEN** the same call is made with the console identity's token
- **THEN** it is refused with 401 or 403

## ADDED Requirements

### Requirement: Model C is Claude, for internal and public data only

The Northwind seed SHALL register `model-c`, "Model C", an active `model` resource in the US with provider `anthropic` and the model id `claude-sonnet-5-5`, approved for `internal` and `public` data only. No rule SHALL name it.

"(walkthrough)" scenarios run on UAT. The rest are locked.

#### Scenario: the seed's row

- **WHEN** the seed has run on an empty migrated database
- **THEN** `registry.resource` holds one row keyed `model-c`, of type `model`, display name `Model C`, source `seeded`, status `active`, residency `US`. Its `registry.model` row has provider `anthropic` and version `claude-sonnet-5-5`, and its one `registry.model_approval` row with `effective_to` null is `approved`, with `allowed_data_classes` exactly `internal` and `public`

#### Scenario: no rule names it

- **WHEN** the seed has run, and every rule's Cedar text is read
- **THEN** none holds `model-c`, and only `pii-to-approved-model` holds a `@route_to`, which is `model-y`

#### Scenario: the approved list names it

- **WHEN** `internal/models`' `Parse` reads `demo/northwind/resources/models.yaml`
- **THEN** it returns three models with no error, and the one whose `provider` is `anthropic` has `version` `claude-sonnet-5-5`, `residency` `US`, status `approved` and `allowed_data_classes` exactly `public` and `internal`

#### Scenario: the intake agent calls Model C

- **WHEN** the seeded rules decide a `gateway` call by the intake agent, with no person acted for, to invoke `model-c` with no data classes
- **THEN** the decision is `allow`, with no route

#### Scenario: personal information goes to Model Y

- **WHEN** the seeded rules decide the same call with the data class `pii`
- **THEN** the decision is `allow`, routed to `model-y`, by `pii-to-approved-model`

#### Scenario: a call to Claude on UAT (walkthrough)

- **WHEN** UAT runs a frozen branch with this change after a reset, `auro-uat` holds the real Anthropic key, and the intake agent app's token is sent with a say-hello request for `model-c` from a container on `auro-uat`'s network
- **THEN** it returns HTTP 200 with a non-empty `choices[0].message.content`, and the response's `model` is `claude-sonnet-5-5`
- **AND** its `decisions.decision` row has entry point `gateway`, `result` `allow`, `actor_id` the principal keyed `intake-agent` and `resource_id` the resource keyed `model-c`, and `/decisions` in the console shows it with Model C

#### Scenario: personal information on UAT (walkthrough)

- **WHEN** the same request is sent with `x-auro-data-classes: pii`
- **THEN** it returns HTTP 200, the response's `model` is `gpt-4o-2024-11-20`, and its decision row's `routed_to_id` is the resource keyed `model-y`

#### Scenario: UAT's key stays out of the repo

- **WHEN** `deploy/compose/coolify.uat.env.example` is read, and `trivy fs --scanners secret --secret-config trivy-secret.yaml .` runs
- **THEN** `ANTHROPIC_API_KEY` there is still a placeholder, and the scan finds nothing in `deploy/compose/`
