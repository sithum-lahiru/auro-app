# Design: AURO-89 the Authorizer's decision contract

ADR-009 is the vocabulary and the "every way in looks the same" rule. ADR-029 is the engine and its conventions, ADR-021 and ADR-022 the record, ADR-023 the hook's budget, ADR-024 approvals, ADR-026 the case runner and ADR-028 the package layers. `docs/data-model.md` is the registry and the decision row. The A-007 spike, on `origin/AURO-72/sabesan/Policy-Engine-Spike` under `spikes/policy-engine/`, is the starting point for the schema, the cases and the pending convention.

![Where Decide sits: three callers, the policy snapshot, the decision and its record](images/decide-overview.svg)

![Inside Decide: validation, known names, routes, the deciding set and the gates, and where each can stop a request](images/decide-passes.svg)

## Interfaces

### The wire contract: `proto/auro/authorizer/v1/authorizer.proto`

This replaces `proto/auro/hook/v1/hook.proto`, which holds only a package. The reasons are under "Decisions". On 5 Nov this file passed `buf lint` with the repo's `buf.yaml` (buf 1.75.0, `STANDARD`), and `buf build --as-file-descriptor-set` built it.

`group_claims` carries what `docs/data-model.md` says a signed request's groups come from: the token's claims, read through `registry.group_mapping`, instead of `registry.group_member`. A message, not a bare `repeated`, so "no groups claim" and "an empty one" differ. `debug_redact` marks the token as sensitive for the protobuf runtimes that honour it. protobuf-go v1.36.12 doesn't, so a printed `DecideRequest` shows the token in full. In Go the guard is `policy.Token`, and code that holds the wire message never logs or formats it (`deviations.md`).

```proto
// The Authorizer's decision contract (ADR-009, ADR-029). Every way in asks the
// same question and gets the same answer. The hooks binary and the registry
// binary call over gRPC. The gateway's ext_authz adapter runs inside the
// Authorizer and calls internal/policy, which mirrors these messages.
syntax = "proto3";

package auro.authorizer.v1;

import "google/protobuf/struct.proto";

option go_package = "github.com/Type-B-Digital/auro/internal/generated/authorizerpb;authorizerpb";

// AuthorizerService is the one decision engine.
service AuthorizerService {
  // Decide answers one request and records it in the decision log. A request
  // the contract refuses is INVALID_ARGUMENT. No ruleset loaded yet, one over
  // 24 hours old, or a decision that can't be recorded is UNAVAILABLE. None of
  // these is recorded, and on any status but OK the caller denies.
  rpc Decide(DecideRequest) returns (DecideResponse);
}

// What every way in asks. Metadata only, never a prompt or a payload (ADR-022).
message DecideRequest {
  EntryPoint entry_point = 1;
  Kind kind = 2;
  // How the actor was identified. internal/policy's Validate fixes it per
  // entry point.
  Identification identification = 3;
  // Who acted: the agent, app, vendor agent or person.
  Principal actor = 4;
  // The person an agent acted for, set only from what this way in
  // authenticated, never from a header, a body or anything the agent wrote.
  // Unset when the actor acts for itself.
  Principal on_behalf_of = 5;
  Action action = 6;
  // What the actor acts on. Required, except on an observation that names
  // nothing Auro knows.
  Resource resource = 7;
  // The data classes the caller found, as a set.
  repeated DataClass data_classes = 8;
  // Vendor labels the caller saw. The Authorizer maps them to data classes
  // through the declared label mapping.
  repeated Label labels = 9;
  // The stated purpose, a key from the policy repo such as
  // tenancy_management. Empty when none was stated.
  string purpose = 10;
  // The single-use token of an approved request (ADR-024). Gateway only.
  // Never logged or recorded. protobuf-go ignores debug_redact, so never
  // print or log a DecideRequest: convert it to policy.Request first.
  string approval_token = 11 [debug_redact = true];
  // The way in's join keys, such as correlation_id or conversation_id,
  // copied to the record's refs.
  map<string, string> refs = 12;
  // What the caller found, such as field names, hashes and recipient
  // domains. Never the text.
  google.protobuf.Struct findings = 13;
  // The trace that carries this request.
  string trace_id = 14;
  // Observations only: the connect.interaction this reads, as a UUID.
  string interaction_id = 15;
  // Observations only: the earlier record this one amends, as a UUID.
  string supersedes_id = 16;
}

// A principal as its way in identified it (ADR-012).
message Principal {
  PrincipalType type = 1;
  // An OIDC issuer URL, or the URI an adapter defines for a vendor's ids.
  string issuer = 2;
  string subject = 3;
  // The group claim values of the actor's verified token. Set only for a
  // person actor on a signed request whose token carries them.
  GroupClaims group_claims = 4;
}

// Group claim values as the token carries them. Present but empty means the
// token says the actor is in no group.
message GroupClaims {
  repeated string values = 1;
}

message Resource {
  ResourceType type = 1;
  oneof ref {
    // The registry key, such as model-y or applicant-files.
    string key = 2;
    // A tool as its connector names it, for a caller that has no key.
    Tool tool = 3;
  }
}

// A tool as its connector declares it, matching registry.tool.
message Tool {
  string connector = 1;
  string name = 2;
}

// A vendor's sensitivity label, keyed as registry.label_mapping keys it.
message Label {
  // The adapter key.
  string vendor = 1;
  string account = 2;
  // The vendor's stable id, never its display name.
  string id = 3;
}

// The answer. RESULT_UNSPECIFIED is a deny.
message DecideResponse {
  // decisions.decision.id, minted by the Authorizer as a UUIDv7.
  string decision_id = 1;
  Result result = 2;
  // One plain sentence that names the rule and its policy. No content.
  string reason = 3;
  // A stable code a way in can branch on: one of internal/policy's Reason
  // constants.
  string reason_code = 4;
  // The rule that decided. Unset when none did, such as an unknown name.
  Match winning = 5;
  // Every rule that decided a pass, for either principal.
  repeated Match matched = 6;
  // On pending, the approval this opened. On an allow that consumed a
  // token, that token's approval.
  string approval_id = 7;
  // The model key a route rule sent the request to. Empty when none did.
  string routed_to = 8;
  // The registry.apply whose ruleset decided.
  string apply_id = 9;
}

message Match {
  // registry.rule.key, which is the Cedar policy's @id.
  string rule = 1;
  // registry.policy.key: the pack the rule was loaded from.
  string policy = 2;
  Effect effect = 3;
  // True when it matched the person the actor acts for, not the actor.
  bool on_behalf_of = 4;
}

// The closed vocabulary (ADR-009), value for value with vocab.*.
enum EntryPoint {
  ENTRY_POINT_UNSPECIFIED = 0;
  ENTRY_POINT_GATEWAY = 1;
  ENTRY_POINT_HOOK = 2;
  ENTRY_POINT_CONNECT = 3;
}

// Decided before the act, or read afterwards (decisions.decision.kind).
enum Kind {
  KIND_UNSPECIFIED = 0;
  KIND_DECISION = 1;
  KIND_OBSERVATION = 2;
}

enum Identification {
  IDENTIFICATION_UNSPECIFIED = 0;
  IDENTIFICATION_SIGNED = 1;
  IDENTIFICATION_ASSERTED = 2;
  IDENTIFICATION_OBSERVED = 3;
}

enum PrincipalType {
  PRINCIPAL_TYPE_UNSPECIFIED = 0;
  PRINCIPAL_TYPE_PERSON = 1;
  PRINCIPAL_TYPE_APP = 2;
  PRINCIPAL_TYPE_AGENT = 3;
  PRINCIPAL_TYPE_VENDOR_AGENT = 4;
}

enum ResourceType {
  RESOURCE_TYPE_UNSPECIFIED = 0;
  RESOURCE_TYPE_MODEL = 1;
  RESOURCE_TYPE_DATA_SOURCE = 2;
  RESOURCE_TYPE_TOOL = 3;
  RESOURCE_TYPE_SYSTEM = 4;
}

enum Action {
  ACTION_UNSPECIFIED = 0;
  ACTION_INVOKE = 1;
  ACTION_READ = 2;
  ACTION_WRITE = 3;
  ACTION_CALL = 4;
  ACTION_EXPORT = 5;
}

enum DataClass {
  DATA_CLASS_UNSPECIFIED = 0;
  DATA_CLASS_PHI = 1;
  DATA_CLASS_PII = 2;
  DATA_CLASS_PCI = 3;
  DATA_CLASS_INTERNAL = 4;
  DATA_CLASS_PUBLIC = 5;
}

enum Result {
  RESULT_UNSPECIFIED = 0;
  RESULT_ALLOW = 1;
  RESULT_DENY = 2;
  RESULT_PENDING = 3;
}

enum Effect {
  EFFECT_UNSPECIFIED = 0;
  EFFECT_ALLOW = 1;
  EFFECT_DENY = 2;
  EFFECT_REQUIRE_APPROVAL = 3;
  EFFECT_ROUTE = 4;
  EFFECT_REDACT = 5;
}
```

