Tier: T2

# AURO-71: console sign-in

Plane: AURO-71.

## Problem

The console has no login, and `cmd/registry` serves everything to anyone, now including on DAE's public domain. The demo "absolutely needs a login", done properly, and the console approves decisions about people, so basic auth at a proxy was ruled out on 30 October. Every console feature from Sprint 1 needs a signed-in user with roles, and every API endpoint needs something to refuse an unknown caller. AURO-64's demo console is planned on top of this change.

The flow is settled in ADR-015, the identity model in ADR-012 and the libraries in ADR-004. The tables are on `develop` since AURO-67, in docs/data-model.md. This change builds the flow: a person opens the console, signs in with OIDC against Keycloak, lands back on the URL they pasted, and sees their name and roles.

Who has it: everyone building or demonstrating the console. Why now: Sprint 0 moved console login up from U-001 so the team starts from a working skeleton, and it is the first real Go feature, so what it does here gets copied.

Tier T2 because it adds an API contract, reads and writes shared tables, and is authentication by definition.

## Non-goals

- Gateway JWT validation (B-002). It reuses `internal/identity`, and nothing here builds it.
- Machine auth for Connect, the CLI and the Teams bot. The `/api/` chain will need a second path for them; this change does not add one.
- Real Entra sign-in on a deployed console, and the `assertion` credential. Follow-up work after the tenant go/no-go. This change ships only the example block and claim fixtures. The laptop test ADR-012 asks for by 13 November runs on `kind: secret` and needs no other code; see `design.md`.
- Fixing Keycloak on DAE, which answers 503 today. That's AURO-2's, and DAE sign-in needs it.
- A login chooser. A deployment signs in with one issuer.
- Role-based screens, the mockup's sidebar and navigation (U-001, K-001), and a full CSP. The shell sends only `frame-ancestors 'none'`. Which role each operation needs is AURO-64's role table; this change only shuts out a session with no roles.
- An access log for `/auth/*`. Whatever logs it later must drop query strings (ADR-017), because `code` is in a URL.
- A session list or revocation screen.
- Any migration. AURO-67's tables are enough; a missing column would be an amendment to its spec.

## Blast radius

| Kind | Touched |
|---|---|
| Modules | New: `internal/identity`, `internal/auth` with `authtest`, `internal/registry`, hand-written files in `internal/api` beside `generated/`, `console/src/features/session`, `console/src/shared/hooks/use-me-query.ts`, `console/src/shared/services/sign-in.ts`. Changed: `cmd/registry`, `internal/console`, `console/src/app.tsx`, `console/src/routes/__root.tsx`, `console/orval.config.ts`, `console/vite.config.ts`, `console/playwright.config.ts`, `console/e2e/` |
| Contract | `api/typespec/main.tsp`: `Role`, `Me`, `Problem`, `getMe`. Regenerates `api/openapi/`, `api/jsonschema/`, `internal/api/generated/`, `console/src/shared/api/` and the Python models |
| Tables | Reads and writes, no schema change: `registry.principal`, `registry.principal_identity`, `registry.group_member`, `auth.session`; reads `registry.group_mapping`. As `auro_registry`, through `auro_registry_login` |
| Endpoints | New: `GET /auth/login`, `GET /auth/callback`, `POST /auth/logout`, `GET /api/me`. Changed: `/` now needs a session for the shell; `/api/` becomes a real handler |
| Jobs | None. Expired sessions are deleted at sign-in until `internal/jobs` exists |
| Config | New: `config/identity/issuers.yaml`, for laptops and DAE, and `config/identity/issuers.example.yaml`. New env: `AURO_PUBLIC_URL`, `AURO_ISSUERS_FILE` and `KEYCLOAK_PUBLIC_URL`, beside the existing `DATABASE_URL` and `KEYCLOAK_AURO_CLIENT_SECRET`. Changed: `config/keycloak/auro-realm.json`, `config/keycloak/auro-realm.dae.json`, `deploy/compose/compose.yaml`, `deploy/.env.example` |
| DAE | `deploy/compose/coolify.yaml` and `coolify.env.example` give `registry` its env. `cmd/registry/Dockerfile` copies the issuer file and sets `AURO_ISSUERS_FILE`. `docs/DEPLOYMENT.md` gains the registry login and the realm edits by hand, and its post-deploy check expects a 302 from `/` |
| Dependencies | `go-oidc` and `x/oauth2`, named by ADR-004. From indirect to direct: `go.yaml.in/yaml/v3`, and `github.com/google/uuid`, the type oapi-codegen generates and AURO-64 uses. `sqlc` as a `go tool`, as AURO-64 plans; whichever lands first adds it |
| Make | New: `run-registry`, and `generate-sql` under `make generate` |
| Generated | New paths `internal/auth/internal/queries` and `internal/registry/internal/queries`, in `check-generated`, `.gitattributes`, `lefthook.yml`, `.golangci.yml`, the edit guard, CI's `generated` filter and `scripts/check-pr-size.sh`. CI's filter also gains sqlc's inputs: `sqlc.yaml`, the query `.sql` files and `internal/db/migrations/**` |
| Docs | READMEs for the registry, console and Keycloak; `127.0.0.1` everywhere. ADR-013 names the laptop test's secret as its one exception |

The behaviour change that matters to others: once group 7 merges, the registry won't serve without four things:
- `AURO_PUBLIC_URL`
- `AURO_ISSUERS_FILE`
- `DATABASE_URL`
- every env name its issuer file uses, which for Keycloak are `KEYCLOAK_PUBLIC_URL` and `KEYCLOAK_AURO_CLIENT_SECRET`

`-version`, `-migrate` and `-healthcheck` need none of them. Every `/api` call needs a session, and every one except `/api/me` needs a role. `/healthz` stays public. DAE needs its values and two by-hand steps before the first deploy that carries this change.

## Other plans in flight

- **AURO-64**, Kishon's demo console (plan PR auro#52), builds on this change. This design gives it the `Caller` signature it wrote and the `Problem` model it drafted, plus a 503. Its operations join this `Server` rather than mounting a second handler, and its plan needs those small amendments, listed in design.md. Both edit `cmd/registry/main.go`, `internal/api`, `__root.tsx`, `sqlc.yaml`, `make/go.mk` and `go.mod`. This one lands first, because AURO-64's group 3 needs it.
- **ADR-028** (Go layers) lands on `develop` first, under its own ticket. This change follows it.
- **AURO-67, AURO-69, AURO-70 and AURO-82** are on `develop`.
  - From AURO-67: its tables, `dbtest`, the Northwind seed and the registry's login.
  - From AURO-70: DAE's resource and realm file.
  - From AURO-82: CI runs only this change's own locked tests, on its final PR.
- **AURO-2**: Keycloak on DAE answers 503. DAE sign-in waits for that fix; laptops don't.
- **A-005** appends to `compose.yaml` and `deploy/.env.example`. Small.
- **Realm edits** now go in two files, `auro-realm.json` and `auro-realm.dae.json`. The `Auro.Admin`, `Auro.Approver` and `Auro.Viewer` names in the Sprint 0 doc are replaced by `admin`, `approver` and `auditor`, which the realms, the seed and U-001 already use.

`/api/me` and `Problem` ship inside this change, not on `develop` first under their own ticket. CLAUDE.md asks that for shared contracts, so other people can build on mocks. AURO-64 is the only other consumer, its locked tests use a stub `Caller`, and its group 3 merges after this change anyway, so a separate T2 plan for one GET isn't worth it.
