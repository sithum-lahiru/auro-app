## MODIFIED Requirements

### Requirement: Images are gated before they are pushed

The workflow SHALL build ten images, produce an SBOM for each, and fail on a fixable CRITICAL finding before any image is pushed. It SHALL push each image as `:<sha12>`, `:<version>` and `:<environment>`, with the moving tag last.

#### Scenario: a clean build

- **WHEN** a person dispatches `deploy.yml` from `develop` with `environment: dae` and `deploy: false`
- **THEN** the run succeeds, its artifacts hold `sbom-deploy-<sha12>` with ten SPDX files, and the registry holds all three tags for each of the ten images

#### Scenario: a CRITICAL finding

- **WHEN** Trivy reports a fixable CRITICAL in any image
- **THEN** the run fails at the scan step and the registry gains no new tag

#### Scenario: a wrong branch

- **WHEN** a person dispatches `deploy.yml` from any branch but `develop` with `environment: dae`
- **THEN** the run fails before any image is built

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

- **WHEN** `IMAGE_TAG` in Coolify is set to an earlier `:<sha12>` built after `auro-case-system` was added, and the resource is redeployed
- **THEN** `/healthz` reports that earlier version

### Requirement: Coolify's compose file fails loudly

`deploy/compose/coolify.yaml` and `deploy/compose/coolify.uat.yaml` SHALL each pull on every deploy, SHALL refuse to start with a required value missing, and SHALL start the registry only after the migrate step has exited successfully. `coolify.yaml` SHALL run the migrate step, the registry, the Authorizer, the case system, Keycloak, connect, evidence, redact and agentgateway. `coolify.uat.yaml` SHALL run the same services without Keycloak, and without agentgateway until AURO-122 gives the gateway the demo tenant's values, because UAT's managed identity is live from the first start. The Authorizer SHALL publish no port, and SHALL report unhealthy when it holds no rules built in the last 15 minutes.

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
