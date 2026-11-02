Tier: T1

# AURO-68: scaffold each application's code

Plane: AURO-68, "Scaffold each application's code", a sub-item of AURO-2 "Create repos with CI templates".

## Problem

The repository holds decisions, process and skills, but no code: no `go.mod`, no uv or Yarn workspace, no Makefile, a `.mise.toml` that pins only Node and OpenSpec, and no workflow. Every command CLAUDE.md and the README promise, `make check`, `make generate`, `make up`, is an agreed interface with nothing behind it, and every Sprint 0 and Sprint 1 ticket starts by inventing its own layout unless one exists first. AURO-67 is already working around the gap by planning its own `go.mod` and Makefile targets.

This change lays down the layout ADR-002 prescribes with the toolchains ADR-004, ADR-005, ADR-006 and ADR-014 to ADR-017 chose, so that `make check` runs lint, types and unit tests for Go, Python and the console on a fresh clone, generated code comes from `make generate` from day one, every shipped service has a Dockerfile, and a laptop gets Postgres and Keycloak from `make up`.

Who has it: everyone starting a ticket this week, and AURO-69, which needs `make check` and the images to gate. Why now: the team started on Monday 2 November 2026, and AURO-2's acceptance criteria cannot be shown without this.

Tier T1: no contract, schema or request-path code. The TypeSpec and `.proto` files are empty namespaces that exist only to exercise the generators; real contracts land under their own tickets (CLAUDE.md).

## Non-goals

- The CI gates beyond a bootstrap workflow. AURO-69 extends `ci.yml` with path filters, SBOM, Trivy and the ADR-008 gate table.
- `deploy.yml`, the registry push and Coolify. AURO-70.
- agentgateway, OpenFGA, Langfuse, the OTel collector and Ollama in Compose. A-005 appends them to the file this change creates.
- Database migrations, the `make db-*` targets and the Postgres init SQL. AURO-67 adds `make/db.mk` and fills `deploy/compose/postgres/initdb/`.
- Any real API operation, proto message, console page, Python endpoint beyond `/healthz`, or business logic.
- The policy engine, `internal/policy` and `config/openfga`. A-007.
- Helm and OpenTofu under `deploy/`. Sprint 2.
- cosign signing. Deferred until the registry is confirmed (ADR-006).

## Blast radius

| Kind | Touched |
|---|---|
| Modules | New: `go.mod` with `cmd/{authorizer,registry,hooks,auro}`, `internal/buildinfo`, `internal/console`; the uv workspace `python/{connect,evidence,redact,teams-bot,models}`; the Yarn workspace `console/` and `api/typespec`; `proto/` |
| Tooling | New: `Makefile` and `make/*.mk`, `.golangci.yml`, `biome.json`, `.gitattributes`, `.dockerignore`, `scripts/check-generated.sh`, `.github/workflows/ci.yml` (bootstrap), `.github/dependabot.yml`. Extended: `.mise.toml`, `.gitignore` |
| Generated paths | `api/openapi/`, `api/jsonschema/`, `internal/api/generated/`, `internal/generated/hookpb/`, `console/src/shared/api/`, `console/src/generated/`, `python/models/src/auro_models/generated/` |
| Images | Seven Dockerfiles: `cmd/{authorizer,registry,hooks}`, `python/{connect,evidence,redact,teams-bot}` |
| Local stack | `deploy/compose/compose.yaml`, `deploy/.env.example`, `config/keycloak/auro-realm.json` |
| Tables, endpoints, jobs, flags | None |
| Existing code | The command tables in `CLAUDE.md` and `README.md`; one line in ADR-002 if `python/models` is accepted |

Clashes: AURO-67 (plan PR open) adds `go.mod` dependencies and Makefile targets; this change creates both, so it merges first and AURO-67 adds `make/db.mk` plus one `include` line. A-005 extends `deploy/compose/compose.yaml`. AURO-69 starts from the bootstrap `ci.yml`. `scripts/active-plans.sh` lists AURO-67 only.