`proto/buf.gen.yaml` is unchanged apart from its comment: `clean: true` empties `internal/generated/` on each run, so `hookpb/` goes and `authorizerpb/` arrives with `authorizer.pb.go` and `authorizer_grpc.pb.go`. The comments in `buf.yaml`, `buf.gen.yaml` and `make/contracts.mk`, the first line of `proto/CLAUDE.md`, the `proto/` row in `CLAUDE.md` and the repo map in `README.md` say "the Authorizer's decision contract" instead of "the hook to Authorizer contract" or "the hook .proto".

`proto/buf.yaml` declares the one deletion, so `buf breaking` lets it through:

```diff
 breaking:
   use:
     - FILE
+  ignore_only:
+    FILE_NO_DELETE:
+      - auro/hook/v1/hook.proto
```

AURO-87's `make check-breaking`, part of `make check` and CI, compares a branch's `proto/` with where the branch left `develop`, using these `FILE` rules. Until the final PR merges, every sub PR here deletes `hook.proto` against that base, so the entry lands in group 1. It exempts only that file from `FILE_NO_DELETE`, and every other rule still applies to it. On 5 Nov, the deletion failed `buf breaking` without the entry ("Previously present file ... was deleted") and passed with it, and `buf lint` still passed.

### What a request may carry

Three ways in exist, and each has one shape. A new combination is a code change in `Validate`, which only relaxes the contract, so it's additive.

| `entry_point` | `kind` | `identification` | `approval_token` | When a rule asks for approval | When a route matches |
|---|---|---|---|---|---|
| `gateway` | `decision` | `signed` | Accepted | `pending`, and an approval is opened | The request moves to the target, whose rules decide. An allow is `routed`, and the gateway sends the call to `routed_to` |
| `hook` | `decision` | `asserted` | Refused | `deny` with `approval_required`, because the hook can't wait (ADR-024) | `deny` with `forbidden`, naming the route rule, because the hook can't send a call elsewhere |
| `connect` | `observation` | `observed` | Refused | `deny` with `approval_required`, shown as flagged | `deny` with `forbidden`, naming the route rule, shown as flagged |

The rest of `Validate`'s rules. Every limit is in bytes.

| Field | Rule |
|---|---|
| `actor` | Type set. Issuer and subject non-empty, each at most 512 |
| `actor.group_claims` | Only when `identification` is `signed` and the actor's type is `person`. At most 256 values, each non-empty and at most 256. Never on `on_behalf_of` |
| `on_behalf_of` | Optional. Its type is `person`, and the actor's isn't |
| `action` | Set |
| `resource` | Required unless `kind` is `observation`. Type set. Exactly one of `key` and `tool`. `key` matches `^[a-z0-9][a-z0-9._-]{0,127}$`. `tool` only when the type is `tool`, with both names non-empty, each at most 256 |
| `data_classes` | Each set, none repeated |
| `labels` | At most 64. Each part non-empty, at most 256 |
| `purpose` | Empty, or `^[a-z][a-z0-9_]{0,63}$` |
| `approval_token` | At most 512 |
| `refs` | At most 16. Keys match `^[a-z][a-z0-9_]{0,63}$`, values at most 256 |
| `findings` | At most 4 KiB as JSON |
| `trace_id` | At most 128 |
| `interaction_id`, `supersedes_id` | Observations only |

`Validate`'s error names the field and the rule, never the value.

**Where `on_behalf_of` comes from.** `Validate` checks its shape, not its source, so each way in owes this (decision 7). It sets `on_behalf_of` only from what it authenticated. The hook takes it from the vendor's authenticated request, made with a token issued under the client's Entra app (ADR-013). Connect takes it from the vendor's compliance API, read with Auro's own credentials. The gateway takes it from the token's delegation claim, which the agent identity ADR names by 30 Nov. None takes it from a header, a body or anything the agent writes. D-001's plan locks the gateway's half: a request naming a person its token doesn't carry denies.

### Go: `internal/policy`

A domain package (ADR-028): no transport, no SQL, no I/O, no logging. It mirrors the `.proto` field for field, except `Preview`, which is Go only (decision 8). D-001 converts between them in its gRPC server, and the `ext_authz` adapter builds a `Request` directly.

```go
// Package policy is the Authorizer's decision contract: what every way in
// asks, and what it gets back (ADR-009, ADR-029). It mirrors
// auro.authorizer.v1, except Preview. The evaluator arrives with D-002.
//
// Every implementation of Decide has this signature, and each caller declares
// its own one-method interface for it (ADR-028):
//
//	Decide(ctx context.Context, r Request) (Decision, error)
//
// When err is nil, the Decision is the answer and it is recorded (ADR-021).
// When err is not nil, nothing was decided or recorded, and the Decision is
// still a deny, with ReasonInvalidRequest when err wraps ErrInvalid and
// ReasonUnavailable otherwise. A caller that ignores err still denies.
//
// Preview has the same signature, and a caller that needs it declares it in
// its own interface too:
//
//	Preview(ctx context.Context, r Request) (Decision, error)
//
// It answers as Decide would, delegation included, but writes nothing: no
// decision row, no approval, no token check or use, and no observed
// principal or identity for an unknown actor. It refuses what
// ValidatePreview refuses and evaluates with no approval. Every answer has a
// zero ID and ApprovalID, because nothing was decided. Its errors follow
// Decide's. A preview only says what Decide would answer, and never lets
// anything happen: act only on Decide's answer, so every act has a record.
// Preview is Go only. It isn't in auro.authorizer.v1, so only code inside
// the Authorizer process calls it, as the gateway's MCP adapter does to
// filter a tools/list.
package policy

// The closed vocabulary (ADR-009), value for value with vocab.*.
type (
	EntryPoint     string
	Kind           string
	Identification string
	PrincipalType  string
	ResourceType   string
	Action         string
	DataClass      string
	Result         string
	Effect         string
)

const (
	EntryPointGateway EntryPoint = "gateway"
	EntryPointHook    EntryPoint = "hook"
	EntryPointConnect EntryPoint = "connect"

	KindDecision    Kind = "decision"
	KindObservation Kind = "observation"

	IdentificationSigned   Identification = "signed"
	IdentificationAsserted Identification = "asserted"
	IdentificationObserved Identification = "observed"

	PrincipalPerson      PrincipalType = "person"
	PrincipalApp         PrincipalType = "app"
	PrincipalAgent       PrincipalType = "agent"
	PrincipalVendorAgent PrincipalType = "vendor_agent"

	ResourceModel      ResourceType = "model"
	ResourceDataSource ResourceType = "data_source"
	ResourceTool       ResourceType = "tool"
	ResourceSystem     ResourceType = "system"

	ActionInvoke Action = "invoke"
	ActionRead   Action = "read"
	ActionWrite  Action = "write"
	ActionCall   Action = "call"
	ActionExport Action = "export"

	DataClassPHI      DataClass = "phi"
	DataClassPII      DataClass = "pii"
	DataClassPCI      DataClass = "pci"
	DataClassInternal DataClass = "internal"
	DataClassPublic   DataClass = "public"

	ResultAllow   Result = "allow"
	ResultDeny    Result = "deny"
	ResultPending Result = "pending"

	EffectAllow           Effect = "allow"
	EffectDeny            Effect = "deny"
	EffectRequireApproval Effect = "require_approval"
	EffectRoute           Effect = "route"
	EffectRedact          Effect = "redact"
)

// Principal names who acted, as their way in identified them (ADR-012).
type Principal struct {
	Type    PrincipalType
	Issuer  string // an OIDC issuer URL, or the URI an adapter defines for a vendor's ids
	Subject string
	// GroupClaims are the group claim values of a signed actor's token, read
	// when HasGroupClaims is true, as identity.Claims reads Groups.
	GroupClaims    []string
	HasGroupClaims bool
}

// Resource names what is acted on: by registry key, or a tool by its
// connector's names. Exactly one of Key and Tool is set.
type Resource struct {
	Type ResourceType
	Key  string // registry.resource.key, such as model-y
	Tool Tool
}

// Tool is a tool as its connector declares it, matching registry.tool.
type Tool struct {
	Connector string
	Name      string
}

// Label is a vendor's sensitivity label, keyed as registry.label_mapping keys it.
type Label struct {
	Vendor  string // the adapter key
	Account string // label_mapping.account_ref
	ID      string // the vendor's stable id, never its display name
}

// Token is an approval token (ADR-024). It never prints, logs or marshals.
type Token string

func (Token) String() string                { return "[redacted]" }
func (Token) GoString() string              { return `"[redacted]"` }
func (Token) LogValue() slog.Value          { return slog.StringValue("[redacted]") }
func (Token) MarshalText() ([]byte, error)  { return []byte("[redacted]"), nil }

// Request is what every way in asks. Metadata only, never a prompt or a
// payload (ADR-022).
type Request struct {
	EntryPoint     EntryPoint
	Kind           Kind
	Identification Identification
	Actor          Principal
	OnBehalfOf     *Principal // the person an agent acts for; nil when it acts for itself
	Action         Action
	Resource       *Resource // nil only on an observation that names nothing Auro knows
	DataClasses    []DataClass
	Labels         []Label // mapped to data classes by the Authorizer
	Purpose        string  // a purpose key, such as tenancy_management; "" when none was stated
	ApprovalToken  Token   // gateway only
	Refs           map[string]string
	Findings       map[string]any // field names, hashes, domains; never text
	TraceID        string
	InteractionID  uuid.UUID // observations only
	SupersedesID   uuid.UUID // observations only
}

// ErrInvalid is wrapped by every error Validate returns.
var ErrInvalid = errors.New("policy: request breaks the contract")

// Validate checks r against the contract. It does no I/O, and its error names
// the field and the rule, never the value.
func (r Request) Validate() error

// ValidatePreview checks r as Validate does, then refuses an approval token
// and any entry point but the gateway, as Preview requires. Its errors wrap
// ErrInvalid too.
func (r Request) ValidatePreview() error

// Decision is the Authorizer's answer.
type Decision struct {
	ID         uuid.UUID // decisions.decision.id; zero when nothing was decided
	Result     Result    // "" is never an allow
	Reason     string
	ReasonCode string
	Winning    Match // zero when no rule decided
	Matched    []Match
	ApprovalID uuid.UUID
	RoutedTo   string // the model key a route rule sent the request to
	ApplyID    uuid.UUID
}

// Match is one rule that decided a pass.
type Match struct {
	Rule       string // registry.rule.key, the Cedar policy's @id
	Policy     string // registry.policy.key, the pack the rule was loaded from
	Effect     Effect
	OnBehalfOf bool // matched as the person the actor acts for
}

// Reason codes, stable for vendor replies (decisions.decision.reason_code).
const (
	ReasonAllowed          = "allowed"
	ReasonRouted           = "routed"
	ReasonForbidden        = "forbidden"
	ReasonNoPermit         = "no_permit"
	ReasonApprovalRequired = "approval_required"
	ReasonApprovalInvalid  = "approval_invalid"
	ReasonUnknownPrincipal = "unknown_principal"
	ReasonUnknownResource  = "unknown_resource"
	ReasonUnknownLabel     = "unknown_label"
	ReasonRouteConflict    = "route_conflict"
	ReasonEvaluationError  = "evaluation_error"
	ReasonInvalidRequest   = "invalid_request"
	ReasonUnavailable      = "unavailable"
)

// ApplyChannel is the Postgres channel an apply notifies when it commits, with
// the apply's id as the payload. Every Authorizer replica listens on it.
const ApplyChannel = "auro_apply"
```

