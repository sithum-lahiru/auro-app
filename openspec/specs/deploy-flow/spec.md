# deploy-flow Specification

## Purpose

How Auro reaches an environment (AURO-70, ADR-003, ADR-006): only by a person's dispatch, only from the branch that environment allows, with every image gated before it is pushed, with a Keycloak realm safe to expose, and with a run that passes only once the environment reports the version it built.

## Requirements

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

### Requirement: Connect's config file reaches its container

Both Coolify files SHALL give `connect` a Compose config at `/etc/auro/connect.toml`, holding the text of `CONNECT_CONFIG_TOML` exactly as written, so a `${NAME}` in it reaches Connect unfilled. Without that text, each file SHALL still render, with only a comment in the config. `scripts/check-connect-config.sh`, run by `make check-deploy`, SHALL check both files.

#### Scenario: Connect unconfigured

- **WHEN** `docker compose --env-file <env example> -f <file> config --format json` runs for each of the two files, with a copy of the env example that has no `CONNECT_CONFIG_TOML` or `CONNECT_CONFIG` line, and neither variable in the environment
- **THEN** it exits 0, `services.connect.configs` mounts `connect_config` at `/etc/auro/connect.toml`, `configs.connect_config.content` is one line starting with `#`, and `services.connect.environment.CONNECT_CONFIG` is empty

#### Scenario: the text as written

- **WHEN** the same command runs with `CONNECT_CONFIG_TOML` set in the environment to a Northwind config whose credential is `pem = "${CONNECT_CERTIFICATE}"`, and `CONNECT_CERTIFICATE` set to `northwind-probe`
- **THEN** `configs.connect_config.content`, with each `$$` read as `$`, is that text exactly, and doesn't hold `northwind-probe`

#### Scenario: DAE comes up unconfigured (walkthrough)

- **WHEN** DAE's Compose resource is deployed from `AURO-126/kasun/ConnectConfig` with no `CONNECT_CONFIG_TOML` in Coolify and `CONNECT_CONFIG` empty
- **THEN** every service is running, `connect` is healthy, its log has no `connect.run` line, and in Coolify's terminal for `connect`, `grep -c -v '^#' /etc/auro/connect.toml` prints `0`

#### Scenario: the certificate's name reaches Connect (walkthrough)

- **WHEN** `CONNECT_CONFIG_TOML` holds DAE's config as a Literal, multiline variable, `CONNECT_CERTIFICATE` holds the placeholder `northwind-probe`, `CONNECT_CONFIG` is still empty, and DAE is redeployed
- **THEN** in Coolify's terminal for `connect`, `grep -c -F 'pem = "${CONNECT_CERTIFICATE}"' /etc/auro/connect.toml` prints `1`, and `grep -c -F northwind-probe /etc/auro/connect.toml` prints `0`

#### Scenario: DAE reads the tenant (walkthrough)

- **WHEN** `CONNECT_CERTIFICATE` holds DAE's own certificate, the other Connect values are set as `docs/DEPLOYMENT.md` says, `CONNECT_CONFIG` is `/etc/auro/connect.toml`, and DAE is redeployed
- **THEN** `connect` stays healthy, and within 5 minutes logs a `connect.run` line with `kind` `interaction_export` and `outcome` `ok`, and the `outcome` of the first `labels` and `audit` runs is written in `deviations.md`

#### Scenario: UAT comes up unconfigured (walkthrough)

- **WHEN** the tech lead deploys to UAT the first release that carries this, with no `CONNECT_CONFIG_TOML` in UAT's Coolify
- **THEN** every service is running, `connect` is healthy, and its log has no `connect.run` line

#### Scenario: UAT reads the tenant (walkthrough)

- **WHEN** UAT's Connect values, its own certificate, its config text and `CONNECT_CONFIG` are set by the same steps as DAE's, and UAT is redeployed
- **THEN** `connect` stays healthy, and within 5 minutes logs a `connect.run` line with `kind` `interaction_export` and `outcome` `ok`
