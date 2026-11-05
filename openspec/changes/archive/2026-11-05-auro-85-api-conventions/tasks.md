# Tasks: AURO-85 API conventions

Foundations first. Each group stays under 600 changed lines, excluding generated files, so it can be one sub PR into `AURO-85/mthahzan/API-Conventions`. A group that runs over splits into two sub PRs in the same order, logged as a Low deviation.

The gate before group 1 is the locked tests from `specs/`, written with `/tests-from-plan` by the plan's reviewer. They compile against `develop` as it is, and can't pass until group 3.

ADR-030 and its index row ride in the plan PR.

## 1. The contract (`-Contract`)

- [x] `api/typespec/vocab.tsp`, `common.tsp` and `http.tsp`; `main.tsp` as design.md's diff; the linter in `tspconfig.yaml`
- [x] `make generate`, then `go get github.com/oapi-codegen/runtime`, which the generated code now imports, and `go mod tidy`
- [x] The least Go that keeps `develop` green on the new types: `writeProblem` encodes `generated.Problem` as `application/problem+json` with a `type`; the mux's `/api/me` becomes `/api/v1/me`; the existing `internal/api` tests use the new path
- [x] Console: `orval.config.ts` as design.md's diff; the `index.msw` imports in `features/session/sections/AccessSection.test.tsx` and `CurrentUserSection.test.tsx` move to `shared/api/mocks`; `shared/services/api-error.ts` with its Vitest; `query-client.ts` imports `statusOf`; the MSW handler in `query-client.test.tsx`, the route in `e2e/smoke.spec.ts`, and the comments in `NoRole.tsx`, `__root.tsx` and `playwright.config.ts` move to `/api/v1/me`
- [x] Docs: new `api/CLAUDE.md` with ADR-030's rules for agents; `docs/REVIEWING.md`'s contract section; `/api/` and `/internal/api/` in `.github/CODEOWNERS`; `/api/v1/me` in `cmd/registry/README.md`, `console/README.md` and `console/CLAUDE.md`'s state table

## 2. The conventions check (`-ContractCheck`)

- [x] `internal/api/contract_test.go`: walk `generated.GetSpec()` from `paths`, one function per rule in the `api-conventions` spec
- [x] A table test per rule, on a contract written in the test, that fails for the reason named
- [x] The committed contract passes, and a schema no operation reaches is ignored

## 3. Handlers (`-Handlers`)

- [x] `validate.go`: `validate` with the `legacy` router, `ValidateRequest` with `ExcludeRequestBody` and the no-op authentication function, the uuid format with its fixed error, the method probe, and titles and details that never hold a value; the five scenarios as unit tests
- [x] `problem.go`: `writeProblem`, `problem` and the eight types; every writer passes its type
- [x] `apiRequest`: `X-Request-Id`, `Cache-Control`, `Referrer-Policy`, the `api.request` line, the principal holder that `requireSession` fills; `request_id` on `api.failed`, and on `api.session_failed` for `/api/` requests; `noStore` goes
- [x] `NewHandler`, with its signature unchanged: `validate` inside `apiHandler`, a panic if the embedded contract doesn't load, and `apiRequest` in front of both API patterns; a unit test that the contract loads
- [x] `internal/CLAUDE.md` and `console/CLAUDE.md`: one rule each pointing at ADR-030; the console's state table says filters and sort, not page; the console's lists use the generated infinite hooks
- [x] Unit tests; the locked tests pass

## 4. Cursors (`-Cursor`)

- [x] `internal/page`: `Cursor`, `String`, `Parse`, `ErrInvalid`, with the round trip and refusal tests

## 5. Close

- [x] Merge `develop`, then `/self-review`
- [x] The walkthrough: `make e2e`, `make e2e-sign-in` on 8080 and 5173, and the five errors by curl with their `api.request` lines, noted on the final PR
- [ ] Comment the adoption deltas on auro#52 (AURO-64) and auro#81 (AURO-73), as proposal.md lists them
- [x] The final PR into `develop` archives this change, and updates the `/api/me` in `openspec/specs/console-login/spec.md`'s purpose line, which a delta can't reach
