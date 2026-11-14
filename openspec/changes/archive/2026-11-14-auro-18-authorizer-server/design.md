# Design: AURO-18 the Authorizer's servers

AURO-89's `design.md` is the contract this serves: what a request may carry, the reason codes, which rules a decision names, and where each decision column comes from. ADR-031 is the engine's rules. D-002's plan (AURO-19, #141) is the evaluator this wires in. AURO-7's plan (#154) and AURO-8's are the gateway's side. This document adds only what D-001 decides. ADR-028 places the code.

## Interfaces

No `.proto` or TypeSpec changes. `auro.authorizer.v1` is served as AURO-89 wrote it. What's new is Go, one vendored protocol, three request headers and four values the gateway passes.

### Go: `internal/authorizer`

A domain package (ADR-028): no transport and no SQL of its own.

```go
// ErrUnavailable is wrapped by every error Decide returns that doesn't wrap
// policy.ErrInvalid.
var ErrUnavailable = errors.New("authorizer: can't decide")

// Config is what a Service is built from.
type Config struct {
	Rules     Rules            // nil answers unavailable
	Log       Log              // nil answers unavailable
	Deferred  Deferred         // the hook's queue; nil writes hook rows through Log
	Approvals Approvals        // nil until the approvals tickets
	Logger    *slog.Logger
	Now       func() time.Time // nil means time.Now
}

func New(c Config) *Service

// Decide is the contract's Decide (internal/policy's package doc): it
// validates, evaluates, records, then answers.
func (s *Service) Decide(ctx context.Context, r policy.Request) (policy.Decision, error)

// Summary logs authorizer.latency, one line per entry point: its count since
// start, and the p50, p95 and maximum of its last 4,096 decisions. With all
// false it skips an entry point that has decided nothing since the last
// summary. cmd/authorizer calls it every minute with all false, and at
// shutdown with all true.
func (s *Service) Summary(all bool)

// Rules gives Decide the ruleset to decide with. cmd/authorizer fills it from
// D-002's policy.Holder.
type Rules interface {
	// Current returns the ruleset in force, or false when there is none: none
	// is loaded yet, or the last one is over 24 hours old (ADR-031).
	Current(now time.Time) (Ruleset, bool)
}

// Ruleset is one apply's rules. One decision uses one Ruleset throughout.
type Ruleset interface {
	ApplyID() uuid.UUID
	// BuiltAt is when these rules were built, whatever built them. Readiness
	// reads it.
	BuiltAt() time.Time
	// Evaluate answers one valid request and writes nothing. approved is true
	// only after the request's approval token was checked.
	Evaluate(r policy.Request, approved bool) Evaluation
}

// Evaluation is an answer, and what recording it needs beyond the request.
type Evaluation struct {
	Decision    policy.Decision    // ID minted as a UUIDv7, ApplyID set
	DataClasses []policy.DataClass // what was evaluated: the request's, plus each mapped label's
	Approvers   string             // on pending: the winning gate's @approvers group key
	Expires     time.Duration      // on pending: the winning gate's @expires
}

// Log writes decision rows. decisionlog.Writer fills it.
type Log interface {
	Append(ctx context.Context, rec decisionlog.Record, before func(pgx.Tx) error) error
}

// Deferred takes a row to write after the answer. decisionlog.Queue fills it.
type Deferred interface {
	Enqueue(rec decisionlog.Record) bool
}

// Approvals is ADR-024 as Decide uses it. The approvals tickets fill it, and
// may reshape it by their own plan, because nothing else calls it.
type Approvals interface {
	// Check returns the approval a retry's token belongs to. It consumes
	// nothing. A token that is unknown, used, expired or for another request is
	// ErrTokenInvalid.
	Check(ctx context.Context, token policy.Token, r policy.Request) (approval uuid.UUID, err error)
	// Consume marks the token used by decision, inside the allow row's
	// transaction.
	Consume(ctx context.Context, tx pgx.Tx, token policy.Token, decision uuid.UUID) error
	// Open opens the approval a pending decision waits on, before its row is
	// written.
	Open(ctx context.Context, o Opening) (approval uuid.UUID, err error)
}

var ErrTokenInvalid = errors.New("authorizer: approval token isn't valid")

type Opening struct {
	Request   policy.Request
	Decision  policy.Decision // its ID is the approval's pending_decision_id
	Approvers string
	Expires   time.Duration
}
```

### Go: `internal/decisionlog`

Added beside AURO-64's reader. The only code that inserts into `decisions.decision` (ADR-021).

```go
// Record is one decision as the log stores it: metadata only (ADR-022).
type Record struct {
	At          time.Time
	Request     policy.Request     // its ApprovalToken is never read
	Decision    policy.Decision
	DataClasses []policy.DataClass
	Latency     time.Duration
}

// NewWriter takes a pool whose login holds auro_authorizer.
func NewWriter(pool *pgxpool.Pool) *Writer

// Append writes one row in its own transaction, after
// registry.ObservePrincipal has found or added its actor and its person.
// before, when not nil, runs in that transaction first, and its error rolls
// everything back.
func (w *Writer) Append(ctx context.Context, rec Record, before func(pgx.Tx) error) error

// NewQueue holds up to size records for one writer.
func NewQueue(w *Writer, size int, log *slog.Logger) *Queue

// Enqueue takes a record to write later. It returns false when the queue is
// full, and never blocks.
func (q *Queue) Enqueue(rec Record) bool

// Run writes queued records in order until ctx ends, then for up to 10 more
// seconds. It retries a failed write, drops a row the database refuses for
// its data, and logs how many records it left (decision 10).
func (q *Queue) Run(ctx context.Context) error

// Oldest returns when the oldest record not yet written was decided, and
// false when every record is written. Readiness reads it (decision 13).
func (q *Queue) Oldest() (time.Time, bool)
```

### Go: `internal/registry`

Added beside sign-in's `EnsurePrincipal`. It's the one place an observed principal is written, for a sign-in and for a decision alike (ADR-028).

```go
// ObservePrincipal returns the principal an issuer and subject belong to,
// whatever its status. A retired principal's id comes back where
// EnsurePrincipal returns ErrRetired, because its decisions are still
// recorded under it, and the rules are what deny it. When nobody holds that
// identity, it takes the subject's lock, as EnsurePrincipal does, then
// inserts an observed principal of typ and an observed identity of kind. It
// reads and inserts only, because auro_authorizer can't update registry.
func ObservePrincipal(ctx context.Context, tx pgx.Tx, typ policy.PrincipalType, issuer, subject, kind string) (uuid.UUID, error)
```

### Go: the two transports

```go
package authorizerrpc // serves auro.authorizer.v1

// Decider is the contract's Decide, as this package uses it.
type Decider interface {
	Decide(ctx context.Context, r policy.Request) (policy.Decision, error)
}

func Register(s grpc.ServiceRegistrar, d Decider)
```

```go
package extauthz // serves envoy.service.auth.v3.Authorization

type Decider interface {
	Decide(ctx context.Context, r policy.Request) (policy.Decision, error)
}

func Register(s grpc.ServiceRegistrar, d Decider)
```

`extauthz` is the only package that imports go-control-plane (ADR-009), as `extmcp` is for ExtMcp, and a `depguard` rule in `.golangci.yml` keeps it so. `authorizerrpc` is the server's side of `authorizerpb`, and AURO-76's `internal/authorizerclient` is the client's. Neither logs or formats a message (`proto/CLAUDE.md`).

`authorizerrpc` maps `Decide`'s outcome to a status:

| `Decide` returns | gRPC status | Message |
|---|---|---|
| A decision, nil | `OK`. A result that isn't `allow`, `deny` or `pending` goes out as `RESULT_UNSPECIFIED`, which the contract makes a deny | |
| An error wrapping `policy.ErrInvalid` | `INVALID_ARGUMENT` | The error's text, which names the field and the rule, never a value |
| Any other error | `UNAVAILABLE` | "the Authorizer can't decide right now" |
| A request whose entry point is `gateway` | `INVALID_ARGUMENT`, before `Decide` | "the gateway doesn't call over gRPC" |
| A panic | `INTERNAL` | "internal error" |

### The binary

```
authorizer               serves until SIGINT or SIGTERM
authorizer -version      as today
authorizer -healthcheck  exit 0 when the server at ADDR answers its health check
authorizer -readycheck   exit 0 only when the named health service below is SERVING
authorizer -cases <file> D-002's, unchanged

env ADDR          where gRPC listens. Default 127.0.0.1:9090; the image sets :9090
env DATABASE_URL  a login holding auro_authorizer. Missing stops the binary, naming it
```

One `grpc.Server` on one port, plain gRPC, with a 16 MiB receive limit and no reflection. It registers `auro.authorizer.v1.AuthorizerService`, `envoy.service.auth.v3.Authorization` and `grpc.health.v1.Health`. ExtMcp joins them with whichever of this change, AURO-25 and AURO-107 lands last, as one `Decider` holding `Service.Decide` and AURO-107's `Previewer.Preview`.

On a signal it stops serving within 10 seconds, drains the hook's queue for up to 10 more, then logs the latency summary. Compose kills a container 10 seconds after SIGTERM by default, which would cut the drain short, so `coolify.yaml` gives the service `stop_grace_period: 30s`.

| Health service name | `SERVING` when |
|---|---|
| `""` | The process is serving |
| `auro.authorizer.v1.AuthorizerService` | It also holds rules built under 15 minutes ago and, from group 9, no hook record has waited over 60 seconds to be written |

"Built" is the current ruleset's `BuiltAt`, read through `Rules.Current`. Nothing reports a build to the health service, so readiness doesn't depend on what built the rules. A record's wait runs from when it was decided, read through the queue's `Oldest`.

### The gateway's check

`Check` builds one `policy.Request` from Envoy's `CheckRequest`, as agentgateway v1.7.0 sends it (the AURO-7 spike's README).

