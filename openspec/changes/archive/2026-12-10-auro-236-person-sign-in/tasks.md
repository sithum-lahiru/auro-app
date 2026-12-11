# Tasks: AURO-236 console sign-in admits only a person

Direct commits on `AURO-236/kishon/PersonSignIn`, then the final PR into `develop`. One group, well under 600 changed lines. Kishon builds it, and the tech lead approves the final PR.

## 0. Before code

- [x] 0.1 `/tests-from-plan`, run by the plan's reviewer once the plan merges into the feature branch. Done when `scripts/check-locked-tests.sh auro-236-person-sign-in` passes on the feature branch
- [x] 0.2 Comment on AURO-211 that both changes add refusal reasons to `internal/auth/auth.go`, and that whoever lands on `develop` second keeps all of them. Claude drafts the text, and Kishon posts it. Done when it's linked from the plan PR

## 1. Refuse a non-person

- [x] 1.1 `TouchIdentity` returns `p.type`, as design.md's Interfaces show, then `make generate`. Check: sqlc accepts it, and `TouchIdentityRow` has `Type`
- [x] 1.2 `registry.ErrNotAPerson`, and `EnsurePrincipal` returns it after the retired check. Check: the unit test "the registry's error", and `TestEnsurePrincipal`'s existing cases unchanged
- [x] 1.3 `auth.ErrNotAPerson` and `ReasonNotAPerson`. `Postgres.SignIn` and `Complete` map them, and `authtest.Store` gains `NotAPerson`. Check: a unit test of `Complete` with the fake store, and `postgres_test.go`'s retired case unchanged
- [x] 1.4 Check: `make check` is green, and the locked suites for AURO-71, AURO-134 and this change pass

## 2. Close

- [x] 2.1 The locked tests pass on CI
- [x] 2.2 `/self-review`. Done when its findings are fixed or logged in `deviations.md`
- [ ] 2.3 The final PR into `develop` archives the change, with the delta synced into `openspec/specs/`. It merges after #561, which brings ADR-035 to `develop`. Done when the tech lead has squash-merged it