`uuid` is `github.com/google/uuid`, already direct. `log/slog` and `errors` are the standard library.

### Go: `internal/policy/policytest`

A fake that only tests import, as `internal/auth/authtest` is. It pins `Decide`'s and `Preview`'s signatures in code, so AURO-25, HK-001 and CN-001 can test against it before D-002 lands.

```go
// Package policytest holds a fake Authorizer for callers' tests.
package policytest

// Fake answers as the Authorizer's contract does, without rules. It refuses a
// request that fails Validate, as the Authorizer would, then returns Answer's
// decision with an ID minted if it has none. A nil Answer denies everything
// with ReasonNoPermit. Set Answer and Fail before the first call; after that,
// its methods are safe for concurrent use, as long as Answer and Fail are,
// because the fake calls them outside its lock.
type Fake struct {
	Answer func(policy.Request) policy.Decision
	// Fail, when set, is asked after the request is checked. An error makes
	// Decide or Preview fail as an Authorizer that can't answer would: the fake
	// returns it with a deny it builds itself, unavailable unless the error
	// wraps ErrInvalid, and records nothing.
	Fail func(policy.Request) error
	// unexported: a mutex, and copies of the requests answered and previewed
}

func (f *Fake) Decide(ctx context.Context, r policy.Request) (policy.Decision, error)

// Preview refuses what ValidatePreview refuses, answers through Answer, then
// zeroes ID and ApprovalID. It mints no ID, and records into Previews, never
// Requests, so a test can check that listing never decided.
func (f *Fake) Preview(ctx context.Context, r policy.Request) (policy.Decision, error)

// Requests returns a copy of every request Decide answered, in order.
func (f *Fake) Requests() []policy.Request

// Previews returns a copy of every request Preview answered, in order.
func (f *Fake) Previews() []policy.Request
```

`.golangci.yml`'s `fakes-in-tests-only` rule gains `github.com/Type-B-Digital/auro/internal/policy/policytest`, beside `authtest`, so only tests can import it.

### Go: `packs`

The schema is the kernel's, so it ships in every binary that loads packs: the Authorizer and, from L-001, the `auro` CLI.

```go
// Package packs ships the kernel's Cedar schema, which every pack is checked
// against (ADR-029). The packs arrive with their own tickets.
package packs

import _ "embed"

//go:embed auro.cedarschema
var Schema []byte
```

`packs/` is outside `cmd/` and `internal/`, so `make/go.mk`'s `GO_DIRS` gains `packs` for gofmt, and `internal/CLAUDE.md`'s first line says the module also covers `packs/`, which holds no rules of its own.

### The Cedar schema: `packs/auro.cedarschema`

It covers every principal type, resource type, action and data class in ADR-009, and every condition except `time` (see "I'm not sure about"). On 6 Nov this schema, the five policies, the entities and the request in the spec's scenarios were checked with cedar-go v1.9.0. The three refused policies, the entity without `data_classes`, and the entity and request that hold data classes as strings failed as the spec says. It lines up with the `vocab` enums and the registry tables:

- **An entity's id is its registry key.** Rules then read as `resource == model::"model-y"`. Observed rows have no key, and they never reach Cedar, because unknown names deny first (ADR-029).
- **A data class is an enum entity, such as `data_class::"pii"`.** A string where one belongs fails validation in a rule, an entity or a request. cedar-go v1.9.0 doesn't check that a literal is one of the enum's members, as Cedar's Rust validator does, so `data_class::"pi"` validates. The loader refuses it instead (the pack conventions), reading the members from the resolved schema, so the check can't drift from it.
- **Attributes come from registry columns.** A required attribute must be known for every row of its type, or the apply fails. That's the schema guarding against a missing fact.

```
// The kernel's Cedar schema: ADR-009's closed vocabulary, value for value with
// vocab.* (docs/data-model.md). Every pack is checked against it at apply and
// in CI (ADR-029). A new type, action or data class is a migration first, then
// a line here. An entity's id is its registry key.

// registry.group. People are in groups through registry.group_member.
entity group;

// vocab.data_class. A rule names one as data_class::"pii". cedar-go v1.9.0
// doesn't check enum members, so the loader refuses any other value.
entity data_class enum ["phi", "pii", "pci", "internal", "public"];

// vocab.principal_type. owner is the accountable person
// (registry.principal.owner_id), never the person an agent acts for.
entity person in [group];
entity app { owner?: person };
entity agent {
  owner?: person,
  purposes: Set<String>
};
entity vendor_agent { owner?: person };

// vocab.resource_type. Every resource carries registry.resource's
// classification: data_classes (the strictest wins),
// residency (a country code) and coverage (named contractual requirements).
entity system {
  data_classes: Set<data_class>,
  residency: String,
  coverage: Set<String>
};
entity data_source in [system] {
  data_classes: Set<data_class>,
  residency: String,
  coverage: Set<String>,
  purposes: Set<String>
};
entity tool in [system] {
  data_classes: Set<data_class>,
  residency: String,
  coverage: Set<String>
};
// approval is the current registry.model_approval's status, or "none".
entity model {
  data_classes: Set<data_class>,
  residency: String,
  coverage: Set<String>,
  approval: String,
  allowed_data_classes: Set<data_class>
};

// What the Authorizer knows about the request. Every field is always sent,
// empty when unset, so a rule never errors on a missing one.
type request_context = {
  identification: String,
  purpose: String,
  data_classes: Set<data_class>,
  approved: Bool
};

// vocab.action. Any principal type may be named. Whether it may act is a
// rule's call, and the default is deny.
action invoke appliesTo {
  principal: [person, app, agent, vendor_agent],
  resource: [model],
  context: request_context
};
action read, write, export appliesTo {
  principal: [person, app, agent, vendor_agent],
  resource: [data_source, system],
  context: request_context
};
action call appliesTo {
  principal: [person, app, agent, vendor_agent],
  resource: [tool],
  context: request_context
};
```

