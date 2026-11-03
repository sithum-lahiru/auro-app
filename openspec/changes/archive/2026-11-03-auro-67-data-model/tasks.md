# Tasks: AURO-67 the platform data model

Foundations first. Each group stays under 600 changed lines so it can be one sub PR into `AURO-67/mthahzan/DataModel`. The gate before group 1 is the reviewer's locked tests from `specs/` and `contract.sql`, written with `/tests-from-plan`; the implementer never edits them. `contract.sql` holds the text of the bootstrap and of every migration's Up.

## 1. Migration tooling and the test helper

- [x] `internal/db/bootstrap.sql` and `Bootstrap`, `Migrate`, `MigrateDownTo` exactly as `design.md` states them: migrations embedded, goose with the `pgx` driver, `allow-missing` off, version table `goose.goose_db_version`, `SET ROLE auro_migrate` on every connection
- [x] `internal/db/dbtest`: `New`, `AsRole` and `Seed` exactly as `design.md` states them
- [x] `cmd/registry`: the `-migrate` flag, reading `AURO_MIGRATE_DATABASE_URL`, handled before any other configuration; `cmd/registry/README.md`
- [x] `make/db.mk` with `db-migrate`, `db-reset`, `migration-renumber`; `scripts/db-reset.sh`; `scripts/migration-renumber.sh` renames this branch's files to the current time
- [x] `deploy/.env.example`: `AURO_MIGRATE_DATABASE_URL`, `DATABASE_URL` and the two login passwords, as laptop placeholders
- [x] `go.mod` with `pgx`, `goose`, testcontainers, as ADR-004 chose; nothing else

## 2. Schemas, grants, vocabulary

- [x] Migration 1: the eight schemas
- [x] Migration 2: `USAGE` on schemas, default privileges per schema on tables and sequences
- [x] Migration 3: the nine enum types
- [x] Downs for all three; the migrations-reverse scenario passes

## 3. The registry schema

- [x] Migration 4: 16 tables with their checks, unique constraints and the partial unique index on `model_approval`
- [x] `DELETE` for `auro_registry` on the five replaceable tables; `INSERT` for `auro_authorizer` on `principal` and `principal_identity`
- [x] Row-level security on those two tables: enable; the three policies; the comment saying why
- [x] Grants and observed-only scenarios for `registry` pass

## 4. Jobs, approvals, Connect

- [x] Migration 5: `jobs.job` and its index
- [x] Migration 6: `approval`, `approver`, `token` with its partial unique index and frozen-when-used trigger, `notification`; `DELETE` on `token`; the Authorizer's select and column update
- [x] Migration 7: `connect.source`, `sync_run`, `interaction`
- [x] Token, approval, interaction and job-cleanup scenarios pass

## 5. The decision log, auth, evidence

- [x] Migration 8: `decisions.decision`, the sequence, both triggers, the indexes, the three named months and the default
- [x] `decisions.ensure_partitions(months_ahead int)` as `contract.sql` writes it, and the call to it
- [x] Migration 9: `auth.session`
- [x] Migration 10: `evidence.pack`, `access_review`
- [x] Append-only, partition, no-FK and conventions scenarios pass

## 6. The Northwind seed

- [x] `demo/northwind/seed.sql`: an apply row, seeded principals, groups, resources with two models and their approvals, the Privacy Act starter's rules and policy, label mappings, group mappings, a Connect source per feed, and decision rows for all three entry points plus one pending; `seeded` in every `source` column, `auro_default` in `origin`, decision times inside the current UTC month, the issuer from `auro.seed_issuer`, subjects from the realm's fixed user ids
- [x] `demo/**` in the `go` path filter of `.github/workflows/ci.yml`, so a seed-only change runs the tests
- [x] `make db-reset` loads it; the seeded-database scenarios pass
- [ ] Walkthrough on one laptop, noted on the final PR

## 7. Close

- [x] `deploy/compose/coolify.yaml`: the `migrate` service, on the `auro-registry` image and `IMAGE_TAG`, with `pull_policy: always`, `restart: "no"`, the command `/registry -migrate` and a required `AURO_MIGRATE_DATABASE_URL`; `registry` waits on `service_completed_successfully`
- [x] `deploy/compose/coolify.env.example`: `AURO_MIGRATE_DATABASE_URL`, marked `SECRET`
- [x] `docs/DEPLOYMENT.md`: the `auro` database, bootstrap and login users in the Postgres step; the service table and the Values table; the seed; rolling back an image leaves the schema
- [x] The `deploy-flow` scenarios pass
- [x] Prove that an older `-migrate` on a newer schema finds nothing to run and exits 0
- [x] `make migration-renumber`, then `/self-review`
- [ ] Final PR into `develop` archives this change
