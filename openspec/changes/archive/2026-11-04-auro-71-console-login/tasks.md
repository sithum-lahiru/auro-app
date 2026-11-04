# Tasks: AURO-71 console sign-in

Foundations first. Each group stays under 600 changed lines, excluding generated files, so it can be one sub PR into `AURO-71/mthahzan/ConsoleLogin`. A group that runs over splits into two sub PRs in the same order, logged as a Low deviation.

ADR-028 is on `develop` before group 1. The gate before group 1 is the locked tests from `specs/`, written with `/tests-from-plan`, which Thahsan runs for this change (see `deviations.md`); nobody edits them afterwards. They compile against `develop` as it is, and can't pass until group 7.

AURO-67 is on `develop`, so no group waits for another ticket. Sign-in on DAE waits for AURO-2's Keycloak fix. AURO-64's group 3 waits for group 7 here.

## 1. Local setup and the contract (`-Local`)

- [x] Both realm files: a `roles` mapper on `auro-registry` into the ID token; exact redirect and post-logout URIs; empty `webOrigins`
- [x] Compose: `KC_HOSTNAME` from `KEYCLOAK_PUBLIC_URL`
- [x] `deploy/.env.example`: `AURO_PUBLIC_URL`, `AURO_ISSUERS_FILE`, `KEYCLOAK_PUBLIC_URL`
- [x] Vite: proxy `/api` and `/auth/` in the object form, with `changeOrigin: false`
- [x] READMEs: `127.0.0.1` everywhere, not `localhost`
- [x] `main.tsp`: `Role`, `Me`, `Problem` with 503, `getMe`; `override.fetch.forceSuccessResponse` in Orval; `make generate`
- [x] Sign in by hand against the imported realm and read the ID token, to confirm `roles` arrives as the design says. If it doesn't, stop and amend

## 2. Identity (`-Identity`)

- [x] `go.mod`: `go-oidc` and `x/oauth2`; `go.yaml.in/yaml/v3` becomes direct
- [x] `internal/identity`: strict parsing, then the env check and `${NAME}` in `url`; plain `http://` only on loopback; `credential: secret`
- [x] Claim mapping per issuer, `Claims` with `HasName` and `HasGroups`, the role allow-list
- [x] Lazy discovery and a 5 s deadline on every issuer call; `AuthCodeURL`, `Exchange`, `Verify` pinning RS256 and comparing the nonce, `EndSessionURL`
- [x] `config/identity/issuers.yaml` and `issuers.example.yaml`
- [x] Table tests with Keycloak, Authentik and Entra fixtures, all fictional, and the example file's parse

## 3. The auth domain (`-Auth`)

- [x] `go.mod`: `github.com/google/uuid` becomes direct, for `Session.PrincipalID`
- [x] `internal/auth`: `Service.Begin`, `Complete`, `Resolve` with `ErrNoSession`, `End`, on plain values
- [x] `SafeReturnTo`, the 2,048-byte cap, and its table of crafted values
- [x] The `Store` and `Issuer` interfaces, with fakes in `internal/auth/authtest`
- [x] Cookie values and the state's format; session rules: 8 h absolute, 1 h idle, `last_seen_at` throttled to once a minute

## 4. Routes (`-Routes`)

- [x] `internal/api.NewHandler`: the mux, registering `/` rather than `GET /`, and `/api/me` apart from `/api/`
- [x] `auth_routes.go`: the three `/auth/*` routes, cookies, the one failure page, `no-store`, `Referrer-Policy`, the framing headers on the failure page, the logout fallback; the three `slog` events, with each reason exactly as design.md's table
- [x] `middleware.go`: `RequireSession` with 401 or, on a database error, 503; `RequireAnyRole`; `RedirectWithoutSession`; `http.CrossOriginProtection`; `Caller` and `SessionCaller`
- [x] `me.go` and `server.go` on the strict server; every `Problem` body the middleware writes carries `status` and `title`
- [x] `internal/console`: a gate for the shell branch, the framing headers on the shell, 404 for a missing asset, 405 for a non-GET; its caller in `cmd/registry`, with an open gate
- [x] Handler tests with `authtest`

## 5. Console (`-Console`)

- [x] `shared/services/sign-in.ts` and `shared/hooks/use-me-query.ts`
- [x] `app.tsx`: `queryClient` before the router and in its context, no retries on 4xx, `QueryCache.onError` for a 401
- [x] `__root.tsx`: `beforeLoad` ensures `me`
- [x] `features/session/`: frame Container, current-user Section, View with name, roles and a sign-out form POST
- [x] The denied state for no roles; "session ended" for a 401 on a mutation
- [x] Vitest with MSW; stub `/api/me` in `e2e/smoke.spec.ts`

## 6. The Postgres store (`-Store`)

- [x] Merge `develop` into the feature branch before cutting this group's branch, so its commits don't count toward this sub PR's 600 lines
- [x] `sqlc` as a `go tool`, `sqlc.yaml`, and `generate-sql` under `make generate`, unless AURO-64 has landed them
- [x] The new query paths in `check-generated`, `.gitattributes`, `lefthook.yml`, `.golangci.yml`, the edit guard, CI's `generated` filter and `scripts/check-pr-size.sh`
- [x] CI's `generated` filter also on sqlc's inputs, `sqlc.yaml`, the query `.sql` files and `internal/db/migrations/**`, so stale query code can't pass
- [x] `internal/registry`: queries, `EnsurePrincipal` with the advisory lock and `uuid.NewV7`, `ReplaceObservedGroups` inserting one row per distinct group
- [x] `internal/auth`: queries and the Postgres store, the session join, expired-session cleanup
- [x] `dbtest` tests through `auro_registry`, including the two-tabs race, seeded rows surviving a sign-in, and two values mapping to one group

## 7. Wiring (`-Wire`)

- [x] `cmd/registry`: when serving, read the env, fail closed, refuse a non-loopback `http://` public URL, open the pool, build the service, and serve `api.NewHandler`; `-version`, `-migrate` and `-healthcheck` unchanged
- [x] `make run-registry`, loading `.env`
- [x] DAE: the `registry` env in `coolify.yaml`, `DATABASE_URL` in `coolify.env.example`, the issuer file and `AURO_ISSUERS_FILE` in the Dockerfile, and the registry login, the realm steps and the post-deploy check's 302 for `/` in `docs/DEPLOYMENT.md`
- [x] Playwright: `e2e/sign-in.spec.ts`, run once per origin, 8080 and 5173, with `AURO_PUBLIC_URL` to match
- [x] READMEs: `cmd/registry`, `console`, `config/keycloak`, the root getting-started
- [x] Locked tests pass; the walkthrough scenarios pass on one laptop

## 8. Close

- [x] Sign in against Type B's Authentik with a second issuer block, as a test account made for it, noted on the final PR
- [x] Merge `develop`, then `/self-review`
- [x] Final PR into `develop` archives this change
- [ ] Before DAE's next deploy: its values and the two by-hand steps; then a sign-in on DAE once Keycloak answers there
