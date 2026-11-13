# Authorizer

The one decision engine. The hooks and registry binaries call its `Decide` RPC, `auro.authorizer.v1` in [authorizer.proto](../../proto/auro/authorizer/v1/authorizer.proto), and the gateway reaches it as an `ext_authz` gRPC server (ADR-004, ADR-018). It's a stub until its ticket lands: it has no port yet, so it logs one line and exits. `-cases` already answers a case file with the registry's rules (see [Case files](#case-files)).

## Run

Run this from the repo root with mise active ([Getting started](../../README.md#getting-started)).

```bash
go run ./cmd/authorizer
```

Expect one JSON log line with `"msg":"nothing to serve yet"`, then exit code 0.

`go run ./cmd/authorizer --version` prints `0.0.0-dev`. `make build-go` puts a binary with the real version and commit at `bin/authorizer`.

## Case files

`-cases` answers each case in a case file (ADR-026), in the shape of `api/jsonschema/PolicyCaseFile.json`, with the latest applied rules in the registry, then exits. It needs `DATABASE_URL`, as a login that holds `auro_authorizer`. With the local stack up and `make db-reset` run, `auro_authorizer_login` is that login, with the password `.env` holds as `AURO_AUTHORIZER_LOGIN_PASSWORD`. Its URL is the registry's `DATABASE_URL` with that login and password.

```bash
DATABASE_URL=<Postgres as auro_authorizer_login> go run ./cmd/authorizer -cases demo/northwind/cases.yaml
```

It reads the rules once, in one `REPEATABLE READ`, read-only transaction, and builds each call from the case's keys, with no lookup of its own. `entry_point` defaults to `gateway`, and `approved` stands for a checked approval token. It compares nothing: the caller compares each answer with the case's `expect`, `reason_code`, `rule` and `routed_to`.

| Output | Holds |
|---|---|
| stdout | One `DecideResponse` per case, in file order, one JSON object per line: protojson with proto field names, enums by name such as `"RESULT_ALLOW"`, and unset fields left out |
| stderr | Why it stopped, such as a refusal naming the rule's `@id` or the registry row, and each of the rules' warnings |
| Exit 0 | Every case was answered |
| Exit 1 | The rules were refused, and stdout is empty |
| Exit 2 | A usage, configuration, database or file error, including a registry with nothing applied |

## Test

```bash
make check-go
```

The tests here cover `-cases`, with a database from `dbtest`. The case file's reading and the answers' shape are tested in `internal/policycases`, and the evaluator in `internal/policy`. AURO-19's locked acceptance tests build this binary and run `-cases` against a real database.

## Image

```bash
make image-authorizer
docker run --rm registry.typeb-lab.online/auro-authorizer:dev
```
