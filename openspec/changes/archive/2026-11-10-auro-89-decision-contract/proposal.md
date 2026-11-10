Tier: T2

# AURO-89: the Authorizer's decision contract

Plane: AURO-89. Author: Thahsan (`mthahzan`). Sabe (`sabesan`) co-authors the Cedar parts.

## Problem

Every piece of demo work calls the Authorizer, and the Authorizer has no contract. `proto/auro/hook/v1/hook.proto` holds a package name and nothing else, `cmd/authorizer` logs one line and exits, and `internal/policy` doesn't exist. Five callers are waiting, and two have started drafting their own shapes:

| Caller | Ticket | How it calls |
|---|---|---|
| The gateway's `ext_authz` adapter | D-001 (AURO-18), Thahsan | In process, inside the Authorizer |
| MCP tool access through the gateway | AURO-25, Kishon | In process, through `toolaccess.Decider`: `Decide` for a call, and `Preview` to filter a list (decision 8) |
| The approved-model check | AURO-73, Kishon | Its own `models.Check` in its plan today. It moves into the Approved models pack. See "Clashes" |
| The Copilot Studio hook | HK-001, Piyal | The hooks binary, over gRPC |
| Connect's observations | CN-001 (AURO-76), Piyal | The registry binary, over gRPC (`docs/data-model.md`, "decisions") |

ADR-029 chose Cedar on 4 Nov. The A-007 spike's schema covers only part of ADR-009's vocabulary: it has no `app`, `vendor_agent`, `system` or `write`, and scene 2 needs `vendor_agent`. The seed's rules use `route` and `require_approval` effects with placeholder conditions, and the spike has no route. Nothing yet says how a route is written, how a decision names its rule, or how a replica picks up a new apply.

Who has it: the five callers above, and D-002 (Sabe), which builds the evaluator to this contract. Why now: Sprint 1 runs 9 to 27 Nov, and code freeze is Thu 26 Nov. Shared contracts land on `develop` first, under their own ticket. This is that ticket, and it targets `develop` by Tue 10 Nov.

Tier T2: it adds a `.proto` contract, a file contract (`cases.yaml`) and the Cedar schema every pack is checked against, and it fixes what a decision on the request path means.

## What this change owns

| Piece | Here | Built by |
|---|---|---|
| The `Decide` RPC, in a package renamed to `auro.authorizer.v1` | Yes | |
| Go types in `internal/policy`, request validation, `Preview`'s contract, and a fake for callers' tests | Yes | |
| The Cedar schema for the whole ADR-009 vocabulary, in `packs/`, embedded in Go | Yes | |
| The case file format in TypeSpec, and Northwind's demo cases | Yes | |
| Seven conventions: how a route is written, how a rule is named, how replicas reload and how stale they may get, who maps labels, how an approval rule names its approvers and expiry, where the person acted for comes from, and the one check that records nothing, `Preview`. Recorded as ADR-031, with the data-class enum | Decided here | D-002, R-003 (AURO-17), D-001, T-004, L-001, HK-001, CN-001, AURO-25 |
| The evaluator: entities, the Cedar passes, delegation, reasons and the reload loop | No | D-002 (Sabe) |
| The gRPC and `ext_authz` servers, the decision log writer, opening approvals, checking tokens | No | D-001 (Thahsan), T-004 |
| Northwind's packs in Cedar, and the seed's rules rewritten as Cedar | No | D-002 |
| `auro test-policy` | No | L-001, Sprint 2 (ADR-026) |

## Non-goals

- **Evaluating anything.** No Cedar evaluator, no entity builder, no reload loop. D-002 builds them to `design.md`.
- **Serving anything.** No gRPC server, no `ext_authz`, no port. D-001.
- **Writing decision rows or approvals.** D-001 (`internal/decisionlog`) and T-004 (`internal/approvals`).
- **The `redact` effect.** Redaction belongs to the Redact service. A response field can be added later.
- **Failure rules.** When `failure` is true waits for the planned "Behaviour When Auro Is Down" ADR.
- **A batch `Decide` or `Preview`.** Both are additive, and AURO-25 raises them if per-tool evaluation turns out slow. The unrecorded check for `tools/list` is in scope, as `Preview` (decision 8).
- **Porting the spike's 38 cases.** Their people and data sources, such as `alice` and `tenancy-records`, aren't in Northwind's registry. D-002 ports them as engine tests.
- **Changing the seed or any migration.**

## Blast radius

| Kind | Touched |
|---|---|
| Contracts | `proto/auro/hook/v1/hook.proto` is removed, and `proto/auro/authorizer/v1/authorizer.proto` replaces it. `proto/buf.yaml` gains an `ignore_only` entry, so `buf breaking` allows that one deletion. Generated: `internal/generated/hookpb/` goes, `internal/generated/authorizerpb/` arrives with the messages and the gRPC service. New `api/typespec/policy-cases.tsp`, imported from `main.tsp`, in the `@jsonSchema` namespace `AuroFiles`, which emits `api/jsonschema/PolicyCaseFile.json` and `PolicyCase.json`. `openapi.yaml` and the generated Go, console and Python API types don't change, because the OpenAPI emitter only writes the `Auro` namespace. New `packs/auro.cedarschema` |
| Modules | New Go packages: `internal/policy` (domain, ADR-028), `internal/policy/policytest`, and `packs`, which only embeds the schema |
| Dependencies | New: `github.com/cedar-policy/cedar-go` v1.9.0, pinned, as ADR-029 chose. The schema's test uses it here, and D-002's evaluator after. `google.golang.org/grpc` goes from indirect to direct, because the generated service imports it. AURO-25 promotes it too, and whichever lands first does it |
| Demo | New `demo/northwind/cases.yaml` |
| Docs | In the plan PR: ADR-031, "Authorizer Decision Conventions", with its index row, which amends ADR-009 on who maps labels; the `registry.rule.condition`, `matched` and approval pool lines of `docs/data-model.md`. In the code: new `packs/README.md`; the "hook" wording in `proto/buf.yaml`, `proto/buf.gen.yaml`, `make/contracts.mk`, `proto/CLAUDE.md`, `README.md`'s repo map and `CLAUDE.md`'s; one line in `cmd/authorizer/README.md`; `internal/CLAUDE.md`'s first line names `packs/` |
| Build and lint | `make/go.mk`'s `GO_DIRS` gains `packs`. `.golangci.yml`'s `fakes-in-tests-only` rule gains `internal/policy/policytest` |
| Tables, endpoints, jobs, flags, logs | None. The reload convention names a Postgres channel that R-003's apply notifies and D-002 listens on. Neither exists yet |

