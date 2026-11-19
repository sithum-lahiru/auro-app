# Deploy flow

## MODIFIED Requirements

### Requirement: Coolify's compose file fails loudly

`deploy/compose/coolify.yaml` and `deploy/compose/coolify.uat.yaml` SHALL each pull on every deploy, SHALL refuse to start with a required value missing, and SHALL start the registry only after the migrate step has exited successfully. `coolify.yaml` SHALL run the migrate step, the registry, the Authorizer, Keycloak, connect, evidence, redact, agentgateway and teams-bot. `coolify.uat.yaml` SHALL run the same services without Keycloak, and without agentgateway until AURO-122 gives the gateway the demo tenant's values, because UAT's managed identity is live from the first start. `teams-bot` SHALL expose 3978 for the proxy and 8080 for the registry, SHALL publish neither, and SHALL start with none of its values set. The Authorizer SHALL publish no port, and SHALL report unhealthy when it holds no rules built in the last 15 minutes.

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