| `policy.Request` | Comes from |
|---|---|
| `EntryPoint`, `Kind`, `Identification` | Always `gateway`, `decision`, `signed` |
| `Actor` | Type `agent`. Issuer and subject from `auro_issuer` and `auro_subject`. On the gateway, AURO-19's `Resolve` then takes a registered caller's type, `agent` or `vendor_agent`, from the registry (#241), so Demo 1's Applicant helper, a `vendor_agent`, is evaluated as one |
| `OnBehalfOf` | From `auro_obo_issuer` and `auro_obo_subject`. Both empty strings means nil. Both set means a `person`. One empty alone fails `Validate` |
| `Action` | Always `invoke` |
| `Resource` | Type `model`. Key is the body's top-level `model` string. Nothing else in the body is decoded |
| `DataClasses` | Header `x-auro-data-classes`, comma-separated values of `vocab.data_class` |
| `Purpose` | Header `x-auro-purpose` |
| `ApprovalToken` | Header `x-auro-approval-token`, as AURO-25 names it |
| `TraceID` | The trace id in header `traceparent`, when it parses |
| `Labels`, `Refs`, `Findings` | Never set |

The four `auro_*` values arrive as strings under `metadata_context.filter_metadata["auro"]`, and all four must be there. If any is absent, nothing is decided, and the answer is a 403 with `invalid_request`. The adapter logs that as `authorizer.refused`, naming what's missing and none of the values that arrived, because `Decide` never sees the call. The adapter reads no claim, header or body field for identity.

The names are AURO-25's, but its reading isn't this one yet. AURO-25 takes either person value present as a person, and both absent as none. With AURO-8's two empty strings that fails every tool call, and with a dropped value it decides the agent alone. So AURO-25 takes this section's rule by its own amendment (`proposal.md`, "Clashes").

Its answers:

| Decision | `CheckResponse` |
|---|---|
| `allow` | Status `OK`. `dynamic_metadata` is `{"route": "<model key>"}`: `RoutedTo` when a route moved the request, else the model asked for. `headers_to_remove` names the three `x-auro-*` request headers |
| `deny`, or any result that isn't `allow` or `pending` | Status `PERMISSION_DENIED`, HTTP 403, headers `x-auro-decision: deny` and `x-auro-reason-code`, and the body below |
| `pending` | As `deny`, with `x-auro-decision: pending`, `x-auro-approval-id`, and `approval_id` in the body |
| Not decided (`invalid_request`, `unavailable`) | As `deny`, with no `decision_id` |

```json
{"error": {
  "message": "Blocked by model-approval in Approved models: a model takes traffic only while it is approved.",
  "type": "auro_denied",
  "code": "forbidden",
  "decision_id": "0193a5c2-7d1e-7a44-9b0c-5e2f6a7b8c9d"
}}
```

`type` is `auro_denied`, `auro_pending` or `auro_unavailable`. `code` is the decision's reason code. `message` is the decision's reason. For `invalid_request` it's the refusal's text, and for `unavailable` it's "Auro can't decide right now, so the call is blocked." `Check` itself never returns a gRPC error for a decision.

`Check` gives each call 450 ms. When that runs out, the answer is the 403 for `unavailable` (decision 14).

### What AURO-8 builds against

This change doesn't edit gateway config, the local stack or `repo-scaffolding`. AURO-8 does, and this is its target. AURO-7's plan cites this section by its first title, "What AURO-7 builds against". The block is the one the spike ran, with the Authorizer's address and the timeout Thahsan chose on 10 Nov (AURO-7's decision 9):

```yaml
extAuthz:
  host: authorizer:9090
  protocol:
    grpc: {}
  failureMode: deny
  includeRequestBody:
    maxRequestBytes: 8388608
  policies:
    http:
      requestTimeout: 500ms
```

What the block and its gateway must also do:

