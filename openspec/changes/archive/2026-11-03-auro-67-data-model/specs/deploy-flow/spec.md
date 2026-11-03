# Deploy flow

## MODIFIED Requirements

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
