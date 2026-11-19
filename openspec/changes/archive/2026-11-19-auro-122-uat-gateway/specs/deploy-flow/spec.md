## MODIFIED Requirements

### Requirement: Coolify's compose file fails loudly

`deploy/compose/coolify.yaml` and `deploy/compose/coolify.uat.yaml` SHALL each pull on every deploy, SHALL refuse to start with a required value missing, and SHALL start the registry only after the migrate step has exited successfully. `coolify.yaml` SHALL run the migrate step, the registry, the Authorizer, the case system, Keycloak, connect, evidence, redact, agentgateway and teams-bot. `coolify.uat.yaml` SHALL run the same services without Keycloak. `teams-bot` SHALL expose 3978 for the proxy and 8080 for the registry, SHALL publish neither, and SHALL start with none of its values set. The Authorizer SHALL publish no port, and SHALL report unhealthy when it holds no rules built in the last 15 minutes.

#### Scenario: a missing value

- **WHEN** `docker compose -f deploy/compose/coolify.yaml config -q` runs with `KEYCLOAK_DB_PASSWORD` unset
- **THEN** it exits non-zero naming the variable

#### Scenario: a missing migrate value

- **WHEN** `docker compose --env-file deploy/compose/coolify.env.example -f deploy/compose/coolify.yaml config -q` runs with `AURO_MIGRATE_DATABASE_URL` set to the empty string
- **THEN** it exits non-zero naming the variable

#### Scenario: a missing gateway value

- **WHEN** `docker compose --env-file deploy/compose/coolify.env.example -f deploy/compose/coolify.yaml config -q` runs once each with `OPENAI_API_KEY`, `ANTHROPIC_API_KEY`, `AZURE_OPENAI_RESOURCE`, `AZURE_TENANT_ID`, `AZURE_CLIENT_ID`, `AZURE_CLIENT_SECRET` and `AGENTGATEWAY_SESSION_KEY` set to the empty string
- **THEN** each run exits non-zero naming the variable

#### Scenario: a missing Authorizer value

- **WHEN** `docker compose --env-file deploy/compose/coolify.env.example -f deploy/compose/coolify.yaml config -q` runs with `AURO_AUTHORIZER_DATABASE_URL` set to the empty string
- **THEN** it exits non-zero naming the variable

#### Scenario: a missing UAT identity value

- **WHEN** `docker compose --env-file deploy/compose/coolify.uat.env.example -f deploy/compose/coolify.uat.yaml config -q` runs with `ENTRA_TENANT_ID`, `ENTRA_CONSOLE_CLIENT_ID` or `AURO_CONSOLE_IDENTITY_CLIENT_ID` set to the empty string
- **THEN** it exits non-zero naming the variable

#### Scenario: a missing UAT gateway value

- **WHEN** `docker compose --env-file deploy/compose/coolify.uat.env.example -f deploy/compose/coolify.uat.yaml config -q` runs once each with `OPENAI_API_KEY`, `ANTHROPIC_API_KEY`, `AZURE_OPENAI_RESOURCE`, `AZURE_TENANT_ID`, `AZURE_CLIENT_ID` and `AGENTGATEWAY_SESSION_KEY` set to the empty string
- **THEN** each run exits non-zero naming the variable

#### Scenario: every value is documented

- **WHEN** `docker compose --env-file deploy/compose/coolify.env.example -f deploy/compose/coolify.yaml config -q` runs, and the same with `coolify.uat.env.example` and `coolify.uat.yaml`
- **THEN** each exits 0

#### Scenario: the registry waits for the migrations

- **WHEN** `docker compose --env-file <env example> -f <file> config --format json` runs for each of the two files
- **THEN** `services.migrate` uses the `auro-registry` image with the command `-migrate` and no entrypoint of its own, so the image's `/registry` entrypoint runs it, `pull_policy: always` and `restart: "no"`, `services.registry.depends_on.migrate.condition` is `service_completed_successfully`, and only `migrate` carries `AURO_MIGRATE_DATABASE_URL`

#### Scenario: the Authorizer's service

- **WHEN** `docker compose --env-file deploy/compose/coolify.env.example -f deploy/compose/coolify.yaml config --format json` runs
- **THEN** `services.authorizer` uses the `auro-authorizer` image with `pull_policy: always` and `restart: unless-stopped`, its `DATABASE_URL` is the value of `AURO_AUTHORIZER_DATABASE_URL`, its healthcheck runs `/authorizer -readycheck`, its `stop_grace_period` is `30s`, it has no `ports`, and it exposes 9090