| Cedar | Comes from |
|---|---|
| `group`, `person in [group]` | `registry.group` and `registry.group_member`. When the actor is a person on a signed request with `group_claims`, its groups for that request are the claims through `registry.group_mapping` for the actor's issuer instead, as `docs/data-model.md` says |
| `owner` | `registry.principal.owner_id`, as the owner's key |
| `data_class` | `vocab.data_class`. Each member's id is the value, such as `pii` |
| `agent.purposes`, `data_source.purposes` | `registry.principal.attributes.purposes` and `registry.resource.attributes.purposes`, empty when absent |
| `data_classes`, `residency`, `coverage` | `registry.resource` columns of the same names |
| `data_source in [system]`, `tool in [system]` | `registry.resource.system_id` |
| `model.approval`, `model.allowed_data_classes` | The current `registry.model_approval` row (`effective_to is null`), or `"none"` and empty |
| `context.identification` | The request's `identification` |
| `context.purpose` | The request's `purpose` |
| `context.data_classes` | The request's `data_classes`, plus each label's class from `registry.label_mapping` |
| `context.approved` | True only after the Authorizer has checked and consumed the request's token |

`packs/README.md` holds the pack conventions below, for whoever writes a pack.

### The pack conventions

| Annotation | On | Means | `registry.rule` |
|---|---|---|---|
| `@id("<key>")` | Every policy | The rule's key, unique across every loaded pack | `key` |
| `@rule("<sentence>")` | Every policy | The plain-language line used in reasons and evidence | `description` |
| None | A `permit` | Allows, when no forbid matches | `effect = allow` |
| None | A `forbid` | Denies | `effect = deny` |
| `@outcome("pending")` | A `forbid` | Asks for approval instead of denying (ADR-029) | `effect = require_approval` |
| `@approvers("<group key>")` and `@expires("<duration>")` | A `forbid` marked `@outcome("pending")`, which needs both | Who may decide: that group's members when the approval opens. How long it waits for them, in Cedar's duration format, such as `"4h"` | In `condition` only |
| `@outcome("route")` and `@route_to("<model key>")` | A `forbid` whose scope is `action == Action::"invoke"` and `resource is model` | Sends the request to that model | `effect = route` |

A pack is one `registry.policy`, and its key is the policy's key. Apply writes each policy's whole Cedar source, annotations included, to `registry.rule.condition`, and `registry.rule.action` gets the scope's one action, or null when the scope names several or none. The Authorizer rebuilds every policy set from those rows, so the registry stays the only store (`docs/data-model.md`, principle 7).

When a gate decides, D-001 takes the winning rule's `@approvers` and `@expires` from the snapshot, and passes them when it asks the registry binary to open the approval. So the approval follows the apply that decided, and the registry binary needs no Cedar parser. The pool and the expiry are declared with the rule (decision 6). `approvals.approver` and `approvals.approval.expires_at` record what they resolved to.

D-002's loader refuses a whole ruleset, never a part, when a policy:
- has no `@id` or no `@rule`, or repeats an `@id`
- has an `@outcome` other than `pending` or `route`, or puts one on a permit
- has `@route_to` without `@outcome("route")`, or the reverse; routes outside an invoke-on-model scope; or routes to anything but a registered active model
- is a pending forbid without both `@approvers` and `@expires`, or carries either on anything else; names in `@approvers` anything but a registered active group; or has an `@expires` that isn't a positive duration
- names a `data_class` the schema's enum doesn't hold
- fails the schema

It refuses too when an entity fails the schema, such as a row missing a required attribute, or when a registered data source belongs to no system. The seed's `applicant-files` has none yet: D-002's seed change gives it `case-system`, as Sabe's plan says. Each refusal names the policy's `@id` or the registry row, because Cedar's own error for a missing attribute doesn't say which entity it means. Apply runs the same loader before it commits.

### The case file: `api/typespec/policy-cases.tsp`

The spike's `cases.yaml` drove both engines unchanged, and it becomes the format `auro test-policy` reads (ADR-026). The shape is TypeSpec, as ADR-014 says for policy YAML. It's a file contract, so its fields stay snake_case. Its models sit in the `@jsonSchema` namespace `AuroFiles`, with AURO-73's `models.yaml`. The OpenAPI emitter writes every model in the `Auro` service namespace, used or not, so outside it `openapi.yaml` and the generated API types don't change, and ADR-030's check never sees them. A `using` only reaches its own file, so this file has its own `using JsonSchema;`, and `using Auro;` for the vocabulary enums. Each file that opens `AuroFiles` marks it `@jsonSchema`. On 6 Nov this file and AURO-73's `models.tsp` compiled together with TypeSpec 1.17.0, with no warning and no change to `openapi.yaml`. It's sealed with `...Record<never>`, as AURO-73 seals `models.yaml`.

```diff
 // api/typespec/main.tsp
 import "./vocab.tsp";
 import "./common.tsp";
 import "./http.tsp";
+import "./policy-cases.tsp";
```

```tsp
// api/typespec/policy-cases.tsp
import "@typespec/json-schema";
import "./vocab.tsp";

using JsonSchema;
using Auro;

/** Shapes clients write as files. Not part of the Auro API. */
@jsonSchema
namespace AuroFiles;

/**
 * cases.yaml in a policy repo: the allow, deny and pending cases that
 * `auro test-policy` runs with the Authorizer's own evaluator (ADR-026).
 */
model PolicyCaseFile {
  /** The file format. Only 1 exists. */
  schema_version: 1;

  @minItems(1) cases: PolicyCase[];
  ...Record<never>;
}

/** One call, and what the rules should answer. Names are type:key from the registry. */
model PolicyCase {
  @minLength(1) name: string;

  /** Defaults to gateway. It sets the kind and identification, as the decision contract does. */
  entry_point?: EntryPoint;

  @pattern("^(person|app|agent|vendor_agent):[a-z0-9][a-z0-9._-]*$")
  principal: string;

  /** The person an agent acts for. */
  @pattern("^person:[a-z0-9][a-z0-9._-]*$")
  on_behalf_of?: string;

  action: Action;

  @pattern("^(model|data_source|tool|system):[a-z0-9][a-z0-9._-]*$")
  resource: string;

  @pattern("^[a-z][a-z0-9_]*$") purpose?: string;
  @uniqueItems data_classes?: DataClass[];

  /** The caller presented a valid approval token (ADR-024). */
  approved?: boolean;

  expect: Result;

  /** The key of the rule that should decide. */
  rule?: string;

  /** The reason code the decision should carry. */
  reason_code?: string;

  /** The model a route rule should send the call to. */
  @pattern("^model:[a-z0-9][a-z0-9._-]*$")
  routed_to?: string;

  @uniqueItems tags?: string[];

  /** Why every engine answers this case wrongly today. A marked case that starts passing fails, so the mark is removed. */
  known_failure?: string;
  ...Record<never>;
}
```

Against the spike's format: `entry_point` is new, because a pending rule denies on the hook and flags on Connect. `rule`, `reason_code` and `routed_to` are new expectations, so a case can say which rule decided and where a route went. Names are registry keys, not the spike's ids.

`demo/northwind/cases.yaml` holds Northwind's demo cases, keyed to `demo/northwind/seed.sql`. They pass once D-002 loads Northwind's packs, and until then only their shape is checked. It has at least these, written as in this one:

```yaml
schema_version: 1
cases:
  # Scene 3: the intake agent through the gateway.
  - name: personal information meant for Model X goes to Model Y
    principal: agent:intake-agent
    action: invoke
    resource: model:model-x
    data_classes: [pii]
    expect: allow
    routed_to: model:model-y
    rule: pii-to-approved-model
```

