# Tasks: AURO-89 the Authorizer's decision contract

Foundations first. Five groups of under 600 changed lines each, excluding generated files, as stacked sub PRs into `AURO-89/mthahzan/Decision-Contract`.

ADR-031 and its index row, and the three `docs/data-model.md` lines, ride in the plan PR.

The gate before group 1 is the locked tests from `specs/`, written with `/tests-from-plan` by the plan's reviewer. They build on the plan-only feature branch, and can't pass until group 4.

## 0. The notes to Kishon

- [x] With Thahsan's go-ahead, comment the AURO-73 note from `proposal.md`'s "Clashes" on auro#81, now, because its review waits on it
- [x] With Thahsan's go-ahead, comment the AURO-25 note on auro#92: its `Decider` builds on this contract, and decision 8 answers its `Preview` ask, which Thahsan took over

## 1. The wire contract (`-Proto`, about 230 lines)

- [x] `proto/auro/authorizer/v1/authorizer.proto` as design.md; `proto/auro/hook/` removed
- [x] `proto/buf.yaml`'s `ignore_only` entry for `FILE_NO_DELETE` on `auro/hook/v1/hook.proto`, as design.md
- [x] `make generate`, then `go mod tidy`, which makes `google.golang.org/grpc` direct unless AURO-25 already has
- [x] The "hook" wording in `proto/buf.yaml`, `proto/buf.gen.yaml`, `make/contracts.mk`, `README.md` and `CLAUDE.md`, and the first line of `proto/CLAUDE.md`; `cmd/authorizer/README.md` names `auro.authorizer.v1`
- [x] `make check` is green

## 2. The Go contract (`-Policy`, about 570 lines)

- [x] `internal/policy`: the vocabulary types and constants, `Principal`, `Resource`, `Tool`, `Label`, `Token`, `Request`, `ErrInvalid`, `Validate`, `Decision`, `Match`, the reason codes and `ApplyChannel`
- [x] Unit tests: the spec's `Validate`, `Token` and constants scenarios, both tables row by row, and the `Validate` benchmark
- [x] `make check` is green

## 3. The fake (`-Fake`, about 150 lines)

- [x] `internal/policy/policytest`: `Fake`; `.golangci.yml`'s `fakes-in-tests-only` rule names it
- [x] Unit tests: the spec's `Fake` scenarios, and the Go constants against `authorizerpb`'s enum maps
- [x] `make check` is green

## 4. The schema and the cases (`-Schema`, about 350 lines)

- [x] `packs/auro.cedarschema` as design.md; `packs/packs.go` embedding it; `packs/README.md` with the conventions table, the loader's refusals, and the scene 3 route example
- [x] `make/go.mk`'s `GO_DIRS` gains `packs`; `internal/CLAUDE.md`'s first line names `packs/`
- [x] `go get github.com/cedar-policy/cedar-go@v1.9.0`; `packs/packs_test.go` with the spec's Cedar scenarios, using the calls design.md names
- [x] `api/typespec/policy-cases.tsp` in the `@jsonSchema` namespace `AuroFiles`, and its import in `main.tsp`, then `make generate`; `openapi.yaml` and the generated API types don't change
- [x] `demo/northwind/cases.yaml` with design.md's eight cases
- [x] The locked tests under `tests/acceptance/auro-89-decision-contract/` pass

## 5. Preview (`-Preview`, about 250 lines)

- [x] `internal/policy`: `Preview` in the package doc beside `Decide`, as design.md's decision 8 has it; `Request.ValidatePreview`
- [x] `internal/policy/policytest`: `Fake.Preview`, `Previews` and `Fail`, which replaces `Err`, and its deviation entry
- [x] A comment above scene 4's case in `demo/northwind/cases.yaml`, as design.md's "Scene 4 through MCP" says
- [x] Unit tests: the spec's `ValidatePreview` and `Fake` scenarios
- [x] `make check` is green

## 6. Close

- [x] Merge `develop`, then `/self-review`
- [x] The final PR into `develop` archives this change
