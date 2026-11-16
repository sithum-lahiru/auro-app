# deploy-flow Specification

## Purpose

How Auro reaches an environment (AURO-70, ADR-003, ADR-006): only by a person's dispatch, only from the branch that environment allows, with every image gated before it is pushed, with a Keycloak realm safe to expose, and with a run that passes only once the environment reports the version it built.

## Requirements

### Requirement: Deployment is a manual dispatch

`.github/workflows/deploy.yml` SHALL run only on `workflow_dispatch`, on `[self-hosted, Linux]` runners, with one run per environment at a time and every action pinned by commit SHA.

#### Scenario: nothing deploys on its own

- **WHEN** `grep -nE '^  (push|pull_request|pull_request_target|schedule|workflow_run|repository_dispatch):' .github/workflows/deploy.yml` runs
- **THEN** it prints nothing, and `grep -c '^  workflow_dispatch:' .github/workflows/deploy.yml` prints 1

#### Scenario: no new action is trusted

- **WHEN** the `uses:` lines of `deploy.yml` are compared with those of `ci.yml`
- **THEN** every action in `deploy.yml` also appears in `ci.yml` at the same commit SHA

### Requirement: The branch decides what may deploy

`scripts/ci/deploy-meta.sh` SHALL refuse any run where the ref does not fit the environment, and SHALL derive the version from the ref as ADR-003 sets out.

#### Scenario: DAE from develop

- **WHEN** `scripts/ci/deploy-meta.sh dae develop 5e25b6a5cf9ecdd97d286a10019fe201a02de2b2` runs
- **THEN** it exits 0 and prints `sha12=5e25b6a5cf9e` and `version=0.0.0-develop.5e25b6a5cf9e`

#### Scenario: DAE from a feature branch

- **WHEN** `scripts/ci/deploy-meta.sh dae AURO-70/mthahzan/DeployFlow 5e25b6a5cf9ecdd97d286a10019fe201a02de2b2` runs
- **THEN** it exits non-zero naming the branch and the environment

#### Scenario: beyond DAE from develop

- **WHEN** `scripts/ci/deploy-meta.sh uat develop 5e25b6a5cf9ecdd97d286a10019fe201a02de2b2` runs
- **THEN** it exits non-zero

#### Scenario: a frozen branch

- **WHEN** `scripts/ci/deploy-meta.sh uat release-0.1.0 5e25b6a5cf9ecdd97d286a10019fe201a02de2b2` runs
- **THEN** it exits 0 and prints `version=0.1.0`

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

### Requirement: The runner keeps nothing behind

The workflow SHALL remove this run's image tags and registry login when it ends, whether it passes or fails, and SHALL leave other runs' images alone.

#### Scenario: after a failed run

- **WHEN** a run fails at any step after the build
- **THEN** the cleanup step still runs, `docker images` on the host lists no `:<sha12>` tag from that run, and `~/.docker/config.json` is unchanged

### Requirement: The registry can check its own health

The registry binary SHALL accept `-healthcheck`, which calls its own `/healthz` and exits 0 only on a 200, because its image has no shell.

#### Scenario: a healthy registry

- **WHEN** `docker exec` runs `/registry -healthcheck` in a running `auro-registry` container
- **THEN** it exits 0

#### Scenario: nothing is listening

- **WHEN** `/registry -healthcheck` runs with no server on the port
- **THEN** it exits 1

### Requirement: The DAE realm is safe to expose

`config/keycloak/auro-realm.dae.json` SHALL require TLS for external clients and SHALL hold no secret or password, and SHALL keep the local realm's roles, client ID and user IDs.

#### Scenario: no known password

- **WHEN** `jq` reads the credentials and client secret in the DAE realm file
- **THEN** each value is a `${...}` placeholder and `sslRequired` is `external`

#### Scenario: identities match the local realm

- **WHEN** the role names, client IDs and user IDs of both realm files are compared with `jq`
- **THEN** they are identical