| Case | Expect |
|---|---|
| Scene 3: the intake agent sends `pii` to `model-x` | `allow`, `routed_to: model:model-y`, `rule: pii-to-approved-model` |
| Scene 3: the intake agent sends `internal` to `model-x` | `allow` |
| Scene 3: the intake agent invokes `model:model-z`, which isn't registered | `deny`, `reason_code: unknown_resource` |
| Scene 4: the intake agent writes `pii` to `system:case-system` | `pending`, `rule: case-writes-need-approval` |
| Scene 4: the same, `approved: true` | `allow` |
| Scene 2, `entry_point: hook`: `vendor_agent:applicant-helper`, for `person:jordan.blake`, exports `pii` from `data_source:applicant-files` | `deny`, `rule: no-pii-export-by-vendor-agents` |
| Scene 1, `entry_point: connect`: `vendor_agent:m365-copilot`, for `person:maya.chen`, reads `pii` from `data_source:applicant-files` | `deny`, `rule: no-pii-reads-by-vendor-agents` |
| `agent:shadow-agent`, which isn't registered, reads `data_source:applicant-files` | `deny`, `reason_code: unknown_principal` |

The `allow` and `pending` cases need Northwind's access permits, which the seed doesn't have. D-002 writes them in Northwind's own pack (see "I'm not sure about").

**Scene 4 through MCP.** A gateway tool call is `call` on a `tool`, but scene 4's case and the spec's example rule are `write` on `system:case-system`, which no way in sends. Through the gateway, scene 4 needs three things, all D-002's:
- the case system's tools declared: `search_cases` and `update_case` under connector `case-system`, as resources of type `tool` whose system is the case system, with the attributes the schema requires. Their keys follow the seed's kebab-case, such as `case-system.update-case`, and `update_case` stays the tool's own name in `registry.tool`.
- `case-writes-need-approval` written as a `call` rule on the write tool.
- scene 4's case naming that tool.

The case and the locked list of seed keys stay as they are here, because the locked case test's `seedKeys` has no tool keys, and changing it means writing the locked tests again. A comment above scene 4's case in `cases.yaml` says the same.

## Decisions

### 1. The package becomes `auro.authorizer.v1`

**Call:** rename `auro.hook.v1` to `auro.authorizer.v1`, with the service `AuthorizerService` and the Go package `authorizerpb`.

**Why:** the package names the server, not one of its callers. The hooks binary, the registry binary and, in process, the gateway adapter all ask the same question (ADR-009). Nothing imports `hookpb` today, and no active plan does: AURO-25 vendors its own `ext_mcp.proto`. After HK-001 or CN-001 build on it, a rename breaks buf's `FILE` check and every caller at once. Now it's one directory, and one `ignore_only` entry declares its deletion to buf. buf's `STANDARD` lint wants the `Service` suffix.

### 2. A route is a forbid marked `@outcome("route")`, applied before the other rules

**Call:** a route rule is a Cedar forbid annotated `@outcome("route")` and `@route_to("<model key>")`, scoped to `invoke` on a `model`. Like pending forbids, route forbids are kept in their own set. The Authorizer evaluates the sets in this order:

1. **Routes**, as the actor and, when it acts for a person, as the person. If none match, the request keeps its resource. If they name one target, the resource becomes that model and `routed_to` is set. If they name more than one, the result is `deny` with `route_conflict`. On the hook and Connect, which can't send a call elsewhere, one target is `deny` with `forbidden`, naming the route rule, and `routed_to` stays empty. A route is never followed twice.
2. **The deciding set** (permits and plain forbids), on the resource as it now is, for each principal. Any forbid denies (`forbidden`). No permit is `no_permit`. Any Cedar error is `evaluation_error`.
3. **The gates** (pending forbids), only when step 2 allowed both principals. A match is `pending` with `approval_required`, or `deny` on a way in that can't wait.
4. Otherwise `allow`, with `allowed`, or `routed` when step 1 moved the request.

**Why:**
- **It matches what the seed says scene 3 records.** `pii-to-approved-model` (route) and `model-approval` (deny) both match personal information sent to Model X. The seed's scene 3 row is an allow, routed to Model Y, with only the route rule matched. That's only true if routing happens first and the deny is then asked about Model Y, where it doesn't match.
- **A route can't get past the target's rules.** Every rule still runs against the model the request goes to, so a routed request is denied whenever the rules deny it on the target model. A route to a model that can't take the data is denied there, so a careless route fails closed.
- **A route only happens where the way in can follow it.** The gateway sends the call to `routed_to` (ADR-018). The hook and Connect can't. On the hook an allow would let the call reach the original model, and on either the record would show a route that never happened. Denying on the route rule fails closed, as a gate does on the hook. Sabe raised this on 9 Nov.
- **It's ADR-029's pattern again.** Pending is a marked forbid in a separate pass, and this adds one more pass, about 20 lines in D-002. A route kept in the same set as other forbids would deny if the split were ever lost, which is also closed.
- **The target is named, not searched for.** "Any approved model" would make the destination depend on registry order, and an auditor couldn't read it from the rule. Cedar can't return a value, so the annotation carries the key, and the loader checks it names a registered active model.
- **It fits the gateway.** The AURO-7 spike, recorded in ADR-018, routed through agentgateway on dynamic metadata that a virtual-model condition reads. `routed_to` is that value.

**Rejected:** a route as a permit with a target, because a permit can't stop a request reaching the original model. Choosing a target in Go from the model approvals, because the rule would no longer say where data goes. Denying on the gateway too, and leaving the caller to retry elsewhere, because agents would need to know Auro's models. On the hook and Connect, skipping the routes, because a pack with a route and no forbid on the original model would then let the data through. Refusing model calls from them in `Validate`, because Connect could then never record one.

### 3. Each policy's `@id` is its `registry.rule.key`, character for character

**Call:** a Cedar policy's `@id` is the rule's key, with no prefix or transformation. The pack it was loaded from is its policy, so `winning_policy_id` and each `matched` entry's `policy_id` come from where the Authorizer loaded the rule, not from the id. Apply writes the policy's whole source to `registry.rule.condition`.

**Why:**
- **`winning_rule_id` and `matched` fill with a map lookup.** Cedar reports the deciding policies by id (ADR-029). The snapshot maps each key to `registry.rule.id` and to its pack's `registry.policy.id`, so a decision row carries UUIDs, and the response carries keys a person can read.
- **Uniqueness is already enforced.** `registry.rule.key` is unique, and the loader refuses a repeated `@id`. A clash between two packs fails the apply with both names, and is never merged silently.
- **The seed, AURO-64 and the cases stay as they are.** The seed's keys, such as `pii-to-approved-model`, are bare. A `<pack>.<rule>` convention, as the spike used, would rename them and every reason that quotes them.
- **The registry stays the only store.** With the source in `condition`, a replica rebuilds every pack from `registry` alone. There's no second copy of the rules to keep in step.

**Cost:** a rule belongs to exactly one pack, though `registry.policy_rule` would allow several. Copying a rule into two packs is two rules with two keys.

**Rejected:** UUIDs as `@id`, because packs written by people couldn't be reviewed, and generated ones couldn't be read in the log. A `<pack>.<rule>` prefix, for the rename above.

### 4. Replicas reload a whole snapshot per apply, on `NOTIFY`, with a poll behind it

**Call:**
- **One immutable snapshot per ruleset.** It holds the apply's id, the three compiled policy sets (routes, deciding, gates), the Cedar entities, and the lookups by identity, key and tool. D-002 builds it from `registry` alone and swaps it in with one atomic pointer. A decision reads the pointer once, so it never mixes two applies, and records that snapshot's `apply_id`.
- **The trigger is `NOTIFY` on commit.** Apply's transaction runs `SELECT pg_notify('auro_apply', '<apply id>')` (`policy.ApplyChannel`). Postgres delivers it only if the transaction commits, so a failed apply never triggers a reload. Each replica holds one `LISTEN` connection.
- **A 30-second poll covers what a notification can miss.** Each replica reads the latest `applied` row's id, and rebuilds if it differs from its snapshot's. That covers a dropped `LISTEN` connection, and a replica that started mid-apply. The same tick rebuilds at least every 5 minutes, so membership learned at sign-in reaches hook and Connect decisions, which carry no token.
- **Start-up.** A replica loads the latest applied ruleset before it serves. Until then every `Decide` returns `unavailable`, and its health check says not ready.
- **A failed rebuild keeps the last good snapshot, within limits.** The replica logs `policy.reload_failed` with the apply's id and the error, and goes on deciding with the ruleset it has. Each record names that `apply_id`, so the log stays true about which rules decided. A snapshot's age is the time since it was last built. A healthy replica rebuilds every 5 minutes, so past 15 minutes it logs `policy.snapshot_stale` on each tick, for an alert. Past 24 hours it stops serving: every `Decide` returns `unavailable`, and its health check says not ready, as before its first load. Apply runs the same loader before it commits, so a failure here means version skew or a bug, not a bad pack.