- **Pass the four values.** One `metadata` expression puts `auro_issuer`, `auro_subject`, `auro_obo_issuer` and `auro_obo_subject` under `filter_metadata["auro"]`, from the verified token. All four are always there, and the last two are empty strings when the token carries no person. AURO-7's decision 9 names the claims: `iss` for the issuer, `azp` for the subject, and empty strings for the person until D-003. When the expression fails, v1.7.0 drops all four together, without a word, and the Authorizer refuses the call.
- **Keep `requestTimeout` above 450 ms.** `Check` stops deciding at 450 ms, so a slow decision writes nothing (decision 14). A shorter timeout at the gateway would block calls whose rows are written.
- **Keep bodies under 16 MiB,** the server's receive limit.
- **Name models by registry key.** Routing reads `extauthz.route`, which is a registry key. Every registered model needs a target, and a `route` no target matches has to fail the call. In the spike the last target took whatever matched nothing, and then the call and its record would name different models. With no such target, v1.7.0 fails the call.
- **Keep the three `x-auro-*` request headers from the model.** v1.7.0 honours the Authorizer's `headers_to_remove`, so no route strips them itself. A strip on a target works too, and the Authorizer still sees the approval token.
- **Leave `extAuthz` off an MCP gateway.** This adapter refuses a request with no model.

**Checked against v1.7.0 on 11 Nov.** Task 0.3, as one run with AURO-8's task 0.2, at the pinned digest against the spike's stubs. The config is in AURO-8's design.

| Question | Result |
|---|---|
| One `metadata` expression delivers the four values | Yes. `auro: '{"auro_issuer": jwt.iss, "auro_subject": jwt.azp, "auro_obo_issuer": "", "auro_obo_subject": ""}'` arrives as one namespace, `auro`, with four string fields |
| Two of them can be empty strings | Yes. Both `auro_obo_*` arrive as `""` |
| A header in `headers_to_remove` reaches the model | No. All three `x-auro-*` headers reach the Authorizer and none reaches the upstream |
| A `route` that matches no target, or no `route` | HTTP 400 `virtual_model_no_matching_target`, and nothing reaches the model |
| The expression fails, as on a token with no `azp` | The whole `auro` namespace is dropped, so the Authorizer gets none of the four |

It also takes the Authorizer in the local stack, and the gateway walkthrough: allowed, routed, denied, the Authorizer stopped, and 300 requests for the p95 through the gateway. This plan's first draft proposed a Compose service built from `cmd/authorizer/Dockerfile`, with `-healthcheck`, no published port, and the name `authorizer`, so local config matches DAE's. On a laptop the first rules load within 5 seconds of `make db-reset`, and a later reset shows within 5 minutes or on a restart (decision 12).

## How `Decide` runs

1. `r.Validate()`. A refusal is `invalid_request`, logged as `authorizer.refused`. Nothing is recorded.
2. The record check (decision 9). A refusal is `invalid_request` too.
3. `Rules.Current(now)`. No current ruleset is `unavailable`.
4. A request with an approval token: with no `Approvals`, `unavailable`. Otherwise `Check`. `ErrTokenInvalid` is a recorded deny with `approval_invalid`, under the current apply, with an id minted here. A valid token sets `approved`.
5. `Ruleset.Evaluate(r, approved)`.
6. A `pending` answer: with no `Approvals`, `unavailable`. Otherwise `Open`, whose id becomes the decision's `ApprovalID`. A failed `Open` is `unavailable`.
7. Record. A `hook` request is enqueued when there's a queue, and a full queue is `unavailable`. Every other request is appended before the answer, and a failed write is `unavailable`. An allow that used a token passes `Consume` as `before`, so the token and the row commit together.
8. Log `authorizer.decided`, and `authorizer.unknown_label` when that's the reason code.
9. Answer.

Every `unavailable` is a deny with an error wrapping `ErrUnavailable`, is logged as `authorizer.unavailable` with its cause, and writes nothing. A context that ends before step 7 is `unavailable` too.

**A row whose answer doesn't reach the caller.** On the gateway and Connect, the log can show a decision, an `allow` included, for a call that was blocked. It's never the other way round: no call on these paths goes through without its row. There are two ways in:

- The write commits and still returns an error, because the connection drops after the commit reaches Postgres, or the call's deadline ends mid-commit. `Decide` answers `unavailable` and the row stays. This is the one exception to "writes nothing".
- The write succeeds, and the answer arrives after the caller stopped waiting. The gateway waits 500 ms (`requestTimeout`) and then blocks the call (`failureMode: deny`). Connect waits 2 seconds.

A deadline keeps the second one small. A caller that sets a gRPC deadline ends `Decide`'s context on its own. AURO-76's client does, for Connect and later the hook, so those paths lose only an answer already on its way. Nothing says agentgateway sets one, or resets the stream when it gives up, and the 11 Nov run didn't check. So `Check` sets a deadline of its own (decision 14), and a slower decision ends as a context that ended before step 7, with nothing written.

The write isn't tried again. The deadline case leaves no time to, and a second try of an allow that used a token fails in `Consume` as its contract stands (decision 8).

## Decisions

### 1. `Rules` is declared here, in types `develop` has today

**Call:** `internal/authorizer` declares `Rules`, `Ruleset` and `Evaluation` in `policy.Request` and `policy.Decision`. D-002's `Call`, `Snapshot` and `Holder` appear only in `cmd/authorizer`, in the lines that fill them: `Holder.Current`, then `Resolve`, `Evaluate` with `Approved` set, `Approval` for a pending answer, and the snapshot's `BuiltAt`. When `Resolve` denies, those lines mint the id and set the apply.

**Why:** D-002's code reaches `develop` only with its final PR. Declared this way, eight of this change's nine groups build and merge without it, and D-002 changing an interface costs one small file here. Two steps, not one, so a decision uses one ruleset from the token check to the answer, and "no ruleset" is known before anything is recorded, as the `.proto` asks.

**Rejected:** building on `policy.Holder` directly, which makes every group wait. Merging D-002's branch into this one, because a feature branch holds one ticket.

### 2. The writer resolves ids from keys, and writes `registry` only through `internal/registry`

**Call:** `Append` runs one transaction. It finds the actor and the person with `registry.ObservePrincipal`, which adds an observed row for one nobody holds. It looks up the resource by key or by connector and tool name, the routed model by key, and each rule and policy by key, in one read of its own. Then it inserts the row.

**Why:** a decision names rules and resources by key, and D-002's snapshot exposes no ids. AURO-89 said "through the snapshot's key lookups", which would add ids to D-002's interface for one caller. Keys are unique in `registry`, and rows are retired, never deleted, so a key always resolves.

An area's tables belong to that area (ADR-028), and sign-in already adds observed people in `internal/registry`, behind a lock on the subject. An insert of this package's own would bypass that lock, so a sign-in and a decision for one new person could collide, and one of them would fail. The lookups stay here as one read across areas, as AURO-64's reader in this package joins the same tables.

**Rejected:** ids on `Evaluation`, for the reason above. A cache of keys to ids in the writer, until a measurement asks for it. Every lookup through `internal/registry`, which turns one read into several on the gateway's path.

