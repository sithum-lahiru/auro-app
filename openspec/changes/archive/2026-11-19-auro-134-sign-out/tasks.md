# Tasks: AURO-134 sign-out that ends the identity provider session

Foundations first. The whole change is about 400 changed lines with tests, so it's committed directly on `AURO-134/kishon/SignOut`, with one final PR into `develop` and no sub PRs. If it passes 600 lines, groups 1 and 2 become sub PRs, which needs no amendment (ADR-007).

## 0. Before code

- [x] 0.1 `/tests-from-plan`, run by the tech lead once the plan merges. Done when `scripts/check-locked-tests.sh auro-134-sign-out` passes on the feature branch
- [ ] 0.2 Comment the step 14 change on AURO-123's ticket, since its step 15 rewrite sits next to it. Done when the comment is linked from the plan PR
- [ ] 0.3 Set AURO-140 and AURO-141's parent to AURO-134 in Plane, and AURO-134's tier to T2

## 1. The session keeps its hints (about 300 lines)

- [x] 1.1 The migration in design.md's "Data changes", named after everything on `develop`. Verify `make db-reset`, then `make db-migrate` down one and up again
- [x] 1.2 `internal/identity`: `issuerConfig.IDTokenHint`, `claimNames.LogoutHint`, `Claims.LogoutHint`, `LogoutHints`, `Issuer.LogoutHints`, and `EndSessionURL`'s new parameter, with unit tests
- [x] 1.3 `internal/auth`: `queries.sql`, then `make generate`, then `NewSession.Hints`, `Store.Delete`, `Issuer.LogoutHints`, `Complete`, `End` and `Ended`, `Postgres`, and `authtest`'s fake store and fake issuer (`EndSessionURL`, `LogoutHints`), with unit tests
- [x] 1.4 `internal/api`: `auth.signed_out` logs `id_token_hint` and `logout_hint` from `Ended`, with a unit test
- [x] 1.5 `make check` is green, and `go test -tags acceptance ./tests/acceptance/auro-134-sign-out/...` passes. AURO-71's "what is stored" subtest is superseded and expected to fail (design.md, Test strategy)

## 2. Config, docs and the walkthrough (about 100 lines)

- [x] 2.1 `issuers.yaml` sets `id_token_hint: true` for Keycloak, and `issuers.entra.yaml` and `issuers.example.yaml` name `logout_hint: login_hint` for Entra, with a comment on the optional claim. `issuers.example.yaml`'s Keycloak entry sets `id_token_hint: true`, and its header gains lines for `id_token_hint` and `claims.logout_hint`
- [ ] 2.2 `deploy/entra/README.md`: the console app's token configuration gains the `login_hint` optional claim on ID tokens. Kishon has an Application Administrator in the demo tenant add it on UAT by Mon 23 Nov
- [x] 2.3 `docs/data-model.md`'s `auth` section: the two columns, and the line about IdP tokens
- [x] 2.4 `demo/northwind/WALKTHROUGH.md` step 14: Entra shows no account picker, and signing in next as Jordan Blake doesn't land as Maya Chen
- [x] 2.5 `console/e2e/sign-in.spec.ts`'s "signing out" test: drop the `#kc-logout` click and its comment, and expect Keycloak's sign-in page straight after Sign out. Done when `make e2e` passes
- [x] 2.6 Local walkthrough on Keycloak: the "signing out" scenario on ports 8080 and 5173, and the 6-minute one by hand on port 8080. Done when the results are in the final PR
- [ ] 2.7 UAT walkthrough on Entra, after the optional claim is added, with step 14 rehearsed on the demo laptop itself. Done when the result is in the final PR, or the difference is in `deviations.md`
- [x] 2.8 `docs/adrs/` ADR-015's Sign-in: one sentence recording decision 4's exception, naming the `id_token_hint` issuer setting and pointing at AURO-134