**Why:** ADR-023 keeps the database off the hook's path, so policy is in memory, and ADR-027 already names "checking the policy version or `LISTEN/NOTIFY`" for this. Doing both gives a reload in milliseconds without depending on a connection that can drop silently. A whole snapshot per apply is what ADR-029's "every replica holds the entities in memory" means. A partial update would let one decision see half of two rulesets.

**Rejected:** polling alone, because a new rule would take up to a poll interval to bite on every replica. `LISTEN` alone, because a dropped connection would leave a replica on old rules with no signal. Reading the registry per decision, because ADR-023 rules it out. Refusing every request after one failed rebuild, because a skewed replica would become an outage at once. Keeping an old snapshot with no limit, because a replica could decide on day-old rules and nobody would know. The limits are Sabe's proposal in D-002's plan.

The snapshot's size and rebuild time at client scale are untested (ADR-029). D-002 measures them, and incremental updates come only if they're too slow.

### 5. The Authorizer maps labels to data classes, not the adapters

**Call:** a way in passes the vendor labels it saw as `labels`, keyed as `registry.label_mapping` keys them, and the Authorizer maps them through the mapping in its snapshot. A way in may also pass `data_classes` it found itself, such as from its own scan. The record's `data_classes` is the union. A label with no mapping denies, with `unknown_label`.

**This departs from ADR-009**, which says "Adapters map vendor fields, such as a Purview label ID, onto those". ADR-031 records the change (below).

**Why:**
- **The mapping is declared policy.** `docs/data-model.md` says deciding that a label means `pii` is a policy decision, which is why `label_mapping` is declared in the repo and applied. ADR-009 also says a hook holds no copy of the rules.
- **The hook can't reach it.** The hooks binary has no database role, and ADR-023 keeps the database off its path. Mapping in the hook would need a second in-memory copy of the mapping, reloaded on every apply, in a second binary.
- **The Authorizer already has it.** Its snapshot is built from `registry`, which holds `label_mapping`, and decision 4 already reloads it.
- **The vendor stays in the adapter.** A label's vendor key and id are join keys, the same as `refs`. No rule reads them: rules see only `context.data_classes`.

**Rejected:** mapping in each adapter, for the reasons above.

### 6. An approval rule names its approvers and expiry in annotations

**Call:** a pending forbid carries `@approvers("<group key>")` and `@expires("<duration>")`, and the loader checks both (the pack conventions). When a gate decides, D-001 takes the winning rule's `@approvers` and `@expires` from the snapshot, and passes them when it asks the registry binary to open the approval. So the approval follows the apply that decided, and the registry binary needs no Cedar parser.

**Why:** `docs/data-model.md` resolves the pool "from the rule", and `registry.rule` has no column for it. An annotation keeps who decides next to what needs deciding, in the source a reviewer reads, and needs no migration before T-004 and scene 4. Northwind's approval rule names `finance-leads`, the group the seed's `approver` sign-in claim maps to, and `1d`, the seeded approval's expiry.

**Rejected:** columns on `registry.rule`, which need a migration under its own ticket first. Approvers chosen in Go, which would put a rule's meaning outside the rule.

### 7. The person acted for comes only from authentication

**Call:** each way in sets `on_behalf_of` only from what it authenticated, as "What a request may carry" says, never from anything the agent can write.

**Why:** delegation takes the stricter of the actor's and the person's answers. If an agent could name the person, an agent with broad access could name a more privileged one, and the check would run against that person instead of the real user. This is safety rule 5 in Sabe's D-002 plan.

**Rejected:** checking it in `Validate`, which sees the request, not how it was authenticated.

### 8. `Preview` answers as `Decide` would, and records nothing

**Call:** `internal/policy`'s package doc names a second method beside `Decide`, with the same signature: `Preview(ctx context.Context, r Request) (Decision, error)`. A caller that needs it declares it in its own interface, as with `Decide`. D-002 builds it on the evaluator, and D-001 hands it to AURO-25's `extmcp`, which calls it in process to filter a `tools/list`. It promises:
- It answers as `Decide` would, delegation included: the stricter of the actor's and the person's answers.
- It writes nothing: no decision row, no approval, no token check or use, and no observed principal or identity for an unknown actor, which `Decide` inserts ("Where each decision column comes from"). An unknown actor gets `unknown_principal`, with nothing written.
- `Request.ValidatePreview` refuses what `Validate` refuses, plus a request that carries an approval token and any entry point but `gateway`, each as `invalid_request`. Preview evaluates with `context.approved` false. Otherwise a preview would test a token without using it.
- Every answer has a zero `ID` and `ApprovalID`, because nothing was decided. A pending one comes back as `pending` with `approval_required`.
- A preview never lets anything happen. A caller acts only on `Decide`'s answer, so every act has a record.
- Errors behave as in `Decide`: `invalid_request` when `ValidatePreview` refuses, `unavailable` otherwise, always with a deny.
- It's Go only. It isn't in `auro.authorizer.v1`, because `extmcp` runs inside the Authorizer process, and a check that records nothing shouldn't be callable through the Authorizer's gRPC API. A client listing tools through the gateway still sets off previews, through `extmcp`.
- D-001 may count previews, but never logs a request.

**Why:** every `Decide` is recorded (ADR-021). Through `Decide`, every `tools/list` would write a row per tool and open an approval per pending tool. A second method keeps that promise simple: `Decide` always records, and the one check that doesn't has its own name and is reachable only in process. Gateway only, because the gateway's MCP route is its only caller. Relaxing that later is additive.

**Rejected:** a request field that turns recording off, because any caller over gRPC could set it. A batch `Preview`, until AURO-25 shows per-tool evaluation is slow, because it's additive. `Preview` in the `.proto`, for the network reason above.

### The ADR

Decisions 2 to 8 outlast this change. They bind D-002, R-003, T-004, L-001 and every way in, and decision 5 changes ADR-009. So they're recorded as ADR-031, "Authorizer Decision Conventions", which rides in the plan PR, as ADR-030 rode in AURO-85's. Its number is taken when the plan PR opens (ADR-000), and it joins the index's Accepted table when the plan merges. It holds the seven calls, the data-class convention, a line each of rationale, and two amendments:
- **ADR-009:** adapters pass label ids, and the Authorizer maps them.
- **`docs/data-model.md`:** `registry.rule.condition` holds the rule's Cedar source, `matched` entries gain `on_behalf_of`, and an approval's pool and expiry come from the rule's annotations. The plan PR edits those three lines too.

The design.md sections above are the detail. The ADR stays short.

## Where each decision column comes from

`internal/decisionlog`, in the Authorizer, is the only writer (D-001). This is the mapping it follows.

| `decisions.decision` | Filled from |
|---|---|
| `id` | Minted by the Authorizer as a UUIDv7 before evaluating, so a pending decision can open its approval. Returned as `decision_id` |
| `seq` | The sequence, at insert |
| `at` | The Authorizer's clock when it decides |
| `entry_point`, `kind`, `identification`, `action` | The request's fields of the same names |
| `actor_id` | The request's `actor` (issuer and subject), through `registry.principal_identity`. When unknown, the Authorizer inserts an observed principal and identity first (`docs/data-model.md`, "Unknown actors") |
| `on_behalf_of_id` | The request's `on_behalf_of`, the same way. Null when unset |
| `resource_id` | The request's `resource`, by key or by `registry.tool`'s connector and name. Null when it's unset or unknown, because the Authorizer inserts no resources |
| `routed_to_id` | The `@route_to` key, when step 1 of decision 2 moved the request. Null otherwise |
| `data_classes` | The request's `data_classes`, plus each label's class from `registry.label_mapping` |
| `result`, `reason`, `reason_code` | The response's fields of the same names |
| `winning_rule_id`, `winning_policy_id` | The response's `winning`, through the snapshot's key lookups. Null when no rule decided |
| `matched` | The response's `matched`, as `[{rule_id, policy_id, effect, on_behalf_of}]`. `on_behalf_of` is new in the JSON and needs no migration |
| `apply_id` | The snapshot's apply. Returned as `apply_id` |
| `failure` | Always false. The planned "Behaviour When Auro Is Down" ADR decides when it's true |
| `approval_id` | On `pending`, the approval the registry binary opened with this decision's id. On an allow after a retry, the approval the token belonged to (T-004) |
| `supersedes_id`, `interaction_id`, `trace_id` | The request's fields of the same names |
| `refs` | The request's `refs` |
| `findings` | The request's `findings` |
| `usage` | Null. No caller knows usage when the row is written (`docs/data-model.md`, "Usage") |
| `latency_ms` | The Authorizer's own time, from receiving the request to answering |
| `prev_hash`, `hash` | Null until V-001 |

