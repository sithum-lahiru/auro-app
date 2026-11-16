# Design: AURO-25 MCP tool access through the gateway

## Interfaces

### The vendored contract

agentgateway publishes ExtMCP as `crates/protos/proto/ext_mcp.proto`. Group 1 copies it byte for byte into `third_party/agentgateway/ext_mcp.proto`. A `README.md` beside it records the source, the release, the commit and the file's sha256:

| Field | Value |
|---|---|
| Release | `v1.7.0`, 27 Oct 2026, the latest when this plan was written |
| Last commit to the file | `1e0c75efc930187fb6048ac5c05fe7b62b787352`, 11 Jun 2026 |
| sha256 | `4ba750cca44e9ba68de2ad04e6d507b67f44b1728f09840b78d9e32f3f563584`, the same at `v1.7.0` and at that commit |

AURO-5 pins v1.7.0. If the pin moves before group 1, group 1 fetches the file at the new tag. If the hash differs, that's a stop and amend.

`proto/buf.yaml` keeps vendor contracts out of `proto/`, so the copy gets its own buf module. The new file is verbatim:

```proto
syntax = "proto3";

package agentgateway.dev.ext_mcp;

import "google/protobuf/struct.proto";

option go_package = "github.com/agentgateway/agentgateway/go/api;api";

// ExtMcp is the wire protocol for an MCP-aware external policy server.
// Modeled on Envoy ext_authz, but at the MCP method layer.
// Covers both gating and mutation.
service ExtMcp {
  rpc CheckRequest(McpRequest) returns (McpRequestResult);
  rpc CheckResponse(McpResponse) returns (McpResponseResult);
}

message McpRequest {
  // Backend names this call targets, in their native (unmuxed) namespace.
  // Exactly one entry for single-target methods (`tools/call`, ...); one entry
  // per backend for fanout methods (e.g. `*/list`, ...).
  repeated string service_names = 1;
  // JSON-RPC method (e.g. "tools/call", "tools/list").
  string method = 2;
  // CEL-evaluated context from gateway config, one field per config key.
  google.protobuf.Struct metadata_context = 3;
  // JSON-RPC `params` as raw JSON bytes; absent when the method has none.
  optional bytes mcp_request = 4;
  // Incoming HTTP request headers carrying this MCP call, after gateway-side
  // allow/deny filtering. Multi-value headers appear as repeated entries with
  // the same key. Empty for stdio upstreams.
  repeated McpHeader headers = 5;
}

message McpResponse {
  // Backend names this call targets, in their native (unmuxed) namespace.
  // Exactly one entry for single-target methods (`tools/call`, ...); one entry
  // per backend for fanout methods (e.g. `*/list`, ...).
  repeated string service_names = 1;
  string method = 2;
  google.protobuf.Struct metadata_context = 3;
  // JSON-RPC `result` from upstream as raw JSON bytes. Errors skip this hook.
  bytes mcp_response = 4;
}

message McpRequestResult {
  oneof result {
    Pass pass = 1;
    // Replaces JSON-RPC `params` before forwarding to the upstream MCP server.
    // The gateway does not re-run other RBAC on the mutated request.
    bytes mutated = 2;
    AuthorizationError error = 3;
  }
  // Mutations applied to the upstream HTTP request that carries this MCP call.
  // Honored on Pass and Mutated, ignored on Error and for stdio upstreams.
  HeaderMutation header_mutation = 4;
  // Arbitrary key/value bag stashed in request extensions and exposed to CEL as
  // `extMcp.<key>`. Subsequent backend filters (e.g. `transformation`) can read
  // from it. Honored on Pass and Mutated; merged with later processors' metadata.
  google.protobuf.Struct metadata = 5;
}

message McpResponseResult {
  oneof result {
    Pass pass = 1;
    // Replaces the JSON-RPC `result`. Raw JSON bytes; must parse as a valid
    // result for the method, else the gateway treats it as a protocol violation
    // per `failure_mode`.
    bytes mutated = 2;
    AuthorizationError error = 3;
  }
}

message HeaderMutation {
  // Headers to overwrite (insert if absent). If the same key is listed multiple
  // times it is treated as a list (all values replace the existing header).
  repeated McpHeader set = 1;
  // Header names to remove (case-insensitive).
  repeated string remove = 2;
}

message McpHeader {
  string key = 1;
  // Raw value bytes: HTTP header values are not guaranteed to be UTF-8.
  bytes value = 2;
}

message Pass {}

message AuthorizationError {
  enum Code {
    UNKNOWN = 0;
    PERMISSION_DENIED = 1;
    RESOURCE_EXHAUSTED = 2;
    INVALID = 3;
  }
  Code code = 1;
  string reason = 2;
  // Optional explicit JSON-RPC error payload, as raw JSON bytes. Overrides the
  // code-derived default.
  optional bytes mcp_error = 3;
}
```

