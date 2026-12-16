# Tasks: AURO-16 serve the agents and MCP servers

Two sub PRs into `AURO-16/kishon/RegistryApi`, foundations first (design.md, decision 4). Then the final PR into `develop`, early in Sprint 3, so AURO-209's final PR can follow.

## 0. Before code

- [x] 0.1 `/tests-from-plan`, run by Thahsan as soon as the plan merges into the feature branch. Done when `scripts/check-locked-tests.sh auro-16-registry-api` passes on the feature branch
- [x] 0.2 Ask Thahsan and Randunu, at the 16 Dec call, where agents are registered and who opens the registration fields' ticket (design.md, "I'm not sure about"). If the answer puts the fields in AURO-16, amend this plan by plan PR. Done when the answer is in `deviations.md`, or the amendment has merged
- [x] 0.3 Agreed on plan review: whoever merges second of AURO-16 and AURO-165 rebases `unbuilt.go` and the `console-api` delta, and whoever removes the last stub deletes `unbuilt.go` (design.md, Risks)

## 1. The cursor and the readers (sub PR `AURO-16/kishon/RegistryApi-Reader`)

- [x] 1.1 `internal/page/keyid.go`, `KeyIDCursor` and `ParseKeyID`, as design.md's Interfaces. Verify with unit tests for the "Key-and-id cursors" scenarios
- [x] 1.2 `ListAgents` and `ListMcpServers` in `internal/registry/queries.sql`, then `make generate`
- [x] 1.3 `Reader.Agents` and `Reader.McpServers` in `internal/registry/reader.go`, with tests in `internal/registry` against testcontainers Postgres as `auro_registry`, through `dbtest.PoolAs`
- [x] 1.4 `make check` is green

## 2. The handlers (sub PR `AURO-16/kishon/RegistryApi-Handlers`)

- [x] 2.1 `keyIDPageArgs` in `internal/api/paging.go`, and `AgentsList` and `McpServersList` in `internal/api/agents.go`
- [x] 2.2 Remove the two stubs from `internal/api/unbuilt.go` and name only AURO-165 in its comment. Update the unit test for "the readers before the operations are served" to the rules alone
- [x] 2.3 `make check` is green, and the locked suite passes with `go test -tags acceptance ./tests/acceptance/auro-16-registry-api/...`

## 3. Close

- [x] 3.1 The locked tests pass on CI
- [x] 3.2 `/self-review`. Done when its findings are fixed or logged in `deviations.md`
- [ ] 3.3 The final PR into `develop` archives the change, with the `console-api` delta synced into `openspec/specs/`. Done when it's squash-merged
- [ ] 3.4 Tell AURO-209 the operations are on `develop`, so its walkthrough (AURO-209 task 5.1) can run
