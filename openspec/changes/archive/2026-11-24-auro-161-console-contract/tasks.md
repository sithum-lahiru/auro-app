# Tasks: AURO-161 the console API contract

One group of about 300 changed lines, not counting generated files, committed directly on `AURO-161/mthahzan/ConsoleContract` (design.md, decision 8). Then the final PR into `develop`, merged by Wed 25 Nov, midday.

## 0. Before code

- [x] 0.1 The reviewer is Thahsan, who also locks the tests, under an ADR-008 exception for AURO-161 that he decided on 24 Nov. That line goes to `develop` in its own PR, as #278 did for AURO-28. Done when it has merged and `proposal.md` links it. Merged as #408 on 24 Nov
- [x] 0.2 `/tests-from-plan`, run by Thahsan once the plan merges into the feature branch. Done when `scripts/check-locked-tests.sh auro-161-console-contract` passes on the feature branch. Locked as 3a92ba7a on 24 Nov: 9 files
- [x] 0.3 With Thahsan's go-ahead, comment on AURO-162 with design.md's decision 1 list, and the seed's missing `last_apply_id` (Risks). Name AURO-158's rewrite of `seed.sql`, AURO-123's stop-and-amend on it, and that UAT needs a reset to show the fix. Comment on AURO-39, AURO-40 and AURO-42 that the operations are as design.md's Interfaces, with mocks from Wed. Done when each comment is linked from the plan PR. Thahsan posted all four on Plane on 24 Nov, from Claude's drafts, and #409's description links each ticket
- [x] 0.4 By Wed morning, Thahsan says whether AURO-164 is green-lit. If it is, amend this plan with its fields on `Deployment` before 1.1. Done when the answer is in `deviations.md` or the amendment has merged. Not green-lit, recorded in `deviations.md` on 24 Nov

## 1. The contract

- [x] 1.1 `api/typespec/console.tsp` exactly as design.md's Interfaces, then `make generate`. On this Mac, run `generate-api`, `generate-go` and `generate-console` directly. `generate-python`'s `uv run` hangs here, so run it in a throwaway `python:3.13-slim` container, and check that CI's `generated` job agrees. Verify that the twelve files the spec names are in `api/jsonschema/`, that `generated.StrictServerInterface` has `PoliciesList`, `PoliciesGet`, `GetSummary` and `GetDeployment`, and that the Orval client and its mocks have the four operations and `statuses`. Generated on 24 Nov; `generate-python` ran in the container. The 12 files and the four methods are there, and Orval's client, models and mocks have the new operations and `statuses`. CI's `generated` job still has to agree
- [x] 1.2 `internal/api/unbuilt.go`, with the four methods answering 503 `unavailable`, and four closed entries in `roles.go` (design.md, `internal/api`). Verify with unit tests for "closed until served" and "unbuilt handlers", and with `TestEveryOperationHasARole`. Done; `TestAURO161BeforeAURO162` covers both scenarios, and `TestEveryOperationHasARole` passes
- [x] 1.3 `ApprovalsList` answers 503 `unavailable` when `statuses` is sent. Verify with a unit test for "statuses before AURO-162", and confirm the existing inbox tests still pass. Done; `TestAURO161BeforeAURO162` covers it, and the existing inbox tests pass
- [x] 1.4 `api/CLAUDE.md` gets ADR-033's three rules. "A list is a page" notes the summary as the one operation that counts the rows of a collection or a time range, and that a count of a bounded relation on one item is an ordinary field. "Filters" says how to name a plural filter beside a singular one, and that the singular then has no contract default. A line notes the singletons, `/me`, `/summary` and `/deployment`. Verify that each rule cites ADR-033. Done; the singletons, the summary's counts and the plural filter each cite ADR-033
- [x] 1.5 `make check` is green, including `internal/api/contract_test.go` and the console's typecheck. The locked suite passes with `go test -tags acceptance ./tests/acceptance/auro-161-console-contract/...`. CI is green on 578be825: `go` (with `contract_test.go`), `console` (with the typecheck), `python` and `generated`. Locally, `check-go`, `check-console` and `check-deploy` passed, and so did the locked suite, 32 of 32

## 2. Close

- [x] 2.1 The locked tests pass on CI. Only the `approvals` check fails, by design, under the ADR-008 exception. CI's `locked-tests` job passed on 578be825. `approvals` fails, naming only #409
- [x] 2.2 `/self-review`. Done when its findings are fixed or logged in `deviations.md`. Run on 24 Nov at 8c2dbb77: no fixes needed, nothing to log
- [ ] 2.3 The final PR into `develop` archives the change, with the `console-api` delta synced into `openspec/specs/`. Done when Thahsan has squash-merged it by Wed 25 Nov, midday