The file's `go_package` points into agentgateway's own module. A new template, `third_party/agentgateway/buf.gen.yaml`, uses buf's managed mode to override `go_package` to `github.com/Type-B-Digital/auro/internal/generated/extmcppb;extmcppb`, so the file stays verbatim. It runs the same pinned plugins as `proto/buf.gen.yaml`, and `make generate-proto` runs both templates. It sets `clean: false`, because both templates write to `internal/generated`, and a second `clean: true` run deletes the first run's output: `proto/buf.gen.yaml` keeps `clean: true`, so it runs first. Since AURO-89, that template generates `authorizerpb`, and this change keeps both generating. The vendored module is generated, never linted: its own `buf.yaml` has no lint rules, and `generate-proto` keeps `buf lint` on `proto/` only. The verbatim file would fail `STANDARD`, because its package doesn't match its directory and its enum values have no prefix.

### `internal/toolaccess`, the domain

This package has no transport, no SQL and no logging (ADR-028). It knows nothing about agentgateway. It speaks AURO-89's decision contract, `internal/policy`, and has no request or decision types of its own.

```go
package toolaccess

// Decider is the Authorizer's decision contract (AURO-89), as this package
// uses it. D-001 fills it, backed by Cedar (ADR-029).
type Decider interface {
	// Decide decides and records a call, and opens an approval on pending.
	Decide(ctx context.Context, r policy.Request) (policy.Decision, error)
	// Preview answers as Decide would, but records nothing, opens no
	// approval and consumes no token. AURO-89's decision 8 (ADR-031).
	Preview(ctx context.Context, r policy.Request) (policy.Decision, error)
}

type Service struct{ /* holds a Decider */ }

func New(d Decider) *Service

// Filter returns the tools the agent may see, in their original order: each
// one Preview allows, marks pending, or denies as forbidden. A tool whose
// Preview errors is left out.
func (s *Service) Filter(ctx context.Context, agent policy.Principal, onBehalfOf *policy.Principal, tools []policy.Tool) []policy.Tool

// Check decides one call through Decide. On an error, it returns the deny
// the contract returns with it.
func (s *Service) Check(ctx context.Context, agent policy.Principal, onBehalfOf *policy.Principal, t policy.Tool, token policy.Token) policy.Decision
```

Both build the same `policy.Request`: entry point `gateway`, kind `decision`, identification `signed`, action `call`, and a resource of type `tool` holding the tool. `Check` adds the approval token. Nothing else is set, so arguments can't reach the Decider.

**Pending (ADR-024, ADR-029).** `Filter` keeps a pending tool, so an agent is offered a tool that needs approval. Only `Check` calls `Decide`, so only a call opens an approval or writes a row. A retry's token reaches `Decide` as a `policy.Token`, which never prints, logs or marshals. T-006 (AURO-30) checks and consumes it, and T-004 (AURO-28) opens the approval. Until they land, AURO-18 answers a gate or a token with `unavailable` (its decision 8), which `Check` returns as a deny.

