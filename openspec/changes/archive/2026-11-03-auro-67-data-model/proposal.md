Tier: T2

# AURO-67: the platform data model

Plane: AURO-67, "build the data models", a sub-item of "Agent ready repos". Author: Thahsan (`mthahzan`).

## Problem

Auro has no database yet. Every Go package that lands from Sprint 0 on, the Authorizer, the registry binary, approvals, jobs, Connect's state and the console sessions, needs the same tables, and three of the five engineers are new to this stack. If each ticket invents its own tables, the decision log stops being one log, the vocabulary drifts, and the grants that make the ownership rules real never get written.

The design is explained in [docs/data-model.md](../../../docs/data-model.md), with the full ERD and seven scene walkthroughs under `docs/images/`. [contract.sql](contract.sql) is the exact result, proven on Postgres 16. This change turns it into a bootstrap, migrations and grants, with a disposable Northwind seed, so every later ticket builds on one schema.

Who has it: the whole team, from the first Go ticket. Why now: the team starts on Monday 2 November 2026, shared schema lands on `develop` first under its own ticket (CLAUDE.md), and every request-path ticket in Sprint 0 and 1 depends on it.

Tier T2 because it is a schema change, by definition.

## Non-goals

- `sqlc` queries. Each owning package writes its own with its feature: `internal/registry`, `internal/decisionlog`, `internal/approvals`, `internal/jobs`.
- TypeSpec models and the API. Own ticket, with the Connect endpoints first.
- The `auro apply` command and the projection of the registry into the policy engine (A-007).
- The hash chain and the nightly archive (V-001).
- The partition-maintenance job and the approval-expiry job as code. The job kinds are named here; `internal/jobs` implements them.
- The deploy workflow and the rest of the Compose stack. This change owns only the migrate service in `deploy/compose/coolify.yaml`, which AURO-70 left to it.
- Retention rules, spend tracking, drift findings. Not decided, not modelled.
- Row-level security anywhere but the two principal tables.

## Blast radius

| Kind | Touched |
|---|---|
| Modules | New: `internal/db` (bootstrap, migrations, the migrate functions), `internal/db/dbtest`, `demo/northwind/seed.sql`, `make/db.mk`, `scripts/db-reset.sh`, `scripts/migration-renumber.sh`. Changed: `cmd/registry` (a `-migrate` flag), `go.mod`, `deploy/.env.example`, `deploy/compose/coolify.yaml`, `deploy/compose/coolify.env.example`, `docs/DEPLOYMENT.md`, the `go` path filter in `.github/workflows/ci.yml`. The `deploy-flow` spec gains the migrate step |
| Tables | All 28 tables in eight schemas: `vocab` (9 enum types), `registry` (16), `decisions` (1, partitioned), `approvals` (4), `connect` (3), `jobs` (1), `auth` (1), `evidence` (2). A ninth schema, `goose`, holds only goose's version table |
| Roles | `auro_migrate`, `auro_registry`, `auro_authorizer`, all `NOLOGIN`, created by the bootstrap. Login users are environment configuration, not migrations |
| Endpoints | None |
| Jobs | None implemented. Named: `decisions.partitions`, `approval.expire`, `approval.notify`, `connect.sync`, `evidence.generate` |
| Functions | `decisions.ensure_partitions(months_ahead)`, `SECURITY DEFINER`, the only migrate-owned code a service role may run. `decisions.refuse_rewrite()` and `approvals.refuse_token_reuse()`, trigger functions |
| Flags | None |
| Existing code | `cmd/registry/main.go` gains the flag beside `-healthcheck`. No existing package reads the database yet |

## Other plans

- **AURO-70** is on `develop`. It left the migrate service to this change, so `coolify.yaml`, its env example and `docs/DEPLOYMENT.md` change in group 7. The DAE realm keeps the local users' fixed ids, so one seed serves both.
- **AURO-71** (drafted, no plan PR yet) depends on groups 1 to 5, because `auth.session` is in group 5 and each group sits on the one before. It uses `db.Migrate` and `dbtest`, and locally the `DATABASE_URL` login that `make db-reset` creates. `DATABASE_URL` on DAE stays with AURO-71. Both change `cmd/registry/main.go`, and `-migrate` must run before anything reads AURO-71's required values. `group_member`'s primary key is now `(group_id, principal_id, source, issuer)`, so sign-in deletes by issuer.