`approval_token` is never written anywhere. The Authorizer hashes it to find the `approvals.token` row.

### Reason codes

| Code | Result | When | `reason` begins |
|---|---|---|---|
| `allowed` | allow | A permit allowed, and no forbid or gate matched | "Allowed by `<rule>` in `<policy name>`" |
| `routed` | allow | As `allowed`, after a route moved the request | "Routed by `<rule>` in `<policy name>`" |
| `forbidden` | deny | A forbid matched, or a route rule on the hook or Connect | "Blocked by", or "Flagged by" on an observation |
| `no_permit` | deny | Nothing permitted it | "No rule allows this" |
| `approval_required` | pending, or deny on the hook and Connect | A gate matched | "Waiting for approval under", or "Blocked by" and "Flagged by" |
| `approval_invalid` | deny | The token was unknown, used, expired, or for another request | "The approval token isn't valid" |
| `unknown_principal` | deny | The actor or the person isn't registered | "The acting agent isn't registered", with the type. Never the subject |
| `unknown_resource` | deny | The resource isn't registered, or is missing on an observation | "Unknown data_source: shadow-db", with the key |
| `unknown_label` | deny | A label has no mapping | "Unknown label", with no id |
| `route_conflict` | deny | Two route rules named different models | "Route rules `<a>` and `<b>` disagree" |
| `evaluation_error` | deny | Cedar reported an error | "A rule couldn't be evaluated" |
| `invalid_request` | deny, with an error | `Validate` refused it | Not recorded |
| `unavailable` | deny, with an error | No ruleset is loaded, the snapshot is over 24 hours old, or the record couldn't be written | Not recorded |

After "begins", a reason with a rule goes on with the rule's `@rule` sentence. "Registered" means a row whose source is `declared` or `seeded` and whose status is `active`.

### Which rules a decision names

"First" means first by key, so the answer is stable.

| Reason code | `winning` | `matched` |
|---|---|---|
| `allowed` | The first permit that allowed | Every permit that allowed |
| `routed` | The route rule | The route rule, then every permit that allowed on the target |
| `forbidden` | The first forbid that matched | Every forbid that matched, and the route rule if one moved the request |
| `approval_required` | The first gate that matched | Every gate that matched, the permits that allowed before it, and the route rule if one moved the request |
| `route_conflict` | None | Every route rule that matched |
| Every other code | None | Empty |

On the hook and Connect, a route rule that matches is the forbid that decides: `winning` is the first route rule, and `matched` is every route rule that matched.

These are the policies Cedar reports as deciding each pass. A policy that matched but didn't decide, such as a permit on a denied request, isn't listed, because finding it means asking Cedar once per policy. The spike's `Matching` does that, for CI only.

Delegation follows the spike: the stricter of the two answers wins, deny over pending over allow. `winning` comes from the stricter side, and from the actor's on a tie. `matched` holds both sides, with `on_behalf_of` set on the person's.

The seed's scene 3 row lists only the route rule, because the seed has no permits. Rows that D-002 writes for Northwind will list the permits as well.

## Data changes

None. No migration and no backfill. `matched` gains a key inside its JSON, and `registry.rule.condition` holds Cedar source instead of the seed's placeholders, once R-003 applies a real pack. Both columns already exist, and the plan PR updates their lines in `docs/data-model.md` (see "The ADR").

## Test strategy

**Locked tests (T2).** The reviewer runs `/tests-from-plan` from `specs/decision-contract/spec.md`. They go in `tests/acceptance/auro-89-decision-contract/`.

`/tests-from-plan` vets the tests on the plan-only feature branch, where `internal/policy`, `authorizerpb`, `packs` and cedar-go don't exist yet, and `go mod tidy -diff` must stay empty. Its author sees only `api/`, `openspec/`, `proto/`, `scripts/` and `tests/`. So the locked tests import only what's direct on `develop`, read only files whose format this plan or `api/` shows, and cover the shapes other teams build against:

- **The wire contract.** The test runs `buf build proto --as-file-descriptor-set -o <temp file>` and decodes it into `descriptorpb.FileDescriptorSet` with `google.golang.org/protobuf/proto`. It asserts the package, service, method, every message, field name, number, type, label and message type, the oneof, the `debug_redact` option on `approval_token`, and every enum value and number, as the `.proto` above.
- **Vocabulary agreement.** It compares the eight vocabulary enums in the descriptor (every enum but `Kind`, which has no JSON Schema), without `_UNSPECIFIED`, prefix stripped and in lower case, with the `enum` array of the matching `api/jsonschema/<Name>.json`. Those files are AURO-85's, generated from `vocab.tsp`, which matches the migration value for value. It reads `packs/auro.cedarschema`, quoted in full above, as text: each `entity <name>`, the members of `entity data_class enum [...]`, and each name in an `action ... appliesTo` line.
- **The case format.** It reads `api/jsonschema/PolicyCaseFile.json` and `PolicyCase.json` with `encoding/json`. It decodes `demo/northwind/cases.yaml`, whose shape is the TypeSpec above, with `go.yaml.in/yaml/v3` and `KnownFields(true)`, and checks its keys against the seed's keys, listed below.

None of them needs a database, Docker or a running server. They need `buf` on the path, as `make check` does.

**Why the Go and Cedar behaviour isn't locked.** It calls code and a module that don't exist when the tests are vetted, so a locked test of it would either fail the build check or escape it. A test that escapes it, such as a program written and run at test time, can lock a mistake that can never pass. These scenarios are unit tests instead, marked "(unit test)" in the spec. They stay in `make check` after merge, which locked tests don't (ADR-008).

**Unit tests** in `make check`:
- `Validate`: every "(unit test)" scenario in the spec, then each row of both tables with one passing and one failing case, and an error that never holds the value. A benchmark keeps it under 2 µs.
- `Token`'s formats, `ValidatePreview`'s two rules, `policytest.Fake`'s rules for `Decide`, `Preview` and `Fail`, and the constants' values.
- The Go constants against `authorizerpb`'s enum value maps, so the two mirrors can't drift.
- `packs/packs_test.go`: the spec's Cedar scenarios, with cedar-go v1.9.0. It parses with `schema.Schema.UnmarshalCedar` and `Resolve` from `x/exp/schema`, builds a validator with `validate.New` from `x/exp/schema/validate`, checks each policy with `Validator.Policy(id, (*xast.Policy)(p.AST()))` after `cedar.NewPolicyListFromBytes`, checks entities with `Validator.Entities` on a `cedar.EntityMap`, and checks a request's context with `Validator.Request`. One scenario shows that cedar-go v1.9.0 still accepts `data_class::"pi"`. When an upgrade fails it, cedar-go checks members itself, and the loader's own check can go. The spike's `cedar/engine.go` makes all of these but `Validator.Request`, and every one was run against this schema on 6 Nov. This test is also what keeps cedar-go in `go.mod` until D-002 uses it.
- `make generate` leaves no diff, which `check-generated` already runs.

**The seed's keys**, from `demo/northwind/seed.sql`, which the case test copies: `person:maya.chen`, `person:jordan.blake`, `person:priya.nair`, `agent:intake-agent`, `vendor_agent:applicant-helper`, `vendor_agent:m365-copilot`, `model:model-x`, `model:model-y`, `data_source:applicant-files` and `system:case-system`.

**Human walkthrough:** none. Nothing runs yet. D-001's plan names the first walkthrough, a gateway request on DAE.

## Non-functional requirements

- **Performance.** `Validate` does no I/O, and a benchmark keeps it under 2 µs. Nothing in the contract needs a lookup outside the in-memory snapshot. Labels are mapped from memory, not by the hook, so ADR-023's budget and ADR-029's 50 ms aren't touched. A request is a few hundred bytes.
- **Security.** Fail closed throughout: `RESULT_UNSPECIFIED`, an empty `Result` and any error are denies, and the error path still returns a deny. `Validate` refuses before any lookup, and its limits cap what a caller can make the Authorizer hold or write. Identification is fixed per way in, so a hook can't claim a signed identity, and only the gateway may carry an approval token. The person acted for comes only from what the way in authenticated (decision 7), and a caller's data classes and labels can only make a request stricter. The token is a `Token`, which never prints, logs or marshals, and it's never recorded. `Preview` writes nothing, refuses a token and every way in but the gateway, and isn't on the wire (decision 8). Whether the hops from the hooks and registry binaries need mTLS is D-001's call, as AURO-25 also asks.
- **Privacy.** Metadata only (ADR-022). No field holds a prompt, a payload or a document. `findings` is documented as metadata and capped at 4 KiB, and `refs` holds only join keys. No reason holds a subject, a token or a purpose. The one request value a reason holds is an unknown resource's key, as in ADR-029's own "unknown data_source: shadow-db", because a key is a slug the client chose, not personal information. `Validate`'s errors hold no request value at all. Every example is Northwind's.
- **Accessibility.** N/A. There's no UI.

