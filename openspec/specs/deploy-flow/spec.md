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

The workflow SHALL build eight images, produce an SBOM for each, and fail on a fixable CRITICAL finding before any image is pushed. It SHALL push each image as `:<sha12>`, `:<version>` and `:<environment>`, with the moving tag last.

#### Scenario: a clean build

- **WHEN** a person dispatches `deploy.yml` from `develop` with `environment: dae` and `deploy: false`
- **THEN** the run succeeds, its artifacts hold `sbom-deploy-<sha12>` with eight SPDX files, and the registry holds all three tags for each of the eight images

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

`deploy/compose/coolify.yaml` SHALL run only the migrate step, the registry, Keycloak, connect, evidence and redact, SHALL pull on every deploy, SHALL refuse to start with a required value missing, and SHALL start the registry only after the migrate step has exited successfully.

#### Scenario: a missing value

- **WHEN** `docker compose -f deploy/compose/coolify.yaml config -q` runs with `KEYCLOAK_DB_PASSWORD` unset
- **THEN** it exits non-zero naming the variable

#### Scenario: a missing migrate value

- **WHEN** `docker compose --env-file deploy/compose/coolify.env.example -f deploy/compose/coolify.yaml config -q` runs with `AURO_MIGRATE_DATABASE_URL` set to the empty string
- **THEN** it exits non-zero naming the variable

#### Scenario: every value is documented

- **WHEN** `docker compose --env-file deploy/compose/coolify.env.example -f deploy/compose/coolify.yaml config -q` runs
- **THEN** it exits 0

#### Scenario: the registry waits for the migrations

- **WHEN** `docker compose --env-file deploy/compose/coolify.env.example -f deploy/compose/coolify.yaml config --format json` runs
- **THEN** `services.migrate` uses the `auro-registry` image with the command `/registry -migrate`, `pull_policy: always` and `restart: "no"`, `services.registry.depends_on.migrate.condition` is `service_completed_successfully`, and only `migrate` carries `AURO_MIGRATE_DATABASE_URL`

### Requirement: A deploy proves itself

With `deploy: true`, the workflow SHALL ask Coolify to redeploy and SHALL pass only once DAE reports the version it built.

#### Scenario: DAE reaches the new version

- **WHEN** a person dispatches `deploy.yml` from `develop` with `deploy: true`
- **THEN** Coolify answers 2xx, `https://auro-dae.typeb-lab.online/healthz` reports the run's version, `/` returns the console's `index.html`, and `https://auro-dae-auth.typeb-lab.online/realms/auro/.well-known/openid-configuration` reports that issuer

#### Scenario: DAE stays on the old version

- **WHEN** `scripts/ci/deploy-verify.sh` runs with a version DAE does not report
- **THEN** it exits non-zero after its timeout naming the version it saw

#### Scenario: rollback

- **WHEN** `IMAGE_TAG` in Coolify is set to an earlier `:<sha12>` and the resource is redeployed
- **THEN** `/healthz` reports that earlier version
