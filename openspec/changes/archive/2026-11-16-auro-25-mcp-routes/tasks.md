# Tasks: AURO-25 MCP tool access through the gateway

Four code groups, and a few lines in group 5 if this change lands last, each under 600 changed lines excluding generated files, as stacked sub PRs into `AURO-25/kishon/McpRoutes`, after the steps in group 0.

## 0. Before code

- [x] `Preview` and `policytest.Fake.Preview` in AURO-89's contract, as its decision 8 (ADR-031)
- [x] AURO-89's `internal/policy` is on `develop`, and merged into `AURO-25/kishon/McpRoutes`
- [x] `/tests-from-plan`, run by the plan's reviewer once #145 merged. The locks are in `tests.lock`
- [x] The 13 November amendment's two scenarios aren't locked, the reviewer decided on 13 November. They test one condition in `Filter`, the unit tests stay in `make check` after the final PR and locked tests don't, and AURO-114's locked scenario "the intake agent" (#239) checks the same thing through the real stack

## 1. Contract

- [x] Validate the config design.md first gave against v1.7.0's schema, with the result on the PR
- [x] Send a `tools/call` with `x-auro-approval-token` through v1.7.0, with the header strip the MCP route's ticket would use on other methods, and show whether the processor still reads it, and whether `auro_obo_issuer` and `auro_obo_subject` arrive as two empty strings or are dropped, with the result on the PR. A dropped value is a stop and amend
- [x] `third_party/agentgateway/ext_mcp.proto` verbatim at the pinned release, its `README.md` with the release, commit and sha256, `buf.yaml` with no lint rules, and `buf.gen.yaml` with the managed `go_package` override and `clean: false`
- [x] `make/contracts.mk`: `generate-proto` runs both templates, then `make generate`, and `authorizerpb` is still there
- [x] `.github/workflows/ci.yml`: `third_party/**` in the `generated` filter
- [x] `third_party/` in ADR-002's tree and the repo map in `CLAUDE.md`
- [x] `make check` is green

## 2. `internal/toolaccess`

- [x] `Decider` with `Decide` and `Preview`, `New`, `Filter`, `Check`, building `policy.Request`, with the pending and error rules
- [x] Unit tests for `toolaccess`'s share of the "(unit test)" scenarios, and the 50-tool benchmark

## 3. `internal/extmcp`

- [x] `Register` with its `*slog.Logger`, `CheckResponse` for `tools/list`, `CheckRequest` for `tools/call`, with the actor, person-acted-for (two empty strings for none, and a missing value refuses and logs `extmcp.refused` at WARN), approval token, pending and target rules
- [x] Unit tests through `bufconn` with `policytest.Fake`, so groups 2 and 3 together cover every "(unit test)" scenario but "the generated code is current", which `check-generated` covers, including decoding and a result that keeps unknown fields
- [x] The locked tests under `tests/acceptance/auro-25-mcp-routes/` pass

## 4. Forbidden tools (amended 13 November)

- [x] `Filter` keeps a tool `Preview` denies with `policy.ReasonForbidden`, and its doc comment says so
- [x] Unit tests for "a forbidden tool is listed" and "an unknown tool is hidden", in `toolaccess` and through `extmcp`. Groups 2 and 3 are already merged, and don't cover these two
- [x] `toolaccess`'s "every other deny hidden" test goes through every deny code in `policy.go`

## 5. Close

- [x] Check `develop` for AURO-18 and AURO-107. If both are there, register `extmcp` in `cmd/authorizer` on AURO-18's gRPC server, with the binary's logger, with one `Decider` holding `Service.Decide` and `Previewer.Preview`, and walk "agent sees only permitted tools" if the MCP route is there too. If either is missing, say so on the final PR, because the last of them registers it. Checked on 16 November: AURO-18 is on `develop` (#271) and AURO-107 isn't, so `extmcp` isn't registered here, and AURO-107 registers it and walks the criterion. Said so on the final PR
- [x] `/self-review`, then the final PR into `develop`, which archives this change
