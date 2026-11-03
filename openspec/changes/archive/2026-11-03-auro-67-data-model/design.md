# Design: AURO-67 the platform data model

[docs/data-model.md](../../../docs/data-model.md) explains the design: ten principles, the conventions, the walkthroughs. [contract.sql](contract.sql) is the exact database. This file says how the contract becomes files and how we know they are right. Where the note and the contract disagree, the contract is right and the note is amended.

## Interfaces

No TypeSpec or `.proto` change. The contract of this change is `contract.sql`, the diff from an empty Postgres 16. The two Go packages later tickets and the locked tests depend on are:

The packages are `github.com/jackc/pgx/v5`, `.../pgxpool` and `.../pgconn`; a refused statement comes back as a `*pgconn.PgError`, whose `Code` is the SQLSTATE.

```go
package db // internal/db

// Bootstrap runs bootstrap.sql. adminURL must be able to create roles and schemas.
func Bootstrap(ctx context.Context, adminURL string) error

// Migrate runs every pending migration. Each connection runs SET ROLE auro_migrate
// first, so url can be any login that holds that role, and every object gets the
// right owner and default privileges.
func Migrate(ctx context.Context, url string) error

// MigrateDownTo reverses migrations down to version. Version 0 reverses them all.
func MigrateDownTo(ctx context.Context, url string, version int64) error

package dbtest // internal/db/dbtest

type DB struct {
	URL  string        // the container's superuser
	Pool *pgxpool.Pool // the same login, so it bypasses row-level security
}

// New starts a Postgres 16 container, runs Bootstrap and Migrate, and removes the
// container when the test ends.
func New(t testing.TB) *DB

// AsRole runs fn in a transaction after SET LOCAL ROLE, then rolls back. It returns
// fn's error, so a test can assert the Postgres error code. A statement that fails
// aborts the transaction, so each refused statement gets its own AsRole.
func (d *DB) AsRole(t testing.TB, role string, fn func(tx pgx.Tx) error) error

// Seed loads demo/northwind/seed.sql on a new connection as auro_migrate, and fails
// the test on any error.
func (d *DB) Seed(t testing.TB)
```

`cmd/registry` gains one flag beside `-version` and `-healthcheck`. `registry -migrate` calls `db.Migrate` with `AURO_MIGRATE_DATABASE_URL` and exits, before main reads any other configuration, because the migrate service holds only that value. The image has no shell, so the binary is the only thing that can run the migrations there.

## Getting a database ready

A migration can't create the role it runs as, and Postgres 15 closed `public` to non-owners, so goose has no table until someone with more rights has run. That is the bootstrap: `internal/db/bootstrap.sql`, run once per database by an admin. It creates the three `NOLOGIN` roles, grants `auro_migrate` `CREATE` on the database, and creates the `goose` schema. It is idempotent and holds no password. It has no Down, so roles outlive `goose down-to 0`.

Login users hold one role each, are created by the environment, and never appear in a migration. Row-level policies and grants apply to a login through its role.

| Environment | Bootstrap and logins | Migrate login |
|---|---|---|
| Tests | `dbtest.New`, through `db.Bootstrap`, as the container's superuser. No logins | The superuser, then `SET ROLE` |
| Laptop | `scripts/db-reset.sh`, which pipes the file to `psql` in the Compose Postgres, then creates `auro_registry_login` and `auro_authorizer_login` with passwords from `.env` | `POSTGRES_USER`, through `AURO_MIGRATE_DATABASE_URL` in `.env` |
| DAE, UAT | By hand, once, in the Postgres resource's terminal, as `docs/DEPLOYMENT.md` says. Also creates the `auro` database and `auro_migrate_login` | `auro_migrate_login`, in the one-shot `migrate` service |

## Data changes

Fresh database, so there is no backfill anywhere. Every migration has a `-- +goose Down` that reverses it, and `goose down-to 0` leaves an empty database apart from what the bootstrap made.

| # | File | Up | Down |
|---|---|---|---|
| 1 | `..._schemas.sql` | create the eight schemas | drop them |
| 2 | `..._grants.sql` | `USAGE` on schemas; default privileges per schema | revoke them |
| 3 | `..._vocab.sql` | the nine enum types | drop types |
| 4 | `..._registry.sql` | 16 tables; `DELETE` on the five replaceable tables; the Authorizer's insert grant; row-level security and three policies on `principal` and `principal_identity` | drop tables |
| 5 | `..._jobs.sql` | the job table and its index | drop |
| 6 | `..._approvals.sql` | four tables; the trigger that freezes a used token; `DELETE` on `token`; the Authorizer's select on `approval` and `token`, and its column update on `token` | drop |
| 7 | `..._connect.sql` | three tables | drop |
| 8 | `..._decisions.sql` | the partitioned table, the sequence, both triggers, the indexes, three named months and the default, `ensure_partitions()`, then one call to it | drop |
| 9 | `..._auth.sql` | the session table | drop |
| 10 | `..._evidence.sql` | two tables | drop |