#### Scenario: UAT has no Keycloak and no secret for sign-in

- **WHEN** `docker compose --env-file deploy/compose/coolify.uat.env.example -f deploy/compose/coolify.uat.yaml config --format json` runs
- **THEN** there is no `keycloak` service, no service has a variable whose name starts with `KEYCLOAK_`, `services.registry` has no variable whose name ends in `_SECRET`, and `services.registry.environment.AURO_ISSUERS_FILE` is `/etc/auro/issuers.entra.yaml`

#### Scenario: the bot's service

- **WHEN** `docker compose --env-file <env example> -f <file> config --format json` runs for each of the two files
- **THEN** `services.teams-bot` uses the `auro-teams-bot` image with `pull_policy: always` and `restart: unless-stopped`, it has no `ports`, it exposes 3978 and 8080, its healthcheck calls `/healthz`, and only it carries `TEAMS_BOT_CLIENT_SECRET`

#### Scenario: the bot's values are optional

- **WHEN** `docker compose --env-file <env example> -f <file> config -q` runs for each of the two files with `TEAMS_BOT_CLIENT_ID`, `TEAMS_BOT_CLIENT_SECRET`, `AURO_TEAMS_BOT_NOTIFY_TOKEN_SHA256`, `AURO_INTERNAL_API_URL` and `AURO_TEAMS_BOT_TOKEN` set to the empty string
- **THEN** each exits 0

### Requirement: The two Coolify files stay in step

`make check-deploy`, which CI's `deploy` job runs, SHALL fail when `coolify.yaml` and `coolify.uat.yaml` differ in anything but the identity provider, so a service added for DAE reaches UAT too. On `agentgateway`, the identity provider is the token check's issuer, audience, key set and claim names, and its wait for Keycloak, and it SHALL also allow the Azure client secret in `coolify.yaml` alone, and SHALL fail when `coolify.uat.yaml` has it, because UAT's gateway reaches Azure as its managed identity. It SHALL read both files with the same values, so a value both use, such as `IMAGE_TAG`, can't be a difference.

#### Scenario: a service on DAE only

- **WHEN** `coolify.yaml` has a service other than `keycloak` that `coolify.uat.yaml` lacks, or `coolify.uat.yaml` has a service other than `keycloak` that `coolify.yaml` lacks
- **THEN** `scripts/check-coolify-files.sh` exits non-zero naming the service and the file that lacks it

#### Scenario: the gateway on UAT before AURO-122

- **WHEN** a temp copy of `coolify.uat.yaml` gives `agentgateway` an `AZURE_CLIENT_SECRET`
- **THEN** `scripts/check-coolify-files.sh` exits non-zero naming `agentgateway`, `AZURE_CLIENT_SECRET` and `coolify.uat.yaml`

#### Scenario: an identity value on the gateway

- **WHEN** a temp copy of `coolify.uat.yaml` changes `agentgateway`'s `AGENTGATEWAY_PERSON_CLAIM` to another claim, then another temp copy adds a variable `NORTHWIND_PROBE` to `agentgateway`
- **THEN** the first exits 0, and the second exits non-zero naming `agentgateway` and `NORTHWIND_PROBE`

#### Scenario: a shared service differs

- **WHEN** a service in both files differs in its image, pull policy, restart policy, dependencies, healthcheck, exposed ports, volumes, or the names of its env variables other than the identity provider's
- **THEN** `scripts/check-coolify-files.sh` exits non-zero naming the service and what differs

#### Scenario: only the identity provider differs

- **WHEN** `scripts/check-coolify-files.sh` runs on the two files as this change leaves them
- **THEN** it exits 0, and its allow-list of differences is the `keycloak` service; on `registry`, the `KEYCLOAK_*`, `ENTRA_*`, `AURO_ISSUERS_FILE` and `AURO_CONSOLE_IDENTITY_CLIENT_ID` variables; and on `agentgateway`, the `AGENTGATEWAY_JWT_*`, `AGENTGATEWAY_JWKS_URL` and `AGENTGATEWAY_*_CLAIM` variables, its dependency on `keycloak`, and `AZURE_CLIENT_SECRET` in `coolify.yaml` alone, with no image tag in it

#### Scenario: a tag pinned in one file

- **WHEN** a temp copy of `coolify.uat.yaml` gives one shared service a fixed tag instead of `${IMAGE_TAG}`
- **THEN** `scripts/check-coolify-files.sh` exits non-zero naming that service's image
