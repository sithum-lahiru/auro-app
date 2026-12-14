# Tasks: AURO-208 the console API contract for Rules, and Agents and MCP servers

One group of about 250 changed lines, not counting generated files, in one sub PR from `AURO-208/kishon/ConsoleContract-Api` into `AURO-208/kishon/ConsoleContract`, because the plan's files and the archive would take a final PR with no sub PRs over 600 lines (design.md, decision 7). Then the final PR into `develop`, merged by Fri 18 Dec.

## 0. Before code

- [x] 0.1 `/tests-from-plan`, run by Thahsan once the plan merges into the feature branch. Done when `scripts/check-locked-tests.sh auro-208-console-contract` passes on the feature branch
- [x] 0.2 Nabeel's or Thahsan's decision 3, asked of Thahsan on the final PR. If it says no to "Found, not registered", amend the plan to remove the "Agents filtered by source" requirement and the `source` parameter, and Thahsan retires the "source filter" test file and its line in `tests.lock`, using the steps at the end of `/tests-from-plan`. The mock-up tags the section 2027. Done when the answer is in `deviations.md`, or the amendment has merged
- [x] 0.3 Comment on AURO-16, AURO-165 and AURO-209 that the operations are as design.md's Interfaces, with mocks once this merges, and on AURO-165 that it serves the rules operations too (design.md, decision 1). Done when each comment is linked from the plan PR

## 1. The contract (sub PR `AURO-208/kishon/ConsoleContract-Api`)

- [x] 1.1 `api/typespec/console.tsp` exactly as design.md's Interfaces, then `make generate`. Verify that:
  - the nine files the spec names are in `api/jsonschema/`
  - `generated.StrictServerInterface` has `RulesList`, `RulesGet`, `AgentsList` and `McpServersList`
  - the Orval client and its mocks have the four operations
- [x] 1.2 `internal/api/unbuilt.go`, with the four methods answering 503 `unavailable`, and four entries in `roles.go` for `readers` (design.md, `internal/api`). Verify with a unit test for "the readers before the operations are served", and with `TestEveryOperationHasARole`
- [x] 1.3 `make check` is green, including `internal/api/contract_test.go` and the console's typecheck. The locked suite passes with `go test -tags acceptance ./tests/acceptance/auro-208-console-contract/...`

## 2. Close

- [x] 2.1 The locked tests pass on CI
- [x] 2.2 `/self-review`. Done when its findings are fixed or logged in `deviations.md`
- [ ] 2.3 The final PR into `develop` archives the change, with the `console-api` delta synced into `openspec/specs/`. Done when Thahsan has squash-merged it by Fri 18 Dec