### 3. One port, plain gRPC, never published

**Call:** every service is on one port, without TLS, reachable only on the deployment's network. `Decide` over gRPC refuses the `gateway` entry point. TM-AZ-1 stays Open, and a ticket is filed for mutual TLS or a network policy.

**Why:** AURO-76's approved plan already dials plain gRPC inside the deployment. Refusing `gateway` over gRPC keeps the hooks and registry binaries from ever producing a `signed` decision by mistake.

**What it doesn't do:** anything that reaches the port can call `Check`, ExtMcp or `Decide` with made-up identities, and can make a `signed` decision through `Check`. On DAE the stack joins Coolify's predefined network to reach Postgres, so other resources there reach the port too. That's TM-AZ-1, and it covers all three services.

**Rejected:** mutual TLS now, which changes AURO-76's plan and adds certificates to Compose and Coolify before the demo. Two ports, one per kind of caller, until there's a network policy to use them.

### 4. The adapter reads identity from four named values, all of them always present

**Call:** the gateway passes the actor and the person as `auro_issuer`, `auro_subject`, `auro_obo_issuer` and `auro_obo_subject`. The adapter reads only those. An absent value denies, and "no person" is two empty strings.

**Why:** which claim names an agent or a person differs by issuer and waits on D-003. AURO-25 takes the same four names for ExtMcp, so one set of claims serves both once AURO-25 reads them by this rule, and no Go code reads `sub` or `oid` outside `internal/identity`. Nothing a caller writes reaches those values, which is how the person acted for comes only from authentication (ADR-031). v1.7.0 drops an expression that fails, and every value it carried goes with it. A dropped person would leave the agent decided alone, which may be looser, as AURO-25's design notes. So absence can't mean "no person".

**Rejected:** reading `jwt_payload` and mapping claims in the Authorizer. It would need the issuer file and its secrets' env in a second binary, and `internal/identity` to export its claim mapping while the assertion ticket is changing it.

### 5. A model's name at the gateway is its registry key

**Call:** the body's `model` is taken as `registry.resource.key`. On allow the adapter returns the key the call must go to as dynamic metadata `route`. AURO-7 names its routes by that key, and AURO-8's virtual models route on it.

**Why:** the decision, the record and the route all name the same thing, and a name the registry doesn't hold denies as `unknown_resource`. The spike showed the mechanism, with labels (`general`, `canada`) on one virtual model. Keys instead of labels means the gateway holds no table of its own to drift, as long as every registered model has a target and an unmatched `route` fails ("What AURO-8 builds against"). The 11 Nov run showed v1.7.0 fails it with HTTP 400. The record then holds an allow for a call that reached no model, which is the safe way round.

**Rejected:** a name-to-key map in the Authorizer, which is a second place a model is declared.

### 6. The caller declares data classes and purpose, for now

**Call:** `x-auro-data-classes` and `x-auro-purpose` are what the gateway's request carries. Both are removed before the call reaches the model.

**Why:** scene 3 routes personal information from Model X to Model Y, and nothing on the gateway finds personal information until Redact does (X-001). `ext_proc` runs after `ext_authz`, so Redact couldn't feed this check anyway. An agent that declares nothing is decided as carrying nothing.

**Rejected:** scanning the body in the Authorizer, which is Redact's job and puts content handling in the decision engine.

### 7. Every block is HTTP 403 with a reason the caller can read

**Call:** deny, pending, `invalid_request` and `unavailable` all answer 403 with the OpenAI-style error above. `code` tells them apart. Only `allow` lets a call through.

**Why:** OpenAI SDKs show `error.message`, and the spike showed the body reaches the client as sent. The gateway itself answers 403 when the Authorizer is unreachable, so one status covers both. Whether "Auro is down" should be a 503 belongs to the planned "Behaviour When Auro Is Down" ADR.

### 8. Approvals are an interface with nothing behind it

**Call:** `Decide` calls `Approvals` at three points and ships with it nil. A gate's answer and any approval token are then `unavailable`, unrecorded.

**Why:** opening an approval needs the registry binary's approvals service, which is T-004 (AURO-28). The Authorizer's half is T-006 (AURO-30). Neither has a plan. A `pending` answer with no approval behind it could never be approved, and a recorded `approval_invalid` for a token nobody checked would be false. `unavailable` is true and fails closed. AURO-25's plan expects D-001 to do both, so its scene waits with scene 4.

**Left for T-006:** `Open` runs before the pending row is written, as `docs/data-model.md` orders it, and `approvals.approval.pending_decision_id` has no constraint. So a pending decision whose row then isn't written leaves an approval that approvers can see and decide, with no decision behind it. That's a failed write on the gateway, and a full queue, a dropped row or a lost one on the hook. Nothing here can reach it while `Approvals` is nil. T-006's plan chooses: cancel the approval when the write fails, or have the approvals service hold an approval back until its pending row exists.

T-006 also takes the row whose answer doesn't reach the caller ("How `Decide` runs"), in two forms:

- **A used token.** The token is used and the call is blocked, so the approval is spent on nothing. Trying the write again would need a change to `Consume`'s contract, not to the database. `refuse_reuse` fires only on an update of a used token, and `auro_authorizer` can read `approvals.token`. So a `Consume` that finds the token already used by this same decision, through `used_by_decision_id`, could return nil without updating it.
- **A pending decision.** Its approval is open and its row is written, but the caller got `unavailable` with no approval id to follow, and a retry of the call may open a second approval.

**Rejected:** building the token check here, which is security-sensitive code (ADR-024) against tables the approvals tickets own.

### 9. A request the log couldn't hold is refused before it's decided

**Call:** after `Validate`, `Decide` refuses a request with a NUL character in any of its strings: an issuer, a subject, a group claim, a tool's connector or name, a label's parts, a ref's value, every key and every string in `findings`, the trace id and the approval token. A ref's key needs no check, because `Validate` holds it to a pattern. Its error wraps `policy.ErrInvalid`, so both transports treat it as `Validate`'s.

**Why:** Postgres refuses NUL in `text` and `jsonb`, and in a query's parameters, and `Validate` doesn't. On the hook the row is written after the answer, so without this a caller who gets a NUL into a finding, or into the name of a tool the writer looks up, gets a decision with no record. It covers every string, not only the ones a row holds, because a list of which strings reach the database would go stale. The check needs no database. It belongs in `Validate`, which is AURO-89's, and a follow-up on `develop` moves it there.

**Rejected:** stripping the character, which records something other than what was sent.

### 10. A hook row is queued, and a full queue denies

**Call:** a `hook` decision answers once its record is in a queue of 1,024. One goroutine writes them in order. When the queue is full, `Decide` answers `unavailable`. A failed write goes one of two ways:

| The write fails with | The queue |
|---|---|
| SQLSTATE class 22 or 23: the database refuses the row for its data | Logs `decisionlog.record_dropped` at ERROR and skips the record, so one bad row can't stop the hook |
| Anything else: a lost connection, a deadlock (40P01), a timeout (57014), a refused grant (42501), a server shutting down (57P01), or an error with no SQLSTATE | Logs `decisionlog.write_failed` and retries the same record, with backoff from 100 ms to 5 s and no cap. The queue fills behind it |