The order follows the foreign keys: `decisions` points at `approvals` and `connect`, and `connect` and `evidence` point at `jobs`. Nothing has a constraint back to the log.

Timestamps are assigned when the branch is ready to merge, with `make migration-renumber`, so they sort after everything on `develop` (ADR-004).

The seed is `demo/northwind/seed.sql`, run as `auro_migrate`. Every `source` column it fills holds `seeded`; `registry.rule` and `registry.policy` use `origin`, which holds `auro_default` for the Privacy Act starter. Decision rows are stamped inside the current UTC month, never earlier, so they land in a real partition on any date. Identities take their issuer from `current_setting('auro.seed_issuer', true)`, falling back to the local Keycloak's URL, and their subjects are the fixed user ids in `config/keycloak/auro-realm.json`. `group_mapping` is seeded too, so a seeded person who signs in meets their own row and groups. On DAE the seed runs by hand in the Postgres resource's terminal, because the image has no `psql`, with `auro.seed_issuer` set to `KEYCLOAK_PUBLIC_URL` plus `/realms/auro`. The DAE realm keeps the local users' fixed ids, so the subjects match.

`make db-reset` runs `scripts/db-reset.sh`: recreate the database, bootstrap, create the two logins, migrate, seed. When `auro apply` exists, the seed's declared objects move to a Northwind policy repo and this file shrinks to the observed rows; that is a deviation to record then, not now.

## Test strategy

Locked tests, written by the reviewer from `specs/` and `contract.sql` before any migration exists (ADR-007, `/tests-from-plan`), go through `dbtest`. `SET ROLE` is enough for privilege checks because neither service role is a superuser or an owner. Tests qualify every name, because a role keeps the session's `search_path`. `auro_migrate` owns the tables, so a test that runs as it bypasses row-level security but not the triggers.

Locked tests copy what they expect out of `contract.sql` rather than read it at run time, because the final PR archives the change and moves the file.

What the locked tests cover is the spec: schemas and roles exist, the vocabulary is closed, each role can do exactly what `contract.sql` grants and nothing more, the observed-only policy holds, the decision log refuses rewrites and routes rows to the right partition, `seq` increases across partitions, a blocked month is reported, a used token can't be changed, the partial unique indexes hold, nothing has a foreign key to the log, every time column is `timestamptz`, cleanup can delete a job, every migration reverses, and the seed loads.

Human walkthrough: one, `make db-reset` on a laptop with the Compose Postgres, followed by `psql` listing the tables: 28 tables in eight schemas, and console-facing seed rows that read as fictional Northwind data and nothing else. Everything else is machine-checked.

`contract.sql` has already run on the pinned Postgres 16.15: bootstrap twice, every migration up as `auro_migrate`, each scenario by hand, every Down, and up again.

## Non-functional requirements

- **Performance.** No request-path code in this change. Partition pruning on `at` keeps the list and the evidence period queries inside one or two partitions. `(id)` serves the lookups by decision id, which can't prune. The row-level policy costs one expression per insert on two tables, and only for the Authorizer's observed inserts.
- **Security.** Least privilege by role: `auro_migrate` owns everything and is used only by goose; the two service roles get `contract.sql`, enforced by default privileges so a forgotten `GRANT` fails closed. Neither service role has `TRUNCATE`, and only named tables have `DELETE`. Only two columns of `approvals.token` are updatable by the Authorizer, and a used token is frozen for every role. Token values are never stored, only hashes. Only the Authorizer can insert a decision, and no role can update or delete one. `ensure_partitions()` is revoked from `PUBLIC`, pins its `search_path` and caps `months_ahead`.
- **Accessibility.** N/A.
- **Privacy.** No column holds content: `jsonb` columns carry ids, hashes, field names, domains and counts (ADR-022). The seed is fictional Northwind data. Reviewed by eye on the PR, because a machine cannot tell content from metadata.

## Rollout and rollback

Migrations run from the embedded files by `make db-migrate` locally and by the one-shot `migrate` service on DAE, which runs `/registry -migrate` from the same `auro-registry` image and tag as the deploy. `registry` starts only once `migrate` has exited 0, so a failed migration leaves `/healthz` short of the new version and `deploy.yml`'s version check fails the run. The services never hold migrate credentials, and the runner never sees a database value.

Order on DAE: create the database, run the bootstrap and add `AURO_MIGRATE_DATABASE_URL` to the Coolify resource before the first deploy that carries `migrate`, because `coolify.yaml` refuses to start without it.

