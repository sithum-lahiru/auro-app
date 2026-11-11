# deploy-flow

## MODIFIED Requirements

### Requirement: Images are gated before they are pushed

The workflow SHALL build nine images, produce an SBOM for each, and fail on a fixable CRITICAL finding before any image is pushed. It SHALL push each image as `:<sha12>`, `:<version>` and `:<environment>`, with the moving tag last.

#### Scenario: a clean build

- **WHEN** a person dispatches `deploy.yml` from `develop` with `environment: dae` and `deploy: false`
- **THEN** the run succeeds, its artifacts hold `sbom-deploy-<sha12>` with nine SPDX files, and the registry holds all three tags for each of the nine images

#### Scenario: a CRITICAL finding

- **WHEN** Trivy reports a fixable CRITICAL in any image
- **THEN** the run fails at the scan step and the registry gains no new tag

#### Scenario: a wrong branch

- **WHEN** a person dispatches `deploy.yml` from any branch but `develop` with `environment: dae`
- **THEN** the run fails before any image is built

### Requirement: Coolify's compose file fails loudly

`deploy/compose/coolify.yaml` SHALL run only the migrate step, the registry, Keycloak, connect, evidence, redact and agentgateway, SHALL pull on every deploy, SHALL refuse to start with a required value missing, and SHALL start the registry only after the migrate step has exited successfully.

#### Scenario: a missing value

- **WHEN** `docker compose -f deploy/compose/coolify.yaml config -q` runs with `KEYCLOAK_DB_PASSWORD` unset
- **THEN** it exits non-zero naming the variable

#### Scenario: a missing migrate value

- **WHEN** `docker compose --env-file deploy/compose/coolify.env.example -f deploy/compose/coolify.yaml config -q` runs with `AURO_MIGRATE_DATABASE_URL` set to the empty string
- **THEN** it exits non-zero naming the variable

#### Scenario: a missing gateway value

- **WHEN** `docker compose --env-file deploy/compose/coolify.env.example -f deploy/compose/coolify.yaml config -q` runs once each with `OPENAI_API_KEY`, `ANTHROPIC_API_KEY`, `AZURE_OPENAI_RESOURCE`, `AZURE_TENANT_ID`, `AZURE_CLIENT_ID`, `AZURE_CLIENT_SECRET` and `AGENTGATEWAY_SESSION_KEY` set to the empty string
- **THEN** each run exits non-zero naming the variable

#### Scenario: every value is documented

- **WHEN** `docker compose --env-file deploy/compose/coolify.env.example -f deploy/compose/coolify.yaml config -q` runs
- **THEN** it exits 0

#### Scenario: the registry waits for the migrations

- **WHEN** `docker compose --env-file deploy/compose/coolify.env.example -f deploy/compose/coolify.yaml config --format json` runs
- **THEN** `services.migrate` uses the `auro-registry` image, whose entrypoint is `/registry`, with the command `-migrate`, `pull_policy: always` and `restart: "no"`, `services.registry.depends_on.migrate.condition` is `service_completed_successfully`, and only `migrate` carries `AURO_MIGRATE_DATABASE_URL`

### Requirement: A deploy proves itself

With `deploy: true`, the workflow SHALL ask Coolify to redeploy and SHALL pass only once DAE reports the version it built. A rollback SHALL name a tag built after the last image was added, because an older tag has no image for a newer service.

#### Scenario: DAE reaches the new version

- **WHEN** a person dispatches `deploy.yml` from `develop` with `deploy: true`
- **THEN** Coolify answers 2xx, `https://auro-dae.typeb-lab.online/healthz` reports the run's version, `/` returns the console's `index.html`, and `https://auro-dae-auth.typeb-lab.online/realms/auro/.well-known/openid-configuration` reports that issuer

#### Scenario: DAE stays on the old version

- **WHEN** `scripts/ci/deploy-verify.sh` runs with a version DAE does not report
- **THEN** it exits non-zero after its timeout naming the version it saw

#### Scenario: rollback

- **WHEN** `IMAGE_TAG` in Coolify is set to an earlier `:<sha12>` built after `auro-agentgateway` was added, and the resource is redeployed
- **THEN** `/healthz` reports that earlier version

## ADDED Requirements

### Requirement: The gateway on DAE has no public address and no real credentials

`deploy/compose/coolify.yaml` SHALL run `agentgateway` from the `auro-agentgateway` image at `IMAGE_TAG`, with no published port and nothing that asks Coolify for a domain. Only `agentgateway` SHALL carry the provider credential variables, and on DAE they SHALL hold placeholders until the gateway checks callers (AURO-8).

A person runs the "(walkthrough)" scenarios, in this order, from "Adding the gateway to the running DAE" in `docs/DEPLOYMENT.md`. The others are locked.

#### Scenario: no way in from outside

- **WHEN** `docker compose --env-file deploy/compose/coolify.env.example -f deploy/compose/coolify.yaml config --format json` runs
- **THEN** `services.agentgateway` uses the `auro-agentgateway` image with `pull_policy: always` and `restart: unless-stopped`, and has no `ports`, no `labels`, no `command`, and no environment variable whose name starts with `SERVICE_FQDN_` or `SERVICE_URL_`

#### Scenario: only the gateway holds the credentials

- **WHEN** the same command runs
- **THEN** `OPENAI_API_KEY`, `ANTHROPIC_API_KEY`, `AZURE_CLIENT_SECRET` and `SESSION_KEY` appear in `services.agentgateway.environment` and in no other service's

#### Scenario: the gateway stays up (walkthrough)

- **WHEN** DAE is deployed with the six provider values as `coolify.env.example` has them and a session key from `openssl rand -hex 32`
- **THEN** Coolify shows `agentgateway` running with no restarts, its log holds no "no session key configured", and Coolify's `AGENTGATEWAY_SESSION_KEY` isn't the example's 64 zeros

#### Scenario: nothing answers from the internet (walkthrough)

- **WHEN** Coolify's page for `auro-dae` is read, and `curl -m 5 http://<address>:4000/v1/models` runs from a laptop, with the DAE server's public address from Coolify's Servers page
- **THEN** `agentgateway` has no domain, and the request fails to connect

#### Scenario: a call from inside reaches the providers (walkthrough)

- **WHEN** the runbook's say-hello request, a Python one-liner because the image has no `curl`, is sent from the `connect` container to `http://agentgateway:4000/v1/chat/completions`, once for `model-x` and once for `model-y`, and the same container resolves `agentgateway`
- **THEN** `agentgateway` resolves to an address `docker inspect` gives the gateway's own container, `model-x` returns HTTP 401 with OpenAI's JSON error, and `model-y` returns HTTP 500 "backend authentication failed", because both hold placeholders

#### Scenario: what else reaches it is recorded (walkthrough)

- **WHEN** `docker inspect` on the DAE host lists the networks and addresses of the `agentgateway` container, and a throwaway container attached to each of those networks, outside `auro-dae`, tries ports 4000, 15000, 15020 and 15021 at the container's address on that network
- **THEN** each network and whether each port answered is written on AURO-8's ticket and TM-AZ-1, before AURO-8 puts real credentials on DAE