After decision 9, nothing a caller sends should reach the first row, so each drop is a defect to fix.

A retry can meet its own row, when the connection was lost after the commit. So a unique violation (23505) on the decision's own key, `(at, id)`, on a retry counts as written, not as a drop. On a first attempt it's a drop like any other.

At shutdown, `Run` writes what's queued for up to 10 more seconds. If it leaves any, it logs `decisionlog.records_lost` at ERROR with the count.

**Why:** ADR-023 keeps the database off the hook's answering path, and ADR-021 accepts losing a queued row in a crash for the demo. Denying when full keeps every other case honest: no hook decision is answered unless its record is written or waiting. `internal/policy`'s package doc says a nil error means the decision "is recorded". For the hook that becomes "recorded or queued", and group 9 says so there.

Retrying is the default for the same reason. A failure that never clears, such as a login whose grant is wrong, fills the queue, and the hook then denies where anyone can see it. Dropping those would let the hook keep answering with nothing recorded and only ERROR lines to show it. The cost is that one record that can never be written stops the hook until a restart, and the restart loses what's queued behind it, up to 1,024 answered decisions. A record that has waited over 60 seconds makes the container unhealthy (decision 13), so a stuck write shows in Coolify long before the queue fills.

A dropped row, a drain that times out and that restart are routine, and ADR-021 accepts only a crash. So group 9 adds the three to ADR-021, the spec allows them, and the count is logged.

**Rejected:** dropping the oldest record, which allows calls with no record. A synchronous write, which ADR-023 rules out. A cap on retries, which turns a database that's down for a minute into decisions with no record.

### 11. Latency is recorded on the row and summarised in the log

**Call:** `latency_ms` is the time from receiving the request to starting the write. `authorizer.decided` carries it and `write_ms`. `authorizer.latency` summarises the time from receipt to answer, which includes the write on the gateway and Connect: each entry point's count since start, and the p50, p95 and maximum of its last 4,096 decisions, by nearest rank. It's logged each minute for an entry point that decided anything, and for every one at shutdown.

**Why:** the ticket asks for the p95 to be logged, and there's no metrics backend in the stack. A row can't hold the time of its own insert, but the summary can, and receipt to answer is what the gateway waits for.

**Rejected:** OpenTelemetry metrics, which is a new direct dependency for one number.

### 12. The rules are built at start and every 5 minutes, until AURO-107

**Call:** `cmd/authorizer` builds the rules when it starts and every 5 minutes after, each time with `registry.Ruleset` in one transaction, `policy.Build` and `Holder.Swap`. While it holds none, it tries every 5 seconds. A good build logs `authorizer.rules_loaded` with the apply's id, and each of the snapshot's warnings as `authorizer.rules_warning`. A failed one keeps the last good rules and logs `authorizer.rules_failed`. A registry with no applied `registry.apply` has no rules: `registry.LatestApply` finds none, nothing is built or swapped in, and the 5-second retry carries on. AURO-107's `reload.Run` replaces all of it. If AURO-107 is on `develop` before group 8 starts, the timer is never built (task 8.6).

**Why:** agreed on #141. Without a rebuild, `Holder`'s 24-hour limit would stop the service a day after it starts, and membership learned at sign-in would never reach a hook or Connect decision (ADR-031). The 5-second retry is for a laptop, where the Authorizer's login exists only after `make db-reset`, and for a first deploy. Until AURO-107 a new apply takes up to 5 minutes to bite, where ADR-031 says 30 seconds. Nothing applies yet, because R-003 isn't built. The loop lives in `cmd/authorizer`, though a binary should only wire, because it's temporary.

**Rejected:** `LISTEN` here, which is AURO-107's loop written twice.

### 13. Stale rules and a stuck hook write make the container unhealthy on DAE

**Call:** `-readycheck` fails when the rules were last built over 15 minutes ago, which is three missed rebuilds. It reads the current ruleset's `BuiltAt`, not the timer's own state. From group 9 it also fails when the oldest hook record not yet written was decided over 60 seconds ago. `coolify.yaml` uses it as the healthcheck, so Coolify shows the Authorizer unhealthy. The service restarts `unless-stopped`, as the registry does.

A stuck hook write would otherwise show only as ERROR lines until the queue fills, which takes 1,024 decisions (decision 10). 60 seconds is well past the queue's 5-second backoff and a database restart. Neither condition stops the Authorizer answering, and Docker doesn't restart a container for being unhealthy, so both only raise a signal.

**Why:** #141 asks D-001 to turn stale or failed rule loads into alerts, and the only thing watching DAE today is Coolify's view of container health. AURO-107's `reload.Run` replaces the timer and has no way to report a build, so a check that followed the timer would leave the Authorizer unhealthy for good, as #153 asks. The loop rebuilds at least every 5 minutes too (ADR-031), so the same 15 minutes fits it. An unhealthy Authorizer still answers from its last good rules until 24 hours (ADR-031). `unless-stopped` brings it back after a crash and after a host reboot. `on-failure` wouldn't: Docker doesn't restart an `on-failure` container when its daemon restarts, and the gateway blocks every call while the Authorizer is down. The cost is on a rollback. A build from before this change holds the stub, which exits at once, and `unless-stopped` would restart it in a loop. So a rollback by `IMAGE_TAG` names a build whose Authorizer serves, as `docs/DEPLOYMENT.md` will say (task 8.4). `develop`'s spec limits a rollback to tags built after the last image was added, which doesn't cover this: every tag from before this change has an `auro-authorizer`, and it's the stub.

### 14. `Check` gives a call 450 ms

**Call:** `Check` decides under a deadline of its own, 450 ms, and answers the 403 for `unavailable` when it runs out. The gateway's `requestTimeout` stays above it, at 500 ms.

**Why:** a decision whose answer arrives after the gateway stopped waiting is written and blocked ("How `Decide` runs"). A caller that sets a gRPC deadline ends the context on its own, which is how Connect's 2 seconds reaches `Decide`. Nothing says agentgateway sets one. If it neither sets a deadline nor resets the stream when it gives up, a slow Postgres writes an `allow` for every call the gateway blocks. A deadline here doesn't depend on that. 450 ms leaves the answer 50 ms to arrive, and is nine times the 50 ms budget.

**Rejected:** relying on agentgateway to end the context, which nobody has checked. Reading the number from config, for one value that changes only with the gateway's block.

## Where each decision column comes from

AURO-89's table stands. These are the differences and the gaps it left:

| Column | Here |
|---|---|
| `actor_id`, `on_behalf_of_id` | `registry.ObservePrincipal`, by issuer and subject. When there's no identity, it inserts a principal with the request's type, no key, `source` `observed`, `status` `active` and `first_seen_at`, then its identity with `kind` `oidc` for the gateway and `vendor` for the hook and Connect. Two first decisions for one identity wait on the subject's lock, and the second finds the first's row. A retired principal keeps its id: AURO-19 answers it with a recorded `unknown_principal` deny, and `actor_id` can't be null |
| `resource_id`, `routed_to_id`, `winning_rule_id`, `winning_policy_id`, `matched` | Looked up by key (decision 2). A resource the registry doesn't hold is null |
| `data_classes` | `Evaluation.DataClasses` |
| `apply_id` | The ruleset's, including on an `approval_invalid` row |
| `approval_id` | Null on every row this change can write, because nothing opens an approval. With an `Approvals` behind it: `Open`'s id on a pending row, and the token's approval on the allow that consumed it |
| `latency_ms` | Receipt to the start of the write (decision 11) |
| `at` | The Authorizer's clock at step 5 |

## Data changes

None. No migration, no backfill and no new grant: `auro_authorizer` already holds what the writer needs (`openspec/specs/data-model/spec.md`). `sqlc.yaml` gains an entry for `internal/decisionlog`.

## Test strategy

**Locked tests (T2).** Thahsan runs `/tests-from-plan` from `specs/authorizer-server/spec.md`, under ADR-008's exception (#155). The test author still sees only the plan and the contracts. They go in `tests/acceptance/auro-18-authorizer-server/`, and drive the binary from outside, as AURO-71's drive the registry:

- Build `./cmd/authorizer`, and start it with `ADDR=127.0.0.1:<a free port>` and `DATABASE_URL` for a login the test creates in role `auro_authorizer`, on a `dbtest` database. Its stdout is JSON lines.
- "The seed" means `dbtest`'s `Seed`. By the final PR it holds D-002's Northwind packs. The seed gives agents no identity, so the test adds these as the owner:

  | Issuer | Subject | `kind` | Principal key |
  |---|---|---|---|
  | `urn:test:agents` | `agent-subject-0005` | `vendor` | `applicant-helper` |
  | `urn:test:agents` | `agent-subject-0006` | `vendor` | `m365-copilot` |
  | `urn:test:people` | `person-subject-0001` | `vendor` | `maya.chen` |
  | `urn:test:people` | `person-subject-0002` | `vendor` | `jordan.blake` |

  The subjects differ from every seed key, so a test can tell a logged subject from a logged key.
- Wait until `grpc.health.v1.Health/Check` for `auro.authorizer.v1.AuthorizerService` is `SERVING`, for up to 60 seconds, then call `Decide` with `authorizerpb` over insecure credentials.
- Read rows as the owner by `decision_id`, polling for up to 5 seconds, so the same test passes before and after group 9.
- Where a scenario says the log gained no row, wait first until the row of every decision answered so far is there. A hook row still in the queue then can't be counted as new.

They import only what's direct on `develop`: `authorizerpb`, `grpc` and its health package, `dbtest` and `pgx`. They can't pass until group 8.

Only `specs/authorizer-server/spec.md` is locked, and in it only the scenarios with no marker. The `deploy-flow` delta is checked with `docker compose config`.

**Why the gateway's check isn't locked.** Its tests need Envoy's types, which aren't in `go.mod` when the tests are vetted, and `go mod tidy -diff` must stay empty then. Its scenarios are unit tests, marked "(unit test)" in the spec, through `bufconn` with `CheckRequest`s shaped as the spike recorded v1.7.0 sending them. AURO-8's walkthrough covers the real gateway.

**Unit tests** in `make check`:

- `internal/authorizer`: every step of "How `Decide` runs" with fakes for `Rules`, `Log`, `Deferred` and `Approvals`, including each cause of `unavailable`, the record check, the three `Approvals` calls in order, and the latency summary's percentiles.
- `internal/decisionlog`: on `dbtest` as `auro_authorizer` through `PoolAs`, so the grants and row-level security apply. Each column, an observed actor and person, an unknown resource, `before` rolling back, and a token that appears in no column. The queue's order, full, retry of each kind of failure, a retry that meets its own row, drop, drain, and the count a drain leaves.
- `internal/registry`: `ObservePrincipal` as `auro_authorizer`: an identity it knows, a retired principal's, a new one of each principal type, two calls at once for one subject, and one racing a sign-in for the same subject.
- `internal/authorizerrpc`: each enum and field both ways against `policy`, the status table, and a log capture showing no request value.
- `internal/extauthz`: the spec's "(unit test)" scenarios, and a benchmark of building a request from a 64 KiB and a 1 MiB body.
- `cmd/authorizer`: the rebuild's timing with an injected clock, a failed build keeping the last good rules, and readiness with a hook record that has waited over 60 seconds.

**Local check, before the final PR.** With `make up` and `make db-reset`, the binary run with the local login's `DATABASE_URL` reports ready within 10 seconds, and the locked tests pass with `-tags acceptance`.

**Walkthrough, DAE, after the final PR merges.** After a deploy from `develop`, `authorizer` shows healthy in Coolify, which means it holds DAE's rules, and its log holds `authorizer.rules_loaded` with DAE's apply. From the `connect` container, a Python one-liner opens a connection to `authorizer:9090`, because nothing on DAE calls a service by name yet. The result goes on the merged PR. The first real decisions there are AURO-76's.

## Non-functional requirements

- **Performance.** The Authorizer's time from receipt to answer stays under 50 ms at p95 for a gateway decision (ADR-029's budget, with no redaction yet). `authorizer.latency` reports it wherever the Authorizer runs, and AURO-8's walkthrough measures it through the gateway. On the hook, nothing touches the database before the answer once group 9 lands. The adapter reads the whole body to find `model`, and the benchmark keeps a 64 KiB body under 1 ms. A row costs a lookup for its actor, one for its person, one read for its other ids, and one insert.
- **Security.** Fail closed at every step: an invalid request, one the log couldn't hold, no rules, stale rules, a failed write, a full queue, a missing `Approvals`, an ended context, an absent identity value, a result that isn't `allow`, and a panic all block. Identity comes only from the four named values (decision 4). An approval token is a `policy.Token`, never stored and never logged, and no `authorizerpb` message is logged or formatted. The port is never published. Anything that can reach it can call any service on it (decision 3), so TM-AZ-1 stays Open.
- **Privacy.** Metadata only (ADR-022). The body is decoded for `model` and dropped, and is never logged or stored. No log line carries a subject, a ref, a finding or a header value. The row holds what AURO-89's table allows.
- **Accessibility.** N/A. There's no UI.

## Rollout and rollback

| Step | What changes where it runs |
|---|---|
| Groups 1 to 9 | Nothing. They merge into the feature branch, and no environment runs a feature branch |
| Before the final PR merges | On DAE, the Authorizer's login exists, by AURO-19's step in `docs/DEPLOYMENT.md`, and `AURO_AUTHORIZER_DATABASE_URL` is set in Coolify (task 10.3). Without the value the next deploy fails, because `coolify.yaml` refuses to start |
| The final PR | DAE runs the Authorizer after the next deploy from `develop`. It shows unhealthy until DAE's database holds AURO-19's seed. Today's seed has placeholders where the rules' Cedar goes, so the ruleset is refused, and the seed can't run twice, so DAE's database is rebuilt (task 10.4). Connect's batches start getting answers once AURO-76 sets `AURO_AUTHORIZER_ADDR` |
| AURO-8, later | Laptops and the gateway: a model call is decided first |

