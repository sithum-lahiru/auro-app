# Deploy flow

## MODIFIED Requirements

### Requirement: Deployment is a manual dispatch

`.github/workflows/deploy.yml` SHALL run only on `workflow_dispatch`, on `[self-hosted, Linux]` runners, with one run per environment at a time and every action pinned by commit SHA. It SHALL offer exactly the environments `dae` and `uat`.

#### Scenario: nothing deploys on its own

- **WHEN** `grep -nE '^  (push|pull_request|pull_request_target|schedule|workflow_run|repository_dispatch):' .github/workflows/deploy.yml` runs
- **THEN** it prints nothing, and `grep -c '^  workflow_dispatch:' .github/workflows/deploy.yml` prints 1

#### Scenario: no new action is trusted

- **WHEN** the `uses:` lines of `deploy.yml` are compared with those of `ci.yml`
- **THEN** every action in `deploy.yml` also appears in `ci.yml` at the same commit SHA

#### Scenario: the environments offered

- **WHEN** the `environment` input of `deploy.yml`'s `workflow_dispatch` is read as YAML
- **THEN** its options are exactly `dae` and `uat`, and its default is `dae`

### Requirement: Coolify's compose file fails loudly

`deploy/compose/coolify.yaml` and `deploy/compose/coolify.uat.yaml` SHALL each pull on every deploy, SHALL refuse to start with a required value missing, and SHALL start the registry only after the migrate step has exited successfully. `coolify.yaml` SHALL run the migrate step, the registry, the Authorizer, Keycloak, connect, evidence, redact and agentgateway. `coolify.uat.yaml` SHALL run the same services without Keycloak, and without agentgateway until AURO-122 gives the gateway the demo tenant's values, because UAT's managed identity is live from the first start. The Authorizer SHALL publish no port, and SHALL report unhealthy when it holds no rules built in the last 15 minutes.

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

### Requirement: A deploy proves itself

With `deploy: true`, the workflow SHALL ask Coolify to redeploy and SHALL pass only once the environment reports the version it built and the environment's issuer, read from its `ISSUER_URL` variable, answers discovery as that issuer. A rollback SHALL name a tag built after the last image was added, because an older tag has no image for a newer service. People run the "(walkthrough)" scenario on UAT, from `demo/northwind/WALKTHROUGH.md`.

#### Scenario: DAE reaches the new version

- **WHEN** a person dispatches `deploy.yml` from `develop` with `deploy: true`
- **THEN** Coolify answers 2xx, `https://auro-dae.typeb-lab.online/healthz` reports the run's version, `/` answers 302 to `/auth/login?return_to=%2F`, and `https://auro-dae-auth.typeb-lab.online/realms/auro/.well-known/openid-configuration` reports that issuer

#### Scenario: UAT reaches the new version (walkthrough)

- **WHEN** the tech lead dispatches `deploy.yml` from a `release-X.Y.Z` branch with `environment: uat` and `deploy: true`
- **THEN** Coolify answers 2xx, UAT's `/healthz` reports `X.Y.Z`, `/` answers 302 to `/auth/login?return_to=%2F`, and the demo tenant's `https://login.microsoftonline.com/<tenant>/v2.0/.well-known/openid-configuration` reports that issuer

#### Scenario: a missing issuer variable

- **WHEN** a person dispatches `deploy.yml` with `deploy: true` for an environment with no `ISSUER_URL` variable
- **THEN** the run fails naming `ISSUER_URL` before any image is built

#### Scenario: DAE stays on the old version

- **WHEN** `scripts/ci/deploy-verify.sh` runs with a version DAE does not report
- **THEN** it exits non-zero after its timeout naming the version it saw

#### Scenario: rollback

- **WHEN** `IMAGE_TAG` in Coolify is set to an earlier `:<sha12>` built after `auro-agentgateway` was added, and the resource is redeployed
- **THEN** `/healthz` reports that earlier version

## ADDED Requirements

### Requirement: The two Coolify files stay in step

`make check-deploy`, which CI's `deploy` job runs, SHALL fail when `coolify.yaml` and `coolify.uat.yaml` differ in anything but the identity provider, so a service added for DAE reaches UAT too. Until AURO-122, it SHALL also allow `agentgateway` in `coolify.yaml` alone, and SHALL fail when `coolify.uat.yaml` has it. It SHALL read both files with the same values, so a value both use, such as `IMAGE_TAG`, can't be a difference.

#### Scenario: a service on DAE only

- **WHEN** `coolify.yaml` has a service other than `keycloak` and `agentgateway` that `coolify.uat.yaml` lacks, or `coolify.uat.yaml` has a service other than `keycloak` that `coolify.yaml` lacks
- **THEN** `scripts/check-coolify-files.sh` exits non-zero naming the service and the file that lacks it

#### Scenario: the gateway on UAT before AURO-122

- **WHEN** a temp copy of `coolify.uat.yaml` has `coolify.yaml`'s `agentgateway` service
- **THEN** `scripts/check-coolify-files.sh` exits non-zero naming `agentgateway` and `coolify.uat.yaml`

#### Scenario: a shared service differs

- **WHEN** a service in both files differs in its image, pull policy, restart policy, dependencies, healthcheck, exposed ports, volumes, or the names of its env variables other than the identity provider's
- **THEN** `scripts/check-coolify-files.sh` exits non-zero naming the service and what differs

#### Scenario: only the identity provider differs

- **WHEN** `scripts/check-coolify-files.sh` runs on the two files as this change leaves them
- **THEN** it exits 0, and its allow-list of differences is the `keycloak` service, the `agentgateway` service in `coolify.yaml` alone until AURO-122, and, on `registry`, the `KEYCLOAK_*`, `ENTRA_*`, `AURO_ISSUERS_FILE` and `AURO_CONSOLE_IDENTITY_CLIENT_ID` variables, with no image tag in it

#### Scenario: a tag pinned in one file

- **WHEN** a temp copy of `coolify.uat.yaml` gives one shared service a fixed tag instead of `${IMAGE_TAG}`
- **THEN** `scripts/check-coolify-files.sh` exits non-zero naming that service's image