Size: about 1,550 changed lines, excluding generated files, in five groups of under 600 each (`tasks.md`). Most of it is the `.proto`, `Validate` and their tests.

## Clashes with active plans

- **AURO-73** (Kishon, approved models, auro#81, reviewed twice, waiting on this answer). It puts the model check in Go (`internal/models`, `List.Check`). ADR-029 makes that rule a Cedar policy, and the spike has one (`approved-models.cedar`). AURO-73 keeps the `models.yaml` shape, its TypeSpec in the `AuroFiles` namespace, `Parse` and the Northwind file. The models become Cedar `model` entities at apply (R-003), with `approval` and `allowed_data_classes` from `registry.model_approval`. The check moves into the Approved models pack as forbids, with no Go check in the meantime. `Check`, `Request`, `Result`, `Cause` and the `model_not_approved` code go, with their scenarios: a decision names the winning rule, and its code comes from this contract (`forbidden`, or `unknown_resource` for an unlisted model). The version-mismatch cause goes too, because a model key names one pinned deployment. This replaces Thahsan's answer 6 in auro#81's first review, which kept `Check` as a Go check before Cedar for the demo. A Go check before Cedar would be a second place a rule lives, which ADR-009's one engine rules out, and unlike the unknown-name check it judges data, not registration. So the demo's model rule waits for D-002 (see "Risks" in `design.md`). Both changes add an import to `main.tsp` and regenerate `api/jsonschema/`, which is regenerated, never merged by hand. Both put their file contracts in `AuroFiles`, so neither changes `openapi.yaml`. This change doesn't edit Kishon's branch.
- **AURO-25** (Kishon, MCP routes, auro#92). Since 636781d its `toolaccess.Decider` builds on this contract: `policy.Request` and `policy.Decision`, the agent as a `policy.Principal` and the tool as a `policy.Tool`, with `Decide` for a `tools/call` and `Preview` for a `tools/list`. Its locked tests drive `extmcp` with `policytest.Fake`, and fail a call or one tool's preview through `Fail`. Decision 8 adds `Preview`, and Thahsan took that ask over from Kishon, so AURO-25 sends no plan PR against this one. It also promotes `google.golang.org/grpc`. Its second buf template writes into `internal/generated/`, which `proto/buf.gen.yaml`'s `clean: true` empties, so whichever change lands second keeps `extmcppb` generating.
- **The notes to Kishon.** Both plans would build what this contract replaces: `models.Check` and `toolaccess.Request`. auro#81's review waits on the answer above, so its note goes as soon as that answer is on this PR. auro#92's goes as soon as this plan is approved. Both need Thahsan's go-ahead, and neither waits for close.
- **AURO-64** (Kishon, demo console). It reads `decisions.decision` and never writes it. The column mapping in `design.md` fills `winning_rule_id`, `reason` and `routed_to_id` as its seed rows show. Both changes add an import to `main.tsp` and regenerate `api/jsonschema/`.
- **AURO-87** (Thahsan, the `buf breaking` gate, on `develop` since 5 Nov). `make check` and CI run `make check-breaking`, and `proto/CLAUDE.md` says `v1` only grows and a deliberate break is an `ignore_only` entry. Deleting `hook.proto` fails that check, so group 1 adds the `ignore_only` entry in `design.md`. Its `proto/CLAUDE.md` and `make/contracts.mk` still say "the hook .proto" or "the hook to Authorizer contract", and group 1 rewords both.
- **D-002** (Sabe, the Cedar evaluator, draft 3 of its plan, 5 Nov). It builds to this contract as written. Its answers to this plan's questions are folded in, including the data-class enum. So are its own proposals: where the person acted for comes from, how old a snapshot may get, every data source belonging to a system, approvers and expiry for pending rules, and loader errors that name the registry row. Its locked tests are due Wed 11 Nov, so this plan merges first.
- **AURO-5** (Kasun, local stack). No overlap. It doesn't touch `proto/`, `cmd/authorizer` or `packs/`.
- **AURO-7** (Thahsan, the gateway spike, recorded in ADR-018 on 5 Nov). agentgateway only allows or denies. A deny's reason and approval ID reach the client, and a route the Authorizer chooses reaches the gateway as dynamic metadata that a virtual-model condition reads. Both fit this response: `approval_id` and `routed_to`. When ExtMcp rejects a tool call, the agent sees only the reason text, so AURO-25's adapter writes `approval_id` into the text it returns. The decision row's `reason` stays as `Decide` set it.
- **Unplanned callers**: D-001, D-002, HK-001, CN-001, R-003 and L-001 bind to this contract when they're planned.