Rollback is `IMAGE_TAG` set to an earlier build on DAE whose Authorizer serves. Past this change it's a revert of the final PR, not a tag, because an earlier build's stub would restart in a loop (decision 13). Decision rows already written stay: the log is append-only.

## Observability

| Event | Level | Fields |
|---|---|---|
| `authorizer.decided` | INFO | `decision_id`, `entry_point`, `kind`, `result`, `reason_code`, `apply_id`, `latency_ms`, `write_ms`, `queued` |
| `authorizer.refused` | WARN | `entry_point`, and the refusal's text. From `Decide`, and from the gateway's check when an identity value is missing |
| `authorizer.unavailable` | ERROR | `entry_point`, and `cause`: `no_ruleset`, `write_failed`, `queue_full`, `no_approvals`, `approval_failed` or `cancelled` |
| `authorizer.unknown_label` | WARN | `decision_id`, and each of the request's labels as vendor, account and id |
| `authorizer.latency` | INFO | `entry_point`, `count`, and `p50_ms`, `p95_ms` and `max_ms` of receipt to answer |
| `authorizer.rules_loaded` | INFO | `apply_id`, `build_ms`, `warnings` |
| `authorizer.rules_warning` | WARN | The warning, which names a policy or a registry row |
| `authorizer.rules_failed` | ERROR | The error, which names a policy or a registry row, never a request value |
| `decisionlog.queue_full`, `decisionlog.write_failed`, `decisionlog.record_dropped` | ERROR | `decision_id`, and the SQLSTATE where there is one |
| `decisionlog.records_lost` | ERROR | `count`, at shutdown, when the drain left any |

Each gRPC call is logged with its method, status and duration, and nothing from its message. The three `authorizer.rules_*` events go when AURO-107's `policy.*` events arrive.

**If this is wrong, how we'd know within an hour.** Before merge, a locked test fails. On DAE, the Authorizer shows unhealthy in Coolify, or Connect's batches answer 503 and `authorizer.unavailable` names the cause. A wrong row shows on the console's decisions screen beside the seed's.

## Risks

- **Size against the dates.** High. About 3,500 lines from one person in the eleven working days from 11 Nov to the freeze, beside AURO-7, AURO-8, plan reviews and other plans' locked tests. Group 9 is cut first, by a plan PR. Scene 2 would then write its rows before answering, so the cut also needs an exception to ADR-021 and ADR-023. The sizes are estimates: AURO-64's reader in `internal/decisionlog` alone ran to 508 lines, and a group that passes 600 is split, which needs no amendment (ADR-007).
- **DAE's rules need a rebuilt database.** High. No task in AURO-19's plan reseeds DAE, and a rebuild drops what AURO-64 and AURO-76 have put there. Task 10.4 does it with Thahsan's go-ahead, and AURO-8's DAE group waits on it.
- **AURO-8 waits for this change.** High. Its wiring needs this change and AURO-19 on `develop`, where AURO-7 has been since 11 Nov. If AURO-19 lands on its hard date, Thu 19 Nov, this change's final PR follows it, and AURO-8 then has about four working days to the freeze for its wiring, DAE and UAT groups, with Poya on Tue 24 Nov. Preparing group 8 on AURO-19's feature branch shortens that ("I'm not sure about").
- **Scene 4 has nothing behind `Approvals`.** High, and outside this change. T-006 (AURO-30) and T-004 (AURO-28) are Todo with no plan. Until one fills the interface, a gated call answers `unavailable`, on a model route and through ExtMcp alike.
- **Nobody checks this change independently.** Medium. Under ADR-008's exception (#155), Thahsan writes the plan, its locked tests and the code. The locked tests, the walkthroughs and `/self-review` are the checks left, and CI's `approvals` job fails on the final PR.
- **AURO-19's final PR lands late.** Medium. Group 8 can't merge without it. After the split it's four groups, with 19 Nov as its own hard date, and groups 1 to 7 and 9 need nothing from it.
- **`authorizer:9090` may not resolve on DAE.** Medium. Coolify's docs say names on its predefined network can be prefixed, and nothing on DAE calls a service by name yet. AURO-7's DAE walkthrough finds out first, for `agentgateway`, and this change's walkthrough checks its own name.
- **One record that can't be written stops the hook.** Low. A failure that isn't about the row's data is retried with no cap (decision 10), so the queue fills behind it and the hook denies until a restart, which loses what's queued. It fails closed, `decisionlog.write_failed` names the decision and the SQLSTATE on every try, and the container shows unhealthy after 60 seconds (decision 13).
- **A row whose answer doesn't reach the caller.** Low. On the gateway and Connect the log can show an `allow` for a call that was blocked: the write commits and still fails, or the answer arrives after the caller stopped waiting ("How `Decide` runs"). It fails closed, the write isn't retried, and `Check`'s own deadline keeps the gateway's window to an answer already on its way (decision 14). Once approvals exist it also spends a token on nothing, or leaves a pending call with no approval id, which are T-006's (decision 8).
- **A rollback by tag past this change loops the stub.** Low. An earlier build's Authorizer exits at once, and `unless-stopped` restarts it. `docs/DEPLOYMENT.md` says a rollback names a build whose Authorizer serves (decision 13).
- **A later agentgateway release changes what the 11 Nov run found.** Low. The adapter depends on how the four values, `headers_to_remove` and `route` behave in v1.7.0. Moving the pin is AURO-7's and AURO-8's stop and amend, and the run's checks are the ones to repeat.
- **The database is on the gateway's path.** Medium. A slow or stopped Postgres blocks every model call. That's ADR-021's choice, and it fails closed.
- **A new apply takes 5 minutes to bite.** Low. Until AURO-107, and nothing applies before R-003.
- **A large body.** Low. Reading 8 MiB to find `model` could take most of the 50 ms. The benchmark measures it.
- **D-003 lands after Demo 1.** Low. A caller the registry doesn't hold is observed as an `agent`, and the claims stay B-002's choice in gateway config. A registered vendor agent is evaluated as one, because AURO-19's `Resolve` takes its type from the registry (#241).

## Stop and amend, specific to this plan