## Rollout and rollback

Nothing calls any of it. Merging changes no behaviour: the Authorizer still logs one line and exits, and no image changes what it serves. To roll back, revert the final PR.

The rename is free only now. Once HK-001 or CN-001 call `authorizerpb`, changing the package or a field number is a breaking change, so after the tests are locked the `.proto` only grows. The `ignore_only` entry can come out in any PR after the final one, because `develop` then has no `hook.proto` to compare with.

## Observability

Nothing here runs, so nothing logs. The contract fixes what D-002 and D-001 report:
- **Per decision:** the record's `apply_id`, `reason_code` and `latency_ms`.
- **Per reload:** `policy.reloaded` with the apply's id, counts of rules and entities, and the duration, `policy.reload_failed` with the apply's id and the error, and `policy.snapshot_stale` with the snapshot's age once it passes 15 minutes. Comparing the apply id across replicas shows one that's stuck on old rules, within one poll.
- **Per preview:** D-001 may count previews by result, but never logs a request (decision 8).

## Risks

- **cedar-go doesn't check enum members.** Low. `data_class::"pi"` validates on v1.9.0, so the loader's own member check is the guard until cedar-go matches Cedar's Rust validator. It reads the members from the schema, so the two can't drift.
- **Sabe's review changes the schema again.** Low. Draft 3 of D-002's plan answered every open question, and the answers are folded in. A change after the tests lock is a plan PR.
- **cedar-go's `x/exp` has no semver promise.** Medium. It's pinned at v1.9.0, the spike's version, and the schema's unit test fails if an upgrade parses it differently.
- **HK-001's captured payloads need more than `refs` and `findings` hold.** Medium. Both are open maps, so new keys don't change the contract.
- **"Registered" excludes people who only signed in.** Medium. The demo's people are seeded, so the demo is fine. A client with thousands of people needs a directory source. The agent identity ADR, due by 30 Nov, and the directory question in `docs/data-model.md` settle it.
- **`Preview` and `Decide` answer differently.** Medium. A tool would be listed and then denied on the call, or hidden though the call would be allowed. D-002 builds both on one evaluation, with `Preview` skipping only the writes and the token, and its tests run the same cases through both.
- **Route-before-rules surprises a pack author.** Low. A route rule isn't checked against the original model's forbids, only the target's. `packs/README.md` says so, with the scene 3 example.
- **Someone imports `hookpb` before this lands.** Low. No active plan does today, and the build would fail at once.
- **The demo's model rule waits for D-002.** Medium. AURO-73's check moves into the Approved models pack, with no Go check in the meantime, so it bites only once D-002's loader and Northwind's packs are on `develop`. If they slip past about Thu 19 Nov, scene 3's model rule waits for them. It doesn't ship as a Go check outside the engine.
- **An `ignore_only` entry weakens the gate that keeps the `.proto` additive.** Low. AURO-87 runs buf's `FILE` rules in `make check` and CI, which matters because locked tests don't run again after the final PR (ADR-008). The entry here exempts one deleted file, and `/proto/` is the tech lead's in `CODEOWNERS`, so a wider entry can't land unreviewed.

**If this is wrong, and how we would know.** Before merge, a changed field fails the locked descriptor test, drift between the four vocabularies fails the agreement test, and a schema cedar-go can't read fails its unit test. After merge, the first callers are D-001's `ext_authz` adapter and the tests of AURO-25 and HK-001 against `policytest.Fake`. A shape that doesn't fit them fails to compile or fails `Validate` in their own CI, within minutes and before any traffic. Rolling back is one revert.

## Stop and amend, specific to this plan

- Any change to the `.proto` after the tests are locked that isn't an addition: a rename, a new field number for an old field, or a new type.
- Any `ignore` or `ignore_only` entry in `proto/buf.yaml` beyond the one above.
- An answer from Sabe that needs a new registry column or table. That's a schema change, under its own ticket on `develop`.
- Any new dependency besides cedar-go. Promoting `google.golang.org/grpc` from indirect to direct is planned.
- Anything that evaluates, serves or writes: that's D-001 and D-002.

## Alternatives considered

- **Keep `auro.hook.v1`.** Rejected, in decision 1.
- **One field for the way in, with kind and identification derived from it.** Rejected for the wire. `docs/data-model.md` keeps them as separate columns, because a later way in, such as a hook that carries a token, may differ. `Validate` fixes today's three shapes, and relaxing it is additive. The case file does derive them from `entry_point`, because a case has no reason to differ.
- **A typed `findings` message.** Rejected for now. The hook's fixtures from Sprint 0 decide what goes in it (`docs/data-model.md`, "Open points"), and a typed message would change with every adapter.

## I'm not sure about

Drafted on 5 Nov 2026 from Thahsan's brief, and updated on 6 Nov with Sabe's answers. Thahsan adds his own on #101. The first group is Sabe's answers, from draft 3 of D-002's plan.

**Answered by Sabe** in draft 3 of D-002's plan, 5 Nov, and folded in above:
- **Data classes:** an enum, plus a check of every literal against the vocabulary until cedar-go checks members. Sabe proposed the check as a test in `packs`. This plan makes it a loader refusal instead, so a client's own packs get it at apply too. To confirm with Sabe.
- **`time`:** left out until its first rule. Then the Authorizer supplies the time, not the caller, and records it.
- **Access grants:** `allow` rules suit Northwind. At client size they're generated from registry rows at apply, as the spike's 4,502 policies came from 2,151 generated ones.
- **Extras from `attributes`:** typed per type, with only `purposes` now.
- **`residency`:** stays required, because a missing fact should fail the apply.
- **Model approval as attributes, the route convention, `@id` and `@rule`:** agreed. D-002 locks "a routed request is denied whenever the rules deny it on the target model", in Sabe's wording of 9 Nov.
- **`registry.policy_scope`:** not compiled for now. A pack's limits, such as the Privacy Act starter's to agents and vendor agents, are written into its Cedar rules. Whether `policy_scope` compiles is the YAML ADR's question.
- **The case fields:** nothing missing so far. Sabe confirms while porting the 38 cases.
- **`matched`:** enough for decisions. CI keeps per-policy matching.
- **Also raised:** approvers and expiry for pending rules (decision 6), where the person acted for comes from (decision 7), how old a snapshot may get (decision 4), every data source belonging to a system, and loader errors naming the registry row (the pack conventions).

**For Thahsan:**
- **Who counts as registered.** Declared or seeded and active. People who only signed in are denied on the hook and Connect until they're declared.
- **An unmapped label.** The draft denies with `unknown_label`, so a client must map every label its tenant uses. Ignoring it would let unclassified data through. Mapping labels in the Authorizer at all changes ADR-009 (decision 5).
- **What's locked.** Only the wire contract, the vocabulary and the case format are locked. `Validate`, the fake and the Cedar schema's behaviour are unit tests, because nothing they call exists when the tests are vetted. Is that enough independence for a T2 contract, or should the reviewer pair on those unit tests?
- **Size.** About 1,300 lines in four groups, against the brief's 600. Moving the case format to D-002 saves about 150, and dropping `policytest` about 150.
- **ADR-031.** Decisions 2 to 7 go in a new ADR in the plan PR. Is that the right home, or should they wait for the planned "Write Policies in YAML, Compiled to the Engine" ADR? Sabe's decision 4 makes Cedar the stored and evaluated form, with YAML compiled into it, which points to ADR-031.
- **The model rule and the demo date.** Answered on 6 Nov: no temporary Go check. AURO-73's check moves into the Approved models pack, and if D-002's loader and packs slip, scene 3's model rule waits for them (see "Risks"). Sabe's plan asked to agree a Go check now, removed in the PR that adds the pack, so D-002's plan needs the same answer.
- **Who supplies `purpose`.** The Authorizer can't check it, so a wrong purpose stays within the real user's own access, as Sabe's safety rule 6 says. Sabe's risks ask to agree who supplies it before the pilot.
- **Every `Decide` is recorded.** Answered on 9 Nov: AURO-25 asked for an unrecorded check for `tools/list`, and decision 8 adds `Preview`, Go only and gateway only. Thahsan took the ask over from Kishon, so AURO-25 sends no plan PR of its own.
