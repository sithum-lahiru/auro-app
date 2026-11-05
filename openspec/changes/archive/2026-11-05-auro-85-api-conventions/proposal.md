Tier: T2

# AURO-85: API conventions

Plane: AURO-85.

## Problem

The API and the console are about to be handed to the team, and the API has no written rules. `develop` holds one operation, `GET /api/me`, from AURO-71. The first lists, filters and pages exist only in plans: AURO-64's demo console (auro#52) and AURO-73's approved models (auro#81), both open and unreviewed. They already disagree with each other and with `develop`:

- **Two error models.** AURO-71's `Problem` uses `@statusCode`. That copies all seven codes onto every operation, drops `status` from the body's OpenAPI schema while the JSON Schema still requires it, and makes `writeProblem` add `status` back by hand. AURO-64 drafts a second `Problem` without 503.
- **Not every error is a Problem.** On `develop`, a signed-in request to an unknown `/api/` path gets the generated mux's plain-text 404, and a wrong method gets a plain-text 405.
- **Nothing checks parameters against the contract.** oapi-codegen binds types but not ranges or enum values, so AURO-64 plans to clamp an oversized `limit` in its handler, and to check enum values by hand.
- **Lists differ.** AURO-64 returns a page from two lists and a bare array from the third.
- **Shared types have no owner.** `DataClass` is in both AURO-64 and AURO-73, so AURO-73 proposes a `vocab.tsp` that "whichever change lands first adds". The "contracts land on `develop` first" rule keeps being waived because no ticket owns these pieces.
- **No request ID, no version,** and `Cache-Control: no-store` on `/api/me` only.

Who has it: everyone about to write an operation, a list screen or an API client, starting with Kishon on AURO-64 and AURO-73. Why now: coding agents copy whatever exists, and the next three operations are being planned this week. A rule set after they merge means rewriting them.

This change records the rules in ADR-030, adds the shared contract pieces, moves AURO-71's code onto them, and adds a check to `make check`. `/api/v1/me` becomes the worked example.

Tier T2: it changes the contract and the request path of every API call.

## Non-goals

- **No new operation.** Lists, filters and the first page arrive with AURO-64.
- **Machine auth** for Connect, the CLI and the Teams bot. It is still a second path the `/api/` chain will need.
- **Idempotency keys.** ADR-030 fixes the rule. Jobs implement it with their first create.
- **`/auth/*` and `/healthz`.** They aren't API operations, and they keep their paths, bodies and headers.
- **Sessions and roles.** Who gets a 401 or 403 doesn't change. Only the path and the body do.
- **The Python services.** None of them calls the API yet. Their models regenerate.
- **A request ID on routes outside `/api/`.**

## Blast radius

| Kind | Touched |
|---|---|
| Contract | New `api/typespec/vocab.tsp`, `common.tsp` and `http.tsp`. `main.tsp`: `@route("/api/v1")` on `Auro`, its `Problem` removed, `getMe` at `me` returning `Me \| ProblemResponse`. `tspconfig.yaml` gains the `@typespec/http` linter. Regenerates `api/openapi/`, `api/jsonschema/`, `internal/api/generated/`, `console/src/shared/api/` and the Python models |
| Modules | `internal/api`: `server.go`, `middleware.go`, new `validate.go`, `problem.go` and `contract_test.go`, and the existing tests. New `internal/page`. No exported signature changes, so `cmd/registry` doesn't change. Console: new `shared/services/api-error.ts`, `query-client.ts`, `orval.config.ts`, the MSW and Playwright stubs, the two Section tests that import the mocks, three comments |
| Endpoints | `GET /api/me` becomes `GET /api/v1/me`. Every `/api/` response gains `X-Request-Id`, `Cache-Control: no-store` and `Referrer-Policy: no-referrer`. Every `/api/` error becomes `application/problem+json` with a `type`. Unknown paths and wrong methods become Problems. `HEAD` on an API path becomes 405 |
| Tables | None |
| Jobs | None |
| Config | None. DAE needs nothing new |
| Dependencies | One new module, `github.com/oapi-codegen/runtime`, oapi-codegen's own runtime. The `uuid` scalar makes the generated code import it. kin-openapi and `google/uuid` are already direct |
| Logs | New `api.request` line per API request. `api.failed` and `api.session_failed` gain `request_id` |
| Docs | ADR-030 and its row in the index. New `api/CLAUDE.md`. `internal/CLAUDE.md`, `console/CLAUDE.md`, `docs/REVIEWING.md`, `cmd/registry/README.md`, `console/README.md`. `.github/CODEOWNERS` gains `/api/` and `/internal/api/` |
| Specs | `console-login`: six requirements move to `/api/v1/me` and the Problem body. New `api-conventions` |

## Other plans in flight

- **AURO-64**, Kishon's demo console (auro#52, unreviewed). Its contract needs a `-Plan` amendment after this lands:
  - It drops its own `Problem`, `uuid`, page models, `cursor` and `limit`, and enums, and imports this change's. `DecisionResult` becomes `Result`.
  - Its routes become relative, such as `@route("decisions")`. Its lists use `Page<T>` and `...PageParams`, and every operation returns `| ProblemResponse`.
  - "limit above 200 is clamped" becomes a 400. `GET /evidence-packs` becomes a page.
  - Its operations are methods on the one `Server` inside `NewHandler`, so its own `Handler()` and log line go. Its locked tests move from `api.NewServer` with a stub `Caller` to `api.NewHandler` with `authtest` sessions, as this change's do.
  - Its bare ids, such as `approvalId` and `applyId`, are allowed: ADR-030 asks for a ref object only for a reference the console shows by name.
  - Its cursor uses `internal/page`, and its console lists use the generated infinite hooks and `problemOf`.

  Both changes edit `internal/api`, `main.tsp` and `api/jsonschema/`. This one lands first.
- **AURO-73**, Kishon's approved models (auro#81, unreviewed). It imports `vocab.tsp` from `develop` instead of adding it. Its `models.tsp` is a file contract and stays snake_case, and the conventions check doesn't visit it. Both edit `main.tsp`'s imports and regenerate `api/jsonschema/`.
- **AURO-25** (`McpRoutes`) and **AURO-5** (`LocalStack`) don't touch `api/` or `internal/api`.
- **AURO-71** is on `develop` and archived. Its locked suite names `/api/me`. ADR-008 means it doesn't run again and can't be edited, so about a dozen of its subtests, across five files, describe the old path from now on. This change's own suite locks the new path, and ADR-030's consequences record it.

The shared contract lands on `develop` first, under this ticket, as CLAUDE.md asks.