- A new agentgateway pin that changes how the four values, `headers_to_remove` or `route` behave.
- AURO-107 on `develop` before group 8 starts (task 8.6).
- A write to `registry` that `registry.ObservePrincipal` doesn't cover.
- Reading any claim by name in Go.
- Any change to `auro.authorizer.v1` or `internal/policy`'s types.
- D-002 changing `Holder`, `Resolve`, `Evaluate`, `Approval`, `BuiltAt`, `Build`, `Swap`, `registry.Ruleset` or `registry.LatestApply` so group 8 can't fill `Rules` as written.
- A new dependency beyond go-control-plane and what it brings.
- A migration, or a grant `auro_authorizer` doesn't hold.
- Anything that opens an approval or consumes a token for real: that's the approvals tickets'.
- TLS, a published port, or a caller credential.
- An edit to `config/agentgateway/`, `deploy/compose/compose.yaml` or `repo-scaffolding`: that's AURO-7's and AURO-8's.
- AURO-8 or AURO-62 archiving a change to the `deploy-flow` requirement this plan's delta modifies, before this change does. The delta then carries their text, as it has carried AURO-7's since 11 Nov.
- A service name that doesn't resolve on DAE's network, so `authorizer:9090` isn't an address there.

## Alternatives considered

- **Wait for D-002 and plan the server on its types.** Rejected, in decision 1.
- **Keep the gateway wiring here,** as the first draft did. Rejected after the plan review: DAE deploys only from `develop`, so nothing here would run anywhere until AURO-7 and AURO-8 landed.
- **The wiring in AURO-7,** as the second draft had it. Rejected by Thahsan on 10 Nov, in AURO-7's plan: its identity values come from AURO-8's claims, and its walkthrough needs AURO-8's agent client.
- **The gateway check in the gateway's own CEL rules.** Rejected by AURO-25 for the same reason: a second copy of the rules, deciding outside the one engine, with nothing logged.

## I'm not sure about

Drafted on 10 Nov 2026, revised that day after the plan review, and six times on 11 Nov: after AURO-7's plan merged, after a second review, and after each of the four reviews on the plan PR. Amended that evening by a plan PR, once AURO-7 reached `develop` (#178), so the `deploy-flow` delta carries its text. Amended again on 13 Nov, after AURO-19's #241, so the actor's type on the gateway matches its `Resolve`. The first group is Thahsan's answers. The second is what the draft couldn't settle, each with a proposal. Thahsan adds his own on the plan PR.

**Answered by Thahsan:**

- **Approvals.** Interfaces only. A gate or a token is `unavailable` until the approvals tickets (decision 8).
- **The hook's queue.** In this change, as the last group (decision 10). Kept on 11 Nov, with HK-001 still unplanned.
- **The gateway wiring.** First "in this change, after AURO-7". After the review, out of this change. On 10 Nov, into AURO-8 (AURO-7's plan), so this change reaches `develop` and DAE on its own.
- **Knowing the caller.** The private network only, with `gateway` refused over gRPC. TM-AZ-1 stays Open (decision 3).
- **Review.** Thahsan reviews this plan and writes its locked tests, under ADR-008's exception for AURO-7, AURO-8 and AURO-18 (#155). CI's `approvals` job fails on the final PR.
- **The timeout, and MCP.** 500 ms, and no `extAuthz` on an MCP gateway (AURO-7's decision 9).
- **Readiness once the timer goes.** It reads the ruleset's build time (decision 13).
- **The restart policy.** `unless-stopped`, chosen on 11 Nov after the second review, so a host reboot brings the Authorizer back (decision 13).
- **A failed hook write.** Retried with no cap unless the database refuses the row for its data, from the first review on the plan PR (decision 10).
- **A write that commits and still fails.** Stated, not retried, from the second review on the plan PR ("How `Decide` runs").
- **ADR-021.** Group 9 adds the hook rows that go unwritten outside a crash (decision 10).
- **A stuck hook write.** It makes the container unhealthy after 60 seconds (decision 13).
- **A late answer on the gateway.** `Check` gets a deadline of its own, 450 ms, from the third review on the plan PR (decision 14).
- **The actor's type on the gateway.** Answered on 13 Nov, from Thahsan's review of AURO-19's #229. The adapter still sends `agent`, and AURO-19's `Resolve` takes a registered caller's type, `agent` or `vendor_agent`, from the registry (#241). Any other registered type still denies `unknown_principal`. A caller the registry doesn't hold is still observed as an `agent`. `app`, and the scene 3 diagram in `docs/data-model.md`, which says `app`, wait for D-003.

**Open:**

- **Who rebuilds DAE's database, and when.** The Authorizer holds no rules there until it's done (task 10.4), and AURO-64's and AURO-76's seed changes wait on a rebuild too. Proposed: Thahsan, once, after AURO-19 is on `develop` and before this change's final PR merges.
- **The lookups by key stay in `internal/decisionlog`.** They're one read across areas, as AURO-64's reader makes, with the insert in `internal/registry` (decision 2). Proposed: accept it.
- **Preparing group 8 before AURO-19 lands.** Proposed: yes, locally on AURO-19's feature branch as its sub PRs merge, with nothing pushed until its final PR is on `develop`, as you answered for AURO-107 on #153. Task 8.1 wires `Resolve` in only once AURO-19's group 2b (#241) is on that branch, as AURO-19's `tasks.md` asks, so the Applicant helper isn't denied `unknown_principal` on the gateway. It has been since #249 on 13 Nov.
- **Who plans T-006, and when.** Plane, read on 11 Nov, gives the Authorizer's half of approvals to T-006 (AURO-30, Thahsan, depends on T-004) and the service to T-004 (AURO-28, Piyal). AURO-89 and `docs/data-model.md` say T-004 for both. Both are Todo with no plan, and scene 4 waits on them.
- **The gateway's contract in one place.** The headers, the four values and `route` are shared by AURO-8, AURO-25 and every agent that calls the gateway. Today they live in three plans: this one, AURO-7's decision 9 and AURO-8's draft. Proposed: one short ADR on `develop`, now that the v1.7.0 run is done, so the contract outlives the plans.
- **The headers.** `x-auro-data-classes` and `x-auro-purpose` are new here (decision 6). An agent that leaves personal information undeclared reaches Model X. Is that acceptable for Demo 1, and are these the names?
- **A request that names a person its token doesn't carry.** AURO-89 says it denies. Here nothing in a request can name a person, so it's decided for the agent alone. Proposed: that's enough, and no header is refused by name.
- **The gateway's check isn't locked,** though AURO-89 says D-001's plan locks the gateway's half. Putting go-control-plane on `develop` first, under its own ticket, would let it be locked. Proposed: unit tests here, and AURO-8's walkthrough.
- **Who takes the parity test and registers `extmcp`.** Proposed: whichever of this change, AURO-25 and AURO-107 lands last, which is likely AURO-107. #141 first gave the test to D-001.
- **What an alert is.** Proposed: the container turns unhealthy in Coolify (decision 13). Is there a channel you'd rather it reached?
- **The NUL check's home.** Proposed: here now, and in `Validate` by a follow-up, since `policytest.Fake` and every other caller would then refuse it too.
- **Who files TM-AZ-1's ticket,** and whether it's mutual TLS or a network policy for the pilot.
- **One plan in implementation.** ADR-007 allows one. AURO-7 and AURO-8 are Thahsan's too, and AURO-4 is still closing.
