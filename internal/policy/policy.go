// Package policy is the Authorizer's decision contract: what every way in
// asks, and what it gets back (ADR-009, ADR-029). It mirrors
// auro.authorizer.v1, except Preview. The evaluator arrives with D-002.
//
// Every implementation of Decide has this signature, and each caller declares
// its own one-method interface for it (ADR-028):
//
//	Decide(ctx context.Context, r Request) (Decision, error)
//
// When err is nil, the Decision is the answer and it is recorded, or for a
// hook decision recorded or queued to be (ADR-021, ADR-023).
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

import (
	"log/slog"

	"github.com/google/uuid"
)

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

func (Token) String() string               { return "[redacted]" }
func (Token) GoString() string             { return `"[redacted]"` }
func (Token) LogValue() slog.Value         { return slog.StringValue("[redacted]") }
func (Token) MarshalText() ([]byte, error) { return []byte("[redacted]"), nil }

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
	Policy     string // registry.policy.key, an in-scope policy holding the rule (ADR-037)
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