**Forbidden (amended 13 November).** `Filter` keeps a tool that `Preview` denies with `ReasonForbidden`, because a rule forbids it outright. The agent is offered it, and a call reaches `Check`, whose `Decide` denies it with the rule's reason and writes the row, so an auditor sees the attempt and the rule that refused it. Every other reason code hides the tool, such as `no_permit`, `unknown_resource`, `unknown_principal`, `evaluation_error`, `invalid_request` and `unavailable`, so a code added later hides too. The demo's Blocked beat needs this (AURO-107, #233). `case-files-stay-in-the-agency` forbids `send_case_file`, and before this amendment the tool was hidden, so the agent never called it and there was nothing to record.

- **Delegation.** AURO-19 decides the stricter answer as "deny over pending over allow, the actor's rule on a tie", so when both sides deny, the agent's reason code is the one `Filter` sees. A tool the agent may not use (`no_permit`) and the person is forbidden stays hidden, and one the agent is forbidden and the person may not use is listed. The demo is unaffected: `case-files-stay-in-the-agency` is written for every principal, so both sides answer `forbidden`.
- **A broad forbid lists every tool it covers.** A forbid written for principals rather than tools offers every tool it matches. `vendor-agents-act-for-a-person` forbids every call by a vendor agent acting for no one, so such an agent is shown every tool on the server, and each call is denied and recorded. This plan accepts that, and asks the reviewer to confirm it (I'm not sure about): listing was never the boundary, and an attempt the record shows is better evidence than a tool the agent never saw. Narrowing it would mean `Filter` reading which rule won, which puts rule knowledge in this package.

**Why listing needs `Preview`.** AURO-89 records every `Decide`. Through `Decide`, every `tools/list` would write a row per tool and open an approval per pending tool. AURO-89's decision 8 (ADR-031) adds `Preview` for this, with `policytest.Fake.Preview` beside it: it answers as `Decide` would and records nothing.

**What isn't recorded.** This package checks nothing before asking. AURO-89's `Validate` refuses a request with no actor, a half-filled person acted for, or an empty connector, as `invalid_request`, and a failed `Decide` is `unavailable`. Under AURO-89 neither is decided or recorded, and the call still denies. D-001 logs and counts them. No actor can't be a row anyway, because `decision.actor_id` is required.

**Acting for a person.** ADR-029 makes delegation the Authorizer's job: an agent acting for a person is evaluated as the agent and as the person, and the stricter decision wins. This package only passes `onBehalfOf` on, and nil means the agent acts for no one.

A tool that isn't in `registry.tool` denies with `unknown_resource` (AURO-89). To this package it's a deny like any other: `Filter` hides the tool, and `Check` returns the reason.

### `internal/extmcp`, the transport and adapter

`extmcp` implements `extmcppb.ExtMcpServer` over `*toolaccess.Service`. It is the only package that imports `extmcppb` (ADR-009). It's registered on the Authorizer's gRPC server by whichever of AURO-18, AURO-25 and AURO-107 reaches `develop` last:

```go
package extmcp

// Register adds ExtMcp to s. log takes extmcp.refused, and nil means
// slog.Default().
func Register(s grpc.ServiceRegistrar, svc *toolaccess.Service, log *slog.Logger)
```

`log` is passed in so a unit test captures `extmcp.refused` with its own handler, instead of swapping the global logger, and the tests can run in parallel. AURO-18's `extauthz.Register` takes no logger, though it logs `authorizer.refused` for the same refusal. `cmd/authorizer` passes the binary's logger here either way, so if AURO-18 adds one to `extauthz`, the two match.

| Call | Method | What it does |
|---|---|---|
| `CheckResponse` | `tools/list` | Decodes `mcp_response` as a list result, keeps the tools `Filter` returns, and returns `mutated` with every other field (`nextCursor` and per-tool fields) unchanged |
| `CheckRequest` | `tools/call` | Decodes `name` from `mcp_request` and calls `Check`. An allow returns `pass`, with a `header_mutation` that removes the approval token header. A deny returns `error` with `PERMISSION_DENIED` and the decision's `Reason`. A pending returns `error` with `PERMISSION_DENIED`, the `Reason` followed by `Approval ID: <id>`, and an `mcp_error` with code `-32001`, that text as its `message`, and `{"code": "pending", "approval_id": <id>}` in `data`, as the AURO-7 spike's stub sent |
| either | any other method | `error` with `INVALID`. The gateway config sends only the two methods above, so this is a misconfiguration |

- **The agent** is a `policy.Principal` of type `agent`, from `metadata_context` keys `auro_issuer` and `auro_subject`, which the gateway sets from its verified JWT. The response phase receives no headers, so both calls read the same keys. Headers are ignored.
- **The person acted for** is a `policy.Principal` of type `person`, from `auro_obo_issuer` and `auro_obo_subject`, which the gateway sets from the token's delegation claim (AURO-89, decision 7). The gateway sends both values or neither, from each deployment's claim map (AURO-8, decision 4, and AURO-114, decision 3), and with no person both are `""`. Two empty strings mean nil. Both set means a person. One empty alone is a half-filled person, which fails `Validate`. This is AURO-18's reading for `extAuthz`, so one gateway config serves both.
- **A missing value refuses.** If any of the four keys is absent, or isn't a string, `extmcp` asks nothing: a list holds no tools, and a call is `PERMISSION_DENIED`. AURO-18 refuses the same call. Because nothing reaches `Decide`, `extmcp` logs one `extmcp.refused` line at WARN, the level AURO-18 gives `authorizer.refused`, through the logger `Register` was given, with the method and the keys that were missing or not strings, never a value. Reading a missing person as no person would decide the agent alone when the gateway drops a value, which may be looser.
- **The approval token** comes from `auro_approval_token`, which the gateway sets from the `x-auro-approval-token` header. It goes to `Check` as a `policy.Token`, and is never logged, returned or put in a reason. ExtMcp only sees `tools/call`, so only there is the header removed, on `pass`. AURO-114 removes it on the MCP target for every method, after the processor reads it (AURO-114, decision 4), so this removal is a second guard. A removal on the route would run before `metadata` reads it, and empty `auro_approval_token` on every call, so an approved retry would stay pending.
- **The pending reason carries the ID.** ADR-018 records that the gateway turns a rejected call into a tool result holding only the reason, and drops `mcp_error`. The `mcp_error` is kept for a later release that passes it on. The decision row's `reason` stays as `Decide` set it.
- **The connector** is `service_names[0]`. Zero names, or more than one, give an empty connector, which fails `Validate`: an empty list, or a `PERMISSION_DENIED` call.
- **Malformed JSON** in `mcp_request` or `mcp_response` returns `INVALID`. The gateway's `failClosed` mode turns that into a deny.
- **Arguments** in `tools/call` params are never decoded beyond `name`, logged or passed on (ADR-022).

### The gateway config

This change doesn't edit gateway config. The MCP route's ticket, AURO-114, owns it, and its design's "The config" is what ships, run against v1.7.0 under each claim map ("Checked on 13 Nov", #239). This section first gave AURO-114 a target, and AURO-114 changed three things:

- **The identity values come from each deployment's claim map**, not `jwt.azp` and two `'""'`. See AURO-114's decision 3 and AURO-8's decision 4 (#230). A person's token sends both person values, so `extmcp` sees the person on a vendor agent's calls. `extmcp` reads them as it already did: two empty strings as no person, both set as a person.
- **The approval token is removed on the MCP target, not the route** (AURO-114, decision 4). A removal on the target runs after the processor reads `metadata`, so `auro_approval_token` still arrives on `tools/call`, and the MCP server never sees the header on any method. `extmcp`'s `header_mutation` removal stays as a second guard.
- **The processor has `policies.http.requestTimeout: 500ms`**, as the model route's `extAuthz`. A hung Authorizer is refused at about 510 ms as JSON-RPC `-32603`, so `extmcp` needs no deadline of its own.

The connector name still has to match `registry.tool.connector`, and AURO-114's target is named `case-system` for that reason.

## Data changes

None. `registry.tool` already has `connector` and `tool_name`, and the Decider implementation reads it.

## Test strategy

**Locked tests** (`/tests-from-plan`), in Go under `tests/acceptance/auro-25-mcp-routes/`, cover only what compiles on the plan-only branch: the vendored copy's hash, and the import rule through `go list -deps`.

**Why the behaviour isn't locked.** It calls `extmcp`, `toolaccess` and `extmcppb`, which don't exist when the tests are vetted, so a locked test of it would fail the build check, and `go mod tidy -diff` in `make check` would fail every sub PR until group 3. AURO-89 made the same call ("Why the Go and Cedar behaviour isn't locked"). These scenarios are unit tests instead, marked "(unit test)" in the spec. They stay in `make check` after merge, which locked tests don't (ADR-008). "The generated code is current" is marked too, but no unit test checks it: `check-generated` does, in CI, once group 1 adds `third_party/**` to the `generated` filter.

**Unit tests** in `make check`, in groups 2 to 4, cover every "(unit test)" scenario but "the generated code is current". `toolaccess`'s cover it on its own: order kept, error handling, pending, forbidden kept and every other deny code in `policy.go` hidden, the request each method builds, and that `Filter` never calls `Decide`. `extmcp`'s drive it through an in-process gRPC server (`bufconn`) with AURO-89's `policytest.Fake`, using `Preview`, `Previews()` and `Fail`. The fake refuses what `Validate` refuses, as the Authorizer does.

**The gateway's behaviour is already proven.** AURO-7's check 5, recorded in ADR-018, ran against v1.7.0, the release AURO-5 pins: the remote processor exists, `metadata_context` carries JWT claims into the response phase, and a `mutated` list result reaches the client. Group 1 validated the config this design first gave against v1.7.0's schema (#213), and AURO-114's task 0.1 ran the config that ships.

**Human walkthrough:** the ticket's own criterion, "agent sees only permitted tools", is walked by whichever of AURO-18, AURO-25 and AURO-107 reaches `develop` last, once the MCP route's ticket adds the route. Since the 13 November amendment it also shows that a tool a rule forbids is listed, and that a call to it is refused and recorded. If that's this change, group 5 walks it.

## Non-functional requirements

- **Performance.** `Filter` calls `Preview` once per tool, with no I/O of its own. A benchmark with 50 tools and an in-memory fake stays under 1 ms. The gateway's hop to the Authorizer is D-001's budget.
- **Security.** Fail closed everywhere: a missing identity value, no actor, a half-filled person acted for, an unknown method, malformed JSON, a Decider error or an ambiguous target all deny or hide. A missing value is refused here, before asking. No actor and a half-filled person are refused by AURO-89's `Validate`. Filtering is only cosmetic, so `tools/call` is checked separately as the real boundary. Listing a forbidden tool tells the agent the tool exists, but grants nothing: its call is denied like any other. The Authorizer trusts the actor and the person acted for that the gateway puts in `metadata_context` from its verified JWT, and doesn't re-verify the bearer. A forged person can only make a decision stricter. A dropped value refuses, rather than leaving the agent decided alone. The response phase receives no headers, so there's no token to verify there, and one source keeps `tools/list` and `tools/call` consistent. That makes the gateway-to-Authorizer link part of the trust boundary: it's a private network in every deployment, and D-001 decides whether it needs mTLS.
- **Approval tokens.** A token is single use and expiring (ADR-024), and T-006 (AURO-30) checks and consumes it behind the `Decider`. This package passes it from `metadata_context` to `Decide` only, as a `policy.Token`, which never prints, logs or marshals. It's never returned or put in a reason, and it's removed from the upstream request on `pass`. AURO-114 also removes it on the MCP target for every method, after the processor reads it (its decision 4).
- **Privacy.** Tool arguments and results are never logged, stored or passed to the Decider (ADR-022). Reasons name rules, never content.
- **Accessibility.** N/A, because there's no UI.

## Rollout and rollback

Nothing calls `extmcp` until it's registered on the Authorizer and the gateway config points at it, so merging changes no behaviour. To roll back, revert the final PR. Once it's wired, removing the processor from the gateway config turns the filtering off. To roll back only the 13 November amendment before the final PR merges, revert group 4's sub PR. After the squash merge, drop the forbidden case from `Filter`'s condition, flip "a forbidden tool is listed" and keep "an unknown tool is hidden", and change the requirement in `openspec/specs/tool-access/spec.md` through a plan, because it's on the request path. Either way `Filter` hides forbidden tools again, and two things depend on it: the demo's Blocked beat (AURO-107, #233), and AURO-114's locked listing scenario "the intake agent" (#239), which expects `send_case_file` in the list. Rolling back before Demo 1 means the Blocked beat records nothing, and AURO-114's scenario fails.

## Observability

`toolaccess` doesn't log. Every call it makes goes to `Decide`, and D-001 writes its row. The one exception is a missing or non-string identity value, which `extmcp` refuses before asking, so AURO-18 never sees it: `extmcp` logs that as `extmcp.refused` at WARN, naming the method and the keys, never a value. It's the transport, so this doesn't break `toolaccess`'s rule (ADR-028). Without it, a gateway that drops a value would hide every tool with nothing to say why. A call AURO-89 refuses as `invalid_request` or `unavailable` has no row under that contract, so D-001 logs and counts it. Listing writes no rows: a list is not an act, and a row per tool per list would bury the calls.

## Risks

- **Medium.** Error responses and server-initiated messages skip ExtMcp (agentgateway/agentgateway#4245). A tool can't be called through either, so the call check still holds, but an upstream error reaches the agent unfiltered.
- **Medium.** Fan-out can reach denied targets (agentgateway/agentgateway#3586). That's why each MCP route has one target, and why `extmcp` fails closed on more than one service name.
- **Medium.** `Filter` asks once per tool. If Cedar evaluation is slow per call, AURO-89 may need a batch `Preview`, which it already lists as additive. That's a stop and amend, because it changes `Decider`.
- **Low.** agentgateway is young and its proto may change between releases. The vendored copy is pinned, and an upgrade is a deliberate change.

**If this is wrong, and how we would know.** Nothing is wired until `extmcp` is registered on the Authorizer and the MCP route points at it, so a fault can't reach an agent before then. The AURO-7 spike already ran this shape against v1.7.0. A wrong filter or check fails a unit test in `make check`, and a revert is one commit. If the amendment's rule is wrong, a tool that should hide shows in `tools/list`, or a forbidden one is missing. Before merge, "a forbidden tool is listed", "an unknown tool is hidden" and "some tools are permitted" catch it. Once wired, it shows at the first list on the walkthrough: through the Applicant helper for Maya, all three case tools should be listed, and a call to `send_case_file` should be denied as `forbidden` with a row naming `case-files-stay-in-the-agency`.

## Stop and amend

- The config this design first gave fails v1.7.0's schema. Checked in group 1 (#213), and it passed.
- v1.7.0's ExtMcp processor drops a `""` value instead of delivering it, because every tool on every route would then be hidden.
- AURO-89 changes `Decide`'s or `Preview`'s contract.
- D-001's plan asks for a different `Register`.
- Any need to decide on tool arguments.

## Alternatives considered

- **Generate agentgateway's `mcpAuthorization` CEL rules at apply.** Rejected. It's fast and built in, but the gateway would hold a second copy of the rules and decide outside the one engine, which ADR-009 forbids, and nothing would be logged.
- **Plain `ext_authz` on the HTTP request.** Rejected. The Authorizer would have to parse the JSON-RPC envelope itself, and `ext_authz` can't rewrite a `tools/list` result, so it can't filter.

## I'm not sure about

From Kishon, 4 November 2026:

- **Where the person acted for comes from.** This plan reads them from two `metadata_context` keys, and leaves which token claim fills them to B-002. If agents' tokens never carry the person, the keys stay empty and every decision is for the agent alone. Added on 5 November, after ADR-029. Answered on 11 November: AURO-8 sends both as `""` until D-003 names the delegation claim, and this plan reads that as no person. Updated on 14 November: AURO-8's decision 4 (#230) names the person from each deployment's claim map, and AURO-114's decision 3 sends it to ExtMcp.
- **Who adds the gateway config.** The ticket's criterion, "agent sees only permitted tools", needs the MCP route and the processor config. This plan leaves those to B-001 and B-002, and gives the expected YAML. Should the config land in this change instead, and does AURO-25 close without it? Answered on 11 November: the config moved to the MCP route's own ticket, and that ticket's walkthrough shows the criterion. Updated on 14 November: the YAML is gone, and AURO-114's design gives the config that ships.
- **`Preview`'s shape.** A second method keeps `Decide`'s "every call is recorded" promise simple. A request field would do too, but it would let any caller turn recording off. Which AURO-89 prefers is its call. Added on 9 November, after review. Answered on 10 November: AURO-89's decision 8 (ADR-031) chose a separate method, because a request field could be set by any caller over gRPC.
- **Which claim names an agent.** The agent identity ADR, due by 30 Nov, decides it. Until then the `metadata_context` keys are fixed and their claims are B-002's. Added on 9 November, after review. Answered for now on 11 November: AURO-8 uses `azp` until D-003. Updated on 14 November: the claim is each deployment's `AGENTGATEWAY_AGENT_CLAIM`, `azp` on Keycloak and Entra (AURO-8, decisions 3 and 4).

From Kishon, 13 November 2026:

- **A broad forbid lists every tool it covers.** Keeping forbidden tools means a forbid written for principals, such as `vendor-agents-act-for-a-person`, offers that agent every tool on the server, each call denied and recorded (Forbidden, above). This plan accepts it rather than have `Filter` read which rule won. Does the reviewer agree? And does the ticket's criterion, "agent sees only permitted tools", need rewording on Plane to match? Answered on 13 November: yes to both. Listing a forbidden tool also makes a delegation fault visible: if the gateway token doesn't carry Maya (#230), the Applicant helper is shown all three tools and each call is denied as `forbidden` under `vendor-agents-act-for-a-person`, with a row for each, where an empty list would say nothing. The criterion is reworded on Plane to "An agent sees the tools it may call or ask approval for, plus any a rule forbids outright, and a call to one of those is refused and recorded." The walkthrough keeps its name.
