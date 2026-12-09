# `auro` CLI

The Auro command line (ADR-004). It has `--version`, `auro test-policy` and `auro apply`.

## Run

Run these from the repo root with mise active ([Getting started](../../README.md#getting-started)).

```bash
go run ./cmd/auro --help
```

`make build-go` puts a binary with the real version and commit at `bin/auro`:

```bash
make build-go
./bin/auro --version
```

## test-policy

`auro test-policy [dir] [--cases <path>]` answers every case in a client policy repo's case file with the Authorizer's evaluator (ADR-026, ADR-029). `dir` holds the repo's `rules/`, `policies/` and `defaults.yaml`, and is `.` by default. The case file is `<dir>/cases.yaml` by default, in the shape of `api/jsonschema/PolicyCaseFile.json`.

It reads the repo with Auro's defaults built into the CLI. It reads the principals, groups and resources the cases name from the registry at `DATABASE_URL`, in one `REPEATABLE READ`, read-only transaction, as a login that holds `auro_authorizer`. It builds them as the Authorizer would after applying the repo, and writes nothing. Until entities have a repo layout, a client's policy CI needs a seeded registry too.

With the local stack up and `make db-reset` run, `auro_authorizer_login` is that login, with the password `.env` holds as `AURO_AUTHORIZER_LOGIN_PASSWORD`. Its URL is the registry's `DATABASE_URL` with that login and password.

```bash
DATABASE_URL=<Postgres as auro_authorizer_login> go run ./cmd/auro test-policy demo/northwind/policy --cases demo/northwind/cases.yaml
```

It prints a line for each case, `ok`, `FAIL` or `known`, with each field that differs under it. Then it prints a line for each rule that no case matches, and the counts. A case marked `known_failure` passes while its answer still differs, and fails once it doesn't, so the mark comes off.

| Exit | When |
|---|---|
| 0 | Every case passes, and some case matches every rule of an active policy |
| 1 | A case fails, a `known_failure` case passes, no case matches a rule, or the repo or the ruleset is refused |
| 2 | A usage, file, configuration or database error, `DATABASE_URL` missing included |

## apply

`auro apply --ref <ref> --repo <name> [--by person:<key>] [dir]` writes a client policy repo's rules and policies to the registry, with Auro's defaults built into the CLI (AURO-44). `dir` is the repo's folder in a Git checkout, `.` by default. `--ref` is a branch, tag or commit in that checkout, and apply reads that commit with `git`, never the working tree. `--repo` is the repository's name, kept on the apply's row.

It writes Postgres itself, as a login that holds `auro_registry`. With the local stack up and `make db-reset` run, that's `auro_registry_login`, with the password `.env` holds as `AURO_REGISTRY_LOGIN_PASSWORD`. Until F1 (AURO-246) moves apply into the registry binary, whoever holds that login can apply.

`--by` names the registered person applying it: declared or seeded, active and keyed. It's self-asserted until F1. It may be left out only while the registry holds no registered person, and the apply then records no one.

```bash
DATABASE_URL=<Postgres as auro_registry_login> go run ./cmd/auro apply demo/northwind/policy --ref HEAD --repo northwind/policy --by person:jordan.blake
```

Applies run one at a time, and one that waits says which apply it waits for. Each builds the ruleset as the Authorizer would before it writes, and refuses what the Authorizer would refuse. It prints the apply's id, the commit and what it added, changed and retired. It warns when the last apply was by another version of the CLI, whose Auro defaults may differ. The Authorizer picks the apply up at its next rebuild.

Apply writes rules and policies only. Until declared principals, groups, resources and models have a repo layout, they come from the seed, so a scope or a route can only name a row that's already there.

| Exit | When |
|---|---|
| 0 | Applied |
| 1 | The repo or the ruleset is refused, or the write failed. The apply's row is `failed`, with the error |
| 2 | A usage, configuration or database error, a ref that names no commit, or a `--by` that names no registered person, or none while one is registered. No row is written |

## Test

```bash
make check-go
```

`TestNorthwindGate` runs `test-policy` on Northwind's repo against the seed, so a rule change that breaks a case fails CI's `go` job (AURO-22).

## Image

There is none. The CLI ships through GoReleaser.
