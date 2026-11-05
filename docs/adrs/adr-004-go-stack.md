# ADR-004: Go Stack

## Status

Accepted

## Date

2026-10-30

## Decision

The Authorizer, registry, hook endpoint and CLI are written in Go, as four binaries in one module.

| Concern | Choice |
|---|---|
| HTTP | Standard `net/http`, with server code from `oapi-codegen` |
| gRPC | `grpc-go`, with `go-control-plane` types for `ext_authz` |
| Hook to Authorizer | Our own `.proto`, built with `buf` |
| Database | `pgx`, `sqlc` and `goose`, with timestamp-named migrations |
| Sign-in | `golang.org/x/oauth2` and `go-oidc`, with sessions in Postgres |
| Policy rules | `cedar-go`, in process (ADR-029) |
| Logging | `slog` |
| CLI | `cobra`, released with GoReleaser |
| Lint | `golangci-lint` |
| Tests | Standard `testing`, plus testcontainers |

ADR-029 chose Cedar for policy rules. Relationships, such as group membership and an agent's owner, are Cedar entities loaded from the registry, so there's no separate relationship store. The OpenFGA Go SDK was listed here for relationships until 5 Nov 2026.

### Migrations

- A new migration must sort after everything already on `develop`. CI checks this on PRs into `develop`, and goose's `allow-missing` stays off.
- `make migration-renumber` renames a branch's migrations to the current time. This is safe because feature branches never deploy to a shared database.
- Laptop databases are disposable. `make db-reset` rebuilds them from migrations and the Northwind seed data.

## Rationale

Go is the pack's choice for the control plane. The standard library covers most of what we need, which keeps the dependency tree and the SBOM small for a product that clients run themselves and put through security reviews. `sqlc` keeps SQL visible on the request path while still giving typed code. Testcontainers runs tests against real Postgres, which matters for a system whose guarantees live in the database.

## Consequences

- There are few dependencies to patch and explain.
- Some things a framework provides, such as middleware and routing helpers, are ours to write.
- Developers new to Go need ramp-up time in Sprints 0 and 1.
- Integration tests need Docker on the runner.
- A migration that lands out of order fails in CI, not on DAE.

## Alternatives Considered

- Web frameworks such as Gin or Echo: rejected, because the standard router is enough.
- GORM: rejected, because it hides the SQL we most need to review.
