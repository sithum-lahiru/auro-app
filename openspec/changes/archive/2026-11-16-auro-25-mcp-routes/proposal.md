Tier: T2

# AURO-25: MCP tool access through the gateway

Plane: AURO-25, "T-001 · MCP routes in agentgateway".

## Problem

Our own agents reach MCP tools through agentgateway (ADR-018). Today every agent sees every tool a server offers and can call any of them. The ticket asks that an agent see only the tools it's permitted, with the list filtered per principal by the Authorizer, so the one decision engine decides and no second set of rules exists in the gateway.

Who has it: the Northwind demo on 1 December, where Maya Chen uses the Applicant helper, which calls the case system's tools for her through the gateway in three beats: `search_cases` is allowed, `send_case_file` is denied under `case-files-stay-in-the-agency` and recorded (the Blocked beat), and `update_case` waits for a Finance lead's approval. The intake agent is the fallback (AURO-107, #233, "Amended on 13 Nov"). Why now: it's in the Demo 1 Dec milestone, and the part that belongs to this ticket doesn't depend on the Authorizer server, the engine or the connectors, only on AURO-89's contract, which is on `develop`, so it can be built and tested before they land. The beats also wait on AURO-107 (D-002b), which declares the case system's tools and writes their rules. Amended on 13 November: the Blocked beat needs a tool a rule forbids to stay in the list, so the agent's call to it is refused and recorded.

Tier T2: it decides requests on the gateway path, and it adopts a vendor gRPC contract.

## How it works

agentgateway's MCP guardrails have a remote processor, ExtMCP, that calls an external gRPC service (`agentgateway.dev.ext_mcp.ExtMcp`). It's set to call the Authorizer for `tools/list` in the response phase, where the result is rewritten to hold the tools the agent may use, plus any a rule forbids outright, so a call to one is refused and recorded, and for `tools/call` in the request phase, where a forbidden call is denied with a plain reason, and a call that needs approval returns its approval ID. The agent retries with the approval token (ADR-024). The AURO-7 spike ran this shape against v1.7.0, and ADR-018 records the result.

## What this change owns

The tickets it depends on haven't started yet, so this change builds only T-001's part, and leaves the wiring to them:

| Piece | Here | Wired by |
|---|---|---|
| agentgateway's `ext_mcp.proto`, vendored and pinned, with generated Go | Yes | |
| `internal/toolaccess`: filter a tool list and check a call, for a principal | Yes | |
| `internal/extmcp`: the ExtMCP gRPC service, mapping agentgateway's shape to `toolaccess` and back | Yes | |
| The decision contract, `internal/policy`, with `Preview`, an unrecorded check for listing | No | AURO-89, decision 8 (ADR-031) |
| The decision itself, behind `Decide` and `Preview`, including approvals and the rows for every call | No | D-001 (AURO-18), on D-002's Cedar evaluation (AURO-19). `Preview` is AURO-107's, on the same evaluation as `Decide` (ADR-029, ADR-031) |
| Scene 4's tools: `search_cases` and `update_case` declared under connector `case-system`, and `case-updates-need-approval` as a `call` rule on `update_case` | No | AURO-107 (D-002b), from AURO-89's "Scene 4 through MCP" |
| Serving `extmcp` from the Authorizer binary on a port | No | D-001 serves the port. Registering `extmcp` goes with whichever of AURO-18, AURO-25 and AURO-107 reaches `develop` last (AURO-18's task 8.6) |
| The agentgateway MCP route, the processor config with connector names that match `registry.tool.connector`, and the strip of `x-auro-approval-token` | No | The MCP route's own ticket, AURO-114. AURO-7 handed all three to AURO-8, and on 11 Nov Thahsan moved them out to that ticket. AURO-114's design gives the config, with the strip on the MCP target (its decision 4). A name mismatch hides every tool, so its walkthrough shows it |
| JWT validation, and which claims fill the four identity values | No | AURO-8, decision 4: each deployment's claim map. AURO-114, decision 3, sends them to ExtMcp |
| The case system's MCP server | No | The MCP route's ticket names who builds it |
| The other MCP servers | No | T-002 (AURO-26), T-003 (AURO-27) |

## Non-goals

- The Authorizer's gRPC server, port or startup. That's D-001.
- Writing decision rows. Every call goes to `Decide`, and D-001's `internal/decisionlog` writes the row.
- Opening approvals, or checking and consuming approval tokens. T-004 (AURO-28) and T-006 (AURO-30) do both behind the `Decider`. Until then AURO-18 answers a gate or a token with `unavailable`, so a gated call denies and scene 4 waits.
- Rules about which principal may call which tool. Those are Cedar policies in the packs (ADR-029).
- Validating the JWT in the gateway (AURO-8), deploying agentgateway (AURO-7), or the MCP route (its own ticket).
- MCP routes with more than one target. One route has one target, so each tool maps to one connector.
- Filtering prompts or resources, or deciding on tool arguments.
- The fallback Go MCP proxy (ADR-018). ADR-018 keeps agentgateway, so it isn't needed.

## Blast radius

| Kind | Touched |
|---|---|
| Contracts | New `third_party/agentgateway/ext_mcp.proto`, a verbatim copy pinned to an agentgateway commit, with its own `buf.yaml` and `buf.gen.yaml`. Generated Go in `internal/generated/extmcppb`. `proto/` and `authorizer.proto` don't change |
| Make | `make/contracts.mk`: `generate-proto` also runs the vendored template |
| CI | `.github/workflows/ci.yml`: the `generated` filter adds `third_party/**`, so a change to the vendored proto or its template runs the generated comparison |
| Docs | `third_party/` is a new top-level folder, added to ADR-002's tree and the repo map in `CLAUDE.md` |
| Modules | New Go areas `internal/toolaccess` (domain) and `internal/extmcp` (transport and agentgateway adapter). Both import AURO-89's `internal/policy`, and tests use `internal/policy/policytest` |
| Binaries | Only if this change reaches `develop` after AURO-18 and AURO-107: `cmd/authorizer` registers `extmcp` on AURO-18's gRPC server, with one `Decider` holding `Service.Decide` and `Previewer.Preview`. A few lines (AURO-18's task 8.6) |
| Dependencies | None new. `google.golang.org/grpc` is already direct in `go.mod` (v1.85.0), since AURO-89 |
| Tables, endpoints, jobs, flags | None |

Generated files under `internal/generated/` are already covered by `.gitattributes`, `lefthook.yml`, CI's `generated` filter and the edit guard.

Clashes with active plans:

- **AURO-89** (Thahsan, the Authorizer decision contract, plan approved on 9 Nov). `toolaccess` uses its `policy.Request`, `policy.Decision` and `policy.Token` instead of its own types, and AURO-89 is on `develop`. It records every `Decide`, and its decision 8 (ADR-031) adds `Preview` and `policytest.Fake.Preview` for listing. It replaced `hookpb` with `authorizerpb` in `internal/generated`, which the vendored template shares, so this change keeps both generating.
- **AURO-19** (Sabesan, D-002, the Cedar evaluator, plan merged in #141). It builds the evaluation `Decide` runs on. On #141 it was split, and `Preview` and scene 4's seed moved to AURO-107. This change tests against `policytest.Fake` until D-001 wires the evaluator in. Neither changes the other's files.
- **AURO-107** (Sabesan, D-002b, `Preview`, scene 4 through MCP and the reload loop, plan merged in #153). It builds `Preview`, and seeds scene 4's two tools, `case-updates-need-approval` on `update_case` and `intake-agent-uses-case-tools`. If it reaches `develop` after this change and AURO-18, it registers `extmcp`. Its design said "AURO-25 logs its own filtering". Sabesan's #190 corrects it to match this design: filtering logs nothing and a list writes no rows. The only line `extmcp` logs is `extmcp.refused`, for a missing identity value (design.md, "Observability"), and #190 names AURO-114 for the MCP route.
- **AURO-5** is archived, and its `config/agentgateway/config.yaml` has no MCP route. This change doesn't touch it.
- **AURO-7** (Thahsan, B-001, the model routes). Its plan handed this change's MCP route, processor config and approval-token strip to AURO-8, and asked for this amendment (its task 0.5).
- **AURO-8** (Thahsan, B-002, the gateway's caller check, plan merged in #176). It fixes the four identity values from each deployment's claim map (its decision 4, amended in #230 on 13 Nov), with the person's two values sent both or neither. Its "Checked on 11 Nov" ran v1.7.0's `extAuthz` side only.
- **AURO-114**, the MCP route's ticket (created by Thahsan on 11 Nov, AURO-8's task 0.4). It takes the route, the processor config and the approval-token header, passes AURO-8's four values to the processor key by key (its decision 3), and names who builds the case system's MCP server. Its task 0.1 ran the processor's `metadata` against v1.7.0 under each claim map ("Checked on 13 Nov", #239).
- **AURO-18** (Thahsan, D-001, the Authorizer's servers, archived onto `develop` in #271). Its `extAuthz` check reads two empty person values as no person, one alone as a half-filled person, and a missing value as a refusal. `extmcp` reads them the same way, as AURO-18 asks, so one gateway config serves both. Registering `extmcp` and the walkthrough go with whichever of AURO-18, AURO-25 and AURO-107 lands last, and if that's this change, it adds the registration (group 5). Its decision 8 ships `Approvals` nil: a gate's answer and any approval token are `unavailable`, unrecorded, until T-004 and T-006. `extmcp` denies `unavailable` like any other error, so nothing here changes.
- **AURO-71** (`ConsoleLogin`) is on `develop`, with `internal/identity`. This change doesn't verify tokens, because the principal reaches it from the gateway, so it doesn't import that package.
- **AURO-64** and **AURO-73**: no overlap.
