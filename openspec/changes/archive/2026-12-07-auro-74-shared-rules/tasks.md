# Tasks: AURO-74 Policies as sets of shared rules

Feature branch `AURO-74/sabesan/SharedRules`. Sub PRs stack foundations first, each under 600 changed lines.

## 0. Before code

- [x] 0.1 The decision-log ticket for the policy version, AURO-224 (a column, and the proto if needed), contract first on `develop`. Link it from AURO-74, and mark it as blocking L-001's apply (AURO-44)
- [x] 0.2 Reverse AURO-74's "Depends on: D-004" on Plane, and reassign AURO-74, 144 and 108 to Sabesan
- [x] 0.3 Ask Kasun what L-001 and D-005 need from `repo.Load`, and fold any change in before plan review. Answered 2 Dec: rule fields and one content hash, per-policy pins in `defaults.yaml`, ignore other files, embed the packs and `Load(auro, clients...)`; all folded in
- [x] 0.4 The `PolicyFile` and `DefaultsFile` contracts (design.md, "The policy file contract") under AURO-223: `api/typespec/policy-files.tsp` and `make generate`, one PR into `develop` (#515), merged before `-Loader`
- [x] 0.5 Once the contract is on `develop`, merge `develop` into `AURO-74/sabesan/SharedRules`, so `-Loader` has the generated `PolicyFile.json` and `DefaultsFile.json`
- [x] 0.6 Thahsan writes and locks the acceptance tests (`/tests-from-plan`)
- [x] 0.7 AURO-227: a ticket for `auro policy diff` and its CI job summary, split out in review: it lists every policy a rule change touches, on `repo.Load` and `repo.Hash`

## 1a. The repo loader (`-Loader` and `-Pins`, 608 and 447 lines)

- [x] 1a.1 `internal/policy/repo`: `Load(auro, clients...)` against `PolicyFile.json` and `DefaultsFile.json`, reading only `rules/*.cedar`, `policies/*.yaml` and `defaults.yaml`; its own refusals and warnings; each `Rule`'s `Action`, `Effect`, `Description` and `Hash`; each `Policy`'s `Status` from the pins; `Rules`, `Scopes`
- [x] 1a.2 Tests on fixture repos under `internal/policy/repo/testdata/`, one per refusal

## 1b. Move the packs (`-Move`, about 450 lines, most of it moved text)

- [x] 1b.1 Embed `rules/` and `policies/` in `packs/packs.go`. Move each rule to `packs/rules/<key>.cedar` and `demo/northwind/policy/rules/<key>.cedar`, text unchanged, each rule's comment lines kept above its annotations; write the three `policies/*.yaml` from `seed.sql`, the starter with its scope, and Northwind's `defaults.yaml` pinning both defaults
- [x] 1b.2 Move `packRules`, the seed-copy test and `northwind_test.go`'s paths onto `repo.Load`; update `cases.yaml`'s and `seed.sql`'s comments
- [x] 1b.3 `packs/README.md` for the new layout

## 2. Shared rules and scopes in the snapshot (`-Snapshot`, about 350 lines)

- [x] 2.1 `RulesetRules` adds the version; new `RulesetScopes`; `make generate`
- [x] 2.2 `Source.Scopes`, `RuleRow.Version`; `Build` merges a shared rule, refuses differing text and unknown scope values
- [x] 2.3 Unit tests: dedupe, text-differs, each scope refusal, `RulesetScopes` against Postgres; a `console-api` counts test: a second policy holding `case-files-stay-in-the-agency` makes `rulesShared` 1 and leaves `rulesInUse` unchanged

## 3. Scope on the request path (`-Scope`, about 450 lines)

- [x] 3.1 In-scope policies per side, the cached `PolicySet`s, one `Match` per in-scope policy
- [x] 3.2 `Preview` through the same path
- [x] 3.3 `BenchmarkEvaluate` before and after, warm and cold, on the laptop and in CI, numbers in the PR (the 50 µs stop is checked on CI's number); the snapshot log reports the cache's size
- [x] 3.4 The snapshot log lists each policy's key, version, rule count and scope
- [x] 3.5 `authorizer -cases demo/northwind/cases.yaml` passes unchanged

## 4. Close

- [x] 4.1 A new ADR recording shared rules, scope and per-side matching as one design, with the finance-leads example, superseding ADR-029's "one file per pack" row; ADR-031 gains a cross-reference, since stricter wins doesn't change
- [ ] 4.2 After the deploy to DAE, then UAT: check the snapshot log within the hour (design.md, "Rollout and rollback")
- [x] 4.3 Tell Kasun (L-001), and note on AURO-165 its "used in n policies" source and that `matched` holds one entry per (rule, policy), so it counts distinct rules. Tell him too that apply stops on any error from `Load`, and never writes the empty `Repo` a refusal returns, which would remove every policy
- [x] 4.4 Archive, then the final PR into `develop`