#### Scenario: production mode

- **WHEN** the `auro-keycloak` image starts against an empty Postgres database, with a throwaway value for every variable in `coolify.env.example`
- **THEN** the realm imports, its discovery document reports the configured HTTPS issuer, and a user signs in with the configured password but not with the literal placeholder

### Requirement: Coolify's compose file fails loudly

`deploy/compose/coolify.yaml` SHALL run only the migrate step, the registry, the Authorizer, Keycloak, connect, evidence, redact and agentgateway, SHALL pull on every deploy, SHALL refuse to start with a required value missing, and SHALL start the registry only after the migrate step has exited successfully. The Authorizer SHALL publish no port, and SHALL report unhealthy when it holds no rules built in the last 15 minutes.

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

#### Scenario: every value is documented

- **WHEN** `docker compose --env-file deploy/compose/coolify.env.example -f deploy/compose/coolify.yaml config -q` runs
- **THEN** it exits 0

#### Scenario: the registry waits for the migrations

- **WHEN** `docker compose --env-file deploy/compose/coolify.env.example -f deploy/compose/coolify.yaml config --format json` runs
- **THEN** `services.migrate` uses the `auro-registry` image, whose entrypoint is `/registry`, with the command `-migrate`, `pull_policy: always` and `restart: "no"`, `services.registry.depends_on.migrate.condition` is `service_completed_successfully`, and only `migrate` carries `AURO_MIGRATE_DATABASE_URL`

#### Scenario: the Authorizer's service

- **WHEN** `docker compose --env-file deploy/compose/coolify.env.example -f deploy/compose/coolify.yaml config --format json` runs
- **THEN** `services.authorizer` uses the `auro-authorizer` image with `pull_policy: always` and `restart: unless-stopped`, its `DATABASE_URL` is the value of `AURO_AUTHORIZER_DATABASE_URL`, its healthcheck runs `/authorizer -readycheck`, its `stop_grace_period` is `30s`, it has no `ports`, and it exposes 9090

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

### Requirement: The gateway on DAE has no public address, and real credentials only behind the checks

`deploy/compose/coolify.yaml` SHALL run `agentgateway` from the `auro-agentgateway` image at `IMAGE_TAG`, with no published port and nothing that asks Coolify for a domain. Only `agentgateway` SHALL carry the provider credential variables. On DAE they SHALL hold placeholders until the deployed gateway checks every caller's token and asks the Authorizer about every call, and SHALL hold real values only after that, in the order `gateway-decisions`' "DAE gets real provider credentials only behind the checks" sets.

A person runs the "(walkthrough)" scenarios, in this order, from "Adding the gateway to the running DAE" in `docs/DEPLOYMENT.md`, and the call with a token from the steps AURO-8 adds after it. The others are locked.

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

- **WHEN** the provider values are still placeholders, the runbook's say-hello request, a Python one-liner because the image has no `curl`, is sent from the `connect` container to `http://agentgateway:4000/v1/chat/completions` once without a token, then with the intake agent's token from `http://keycloak:8080` once for `model-x` and once for `model-y`, and the same container resolves `agentgateway`
- **THEN** `agentgateway` resolves to an address `docker inspect` gives the gateway's own container, and the first request returns HTTP 401. With the token, `model-x` reaches OpenAI and returns HTTP 401 with OpenAI's JSON error, and `model-y` returns HTTP 500 "backend authentication failed", because both hold placeholders

#### Scenario: what else reaches it is recorded (walkthrough)

- **WHEN** `docker inspect` on the DAE host lists the networks and addresses of the `agentgateway` container, and a throwaway container attached to each of those networks, outside `auro-dae`, tries ports 4000, 15000, 15020 and 15021 at the container's address on that network
- **THEN** each network and whether each port answered is written on AURO-8's ticket and TM-AZ-1, before AURO-8 puts real credentials on DAE
