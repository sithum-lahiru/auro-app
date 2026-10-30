# Go

The Go module covers `cmd/` and `internal/`. See ADR-004, ADR-009, ADR-012, ADR-021, ADR-022 and ADR-023.

## Rules

- **Standard library first.** Use `net/http`, and generated server code from `oapi-codegen`. A new dependency is a stop-and-amend item.
- **SQL stays visible.** Queries go through `sqlc`, and connections through `pgx`.
- **One decision engine.** Hook endpoints are thin translators: they authenticate the vendor, map the payload, call the Authorizer over gRPC and return the vendor's format. They hold no copy of the rules.
- **Identity goes through `internal/identity`.** Never read `oid`, `sub` or `roles` directly. A principal is one Auro ID with one or more issuer-plus-subject identities.
- **Decision records go through `internal/decisionlog`.** Nothing else writes to that table.
- **Background work goes through `internal/jobs`.** A queue never sits between a request and its answer.
- **Default to deny.** On the request path, an error or a missing rule never becomes an allow unless a named failure rule says so.
- **Logs use `slog` and carry no content.** No prompts, payloads, tokens or personal information.

## The hook

The hook has a hard deadline of 700 to 800 ms and a target of 300 ms at p95. While answering, it never calls Graph, Purview, a model or the database. Decode tolerantly: don't reject unknown fields or API versions. Both allow and block are HTTP 200.

## Migrations

- Migrations use goose, with timestamp names. `allow-missing` stays off.
- A new migration must sort after everything on `develop`. If CI says it doesn't, run `make migration-renumber`.
- Your local database is disposable. Use `make db-reset`.

## Tests

Use standard `testing`, plus testcontainers against real Postgres. Tests assert behaviour, not implementation.
