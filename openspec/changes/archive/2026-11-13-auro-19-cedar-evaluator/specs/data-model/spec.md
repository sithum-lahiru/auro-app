# data-model

## MODIFIED Requirements

### Requirement: A seeded laptop

`make db-reset` SHALL rebuild the local database from the bootstrap, the migrations and the Northwind seed, and the seed SHALL load on any empty migrated database, on any date. Its scenarios are unit tests, not locked tests, so AURO-67's locked copy of "the seed loads", which wants every rule and policy `auro_default`, is out of date.

#### Scenario: the seed loads

- **WHEN** `dbtest.New` and then `Seed` run on an empty database
- **THEN** the seed applies without error, every row in `registry.principal`, `principal_identity`, `group`, `group_member` and `resource` has `source = 'seeded'`, the `northwind-access` row in `registry.policy` and every `registry.rule` row in it have `origin = 'custom'`, every other row in `registry.rule` and `registry.policy` has `origin = 'auro_default'`, and `decisions.decision` holds at least one row for each `entry_point` and at least one with `result = 'pending'`

#### Scenario: seeded rows land in a real partition

- **WHEN** `Seed` has run
- **THEN** `decisions.decision_default` is empty

#### Scenario: the issuer varies by environment

- **WHEN** `ALTER DATABASE` sets `auro.seed_issuer` to `https://auth.example.test/realms/auro` and `Seed` then runs
- **THEN** every row in `registry.principal_identity` with `kind = 'oidc'` has that issuer
