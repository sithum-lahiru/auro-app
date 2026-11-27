# Tasks: AURO-42 the Policies screen, and Evidence as the mockup

## 0. Before code

- [x] 0.1 AURO-42 lands before AURO-39: Kishon, 27 Nov, 08:35, after the Fri 10:00 cut-off was agreed on #453. The delta is written against `develop`, and AURO-39, landing second, carries Policies in the three sidebar requirements and its sidebar tests
- [x] 0.2 AURO-162's final PR (#449) has merged into `develop`. Check: `git log origin/develop` has its squash commit. Done: `31cb68ee`, 26 Nov
- [x] 0.3 A peer for same-day sub PR reviews, as AURO-162 had (task 0.4 there): Kishon (#459, #460) and Piyal (#463, #464)

## 1. The tiles (sub PR 1a)

- [x] 1.1 `policyOriginLabels` in `features/policies/constants/`, as AURO-39 wrote it in `features/overview/constants/` (design.md, decision 10). Check: the labels match AURO-39's branch, and a note on AURO-39 says it moves them to `shared/` when it lands
- [x] 1.2 `features/policies/services/policy-types.ts`, and `usePolicyCountsQuery` (the summary with no range, the sidebar's key, `select` on `policies`). Check: a hook test that one render with the sidebar sends one summary request
- [x] 1.3 `routes/policies.tsx` with the role guard, `PoliciesScreen` with its header and disabled actions, `PolicyTilesSection` and `PolicyTiles`, and the sidebar's Policies `href`. Check: the "tiles", "no shared rules", "tiles fail", "approver opens Policies", "admin's sidebar" and "disabled item" unit tests pass

## 2. The table (sub PR 1b)

- [x] 2.1 `usePoliciesListQuery` (`status=active&status=not_applied`, Load more), `PolicyListSection`, `PolicyTable`, and the status labels. Check: the "table", "no policies yet" and "more than a page" unit tests pass

## 3. The detail (sub PR 2)

- [x] 3.1 `?policy=` on `routes/policies.tsx`, validated in `beforeLoad` as `routes/decisions.tsx` does. Opening and closing add history entries. Check: route unit tests for a key, none, and values dropped with a `replace`: empty and 129 characters with no request to `/api/v1/policies/`, and `../summary` and `%2E%2E/decisions` with the panel never opened and one summary request
- [x] 3.2 `PolicyDetailSection` with `usePolicyQuery(key)`, and `PolicyDetail` in `DetailPanel` beside the table, with the effect labels. Check: the "opening a policy", "a policy that maps to nothing", "a shared rule", "what a rule leaves out", "applied from Git", "a shared link", "a retired policy through a link" and "closing the panel" unit tests pass

## 4. Evidence, and the browser tests (sub PR 3)

- [x] 4.1 `EvidenceScreen`'s subtitle and disabled Generate privacy pack, and `EvidencePackTable`'s columns Pack, Period, Status and Download. Check: the "columns" unit test passes, and `EvidencePackTable.test.tsx` no longer expects Created
- [x] 4.2 Playwright: direct loads of `/policies`, `/policies?policy=privacy-act-starter`, `/policies?policy=` and `/policies?policy=../summary`, and `smoke.spec.ts`'s live links with Policies. Check: `make e2e` passes

## 5. Close

- [x] 5.1 By hand: the "seeded policies" walkthrough scenario on the local stack, the Evidence download, the screens in light and dark beside the mockup, and a keyboard pass from a row through the panel and back. Check: screenshots and the `psql` comparison on the final PR
- [x] 5.2 `make check` and `make e2e`, then `/self-review`, the fidelity and adversarial agents, and the final PR into `develop`, which archives this change and rewords the `console` spec's Purpose for four screens
- [ ] 5.3 After merge: a note on AURO-165 (Rules) that `PolicyDetail`'s rule list is there to reuse, and AURO-42 to Done