Pinning `IMAGE_TAG` to an earlier build rolls back the binaries, not the schema: its `migrate` should find nothing to run and exit 0, which group 7 proves, and the older build then runs on the newer schema. DAE's database is disposable until Sprint 2, so rollback there is to drop it, repeat the bootstrap and redeploy; after that, rollback is `goose down` of the offending file, and every down is tested. A migration that sorts before something on `develop` fails CI, not DAE.

## Observability

Goose's version table says what is applied. Nothing else in this change emits anything. `ensure_partitions()` returns each month's state. The job ticket's acceptance criteria, named here so they are not forgotten: log each partition created, and alert when a month is `blocked` or fewer than two months are ahead.

## Risks

- A-007 may pick OpenFGA, which keeps its own store. That changes how `registry` is projected, not the tables. Low.
- A month can be blocked: if the maintenance job is late, that month's rows land in the default partition, and the month's partition can't be created while they sit there. Nothing is lost and queries still find them, so they can stay. Moving them is a deliberate one-off migration as `auro_migrate`: disable `refuse_rewrite`, hold the rows, delete them from the default, create the partition, reinsert them, enable the trigger, all in one transaction, proven on the contract. Medium, owned by the jobs ticket.
- Attaching a partition takes `SHARE UPDATE EXCLUSIVE` on the log, so inserts carry on, but `ACCESS EXCLUSIVE` on the default partition and a brief lock on the tables its foreign keys point at, chiefly `registry.principal`. `lock_timeout` bounds each wait to two seconds, per month. Low.
- `seq` has no unique constraint, because a partitioned table can only enforce one that includes `at`. Only `internal/decisionlog` writes it. V-001 settles the order. Low.
- Default privileges are per grantor: a table created by any role other than `auro_migrate` would not inherit the grants. `db.Migrate` sets the role on every connection, and the ownership scenario checks the result.
- `make/db.mk` and AURO-71's changes both touch `go.mod` and `make/`, and both change `cmd/registry/main.go`. First to merge wins; the other merges `develop`. Low.
- Row-level security with no policy for a role denies that role every row, silently. The registry role's every-row policy and the Authorizer's select policy exist for exactly this reason, and the spec checks both.
- Only the owner of a partitioned table may add a partition, and the registry binary does not own the log. `ensure_partitions()` as `SECURITY DEFINER` is the one piece of migrate-owned code a service role may run. Its body creates partitions and nothing else.

**If this is wrong, and how we would know.** Before merge, a wrong grant, policy or constraint fails a locked test in CI. After merge, nothing runs against this schema until the next Go ticket, so a mistake surfaces as that ticket's first failing test, within its first hour, not on DAE. This change deploys nothing on its own.

## Stop and amend, specific to this plan

- Any table, column, index or constraint that differs from `contract.sql`.
- Any grant beyond `contract.sql`, including a wider update on `approvals.token`.
- Any `jsonb` column whose seed or test data holds text that could be a prompt, a payload or a person's details.
- A migration that creates or alters anything outside the eight schemas.

## I'm not sure about

Five questions came up while drafting. Thahsan answered them on 2 November 2026; the answers are decisions of this plan, and the reviewer is welcome to challenge any of them.

- **Login users.** Always created by the environment, never in a migration, not even for laptops.
- **The seed.** A SQL seed with `source = 'seeded'` is acceptable now. When `auro apply` exists, the declared objects move to a Northwind policy repo and the file shrinks to observed rows, logged as a deviation then.
- **Observed-only inserts.** Row-level security, not a trigger. It is new to the team, so the migration carries a comment saying what it does and why.
- **The migrate step on DAE.** A one-shot container in the Compose resource runs the migrations before the binaries start, the same `db.Migrate` path a laptop takes. Database credentials never reach the CI runner.
- **Partitions.** The first decisions migration names its partitions, `2026_11`, `2026_12` and `2027_01`, plus the default. The maintenance job takes over from there.

The self-review of 2 November changed the plan in ways that nobody has challenged yet:

- Roles and the `goose` schema moved from a migration to a bootstrap, because no migration could create them.
- `registry.rule.source` and `registry.policy.source` became `origin`, because they mean something different from `vocab.object_source` and could not hold `seeded`.
- `group_member`'s primary key gained `source`, so apply and sign-in each own their rows. A member is anyone with a row.
- `registry`, `approvals`, `connect` and `evidence` lose `DELETE`, apart from named tables, and "all" is gone from the grants.
- `auro_registry` loses insert on the log, which only the seed used. The Authorizer is the one writer.
- The Authorizer's policies also require a null `key` and an observed principal, and a used token is frozen by a trigger.
- `group_member` gained `issuer`, so a sign-in can remove a row whose mapping is gone.
- The decisions migration also calls `ensure_partitions(3)`, because a deployment migrated after January 2027 would otherwise start with no current month.

What remains uncertain: whether the team finds row-level security readable in review, and how Coolify reports a one-shot service that exits. AURO-70 had no such service, so the first DAE deploy with `migrate` settles the second one.
