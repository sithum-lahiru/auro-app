package policy

import (
	"errors"

	"github.com/google/uuid"
)

// ErrRefused is wrapped by every error that refuses a ruleset: Build's, and
// registry.Ruleset's for a row it can't read as a plain value. The message
// names the policy's @id or the registry row, never a request value.
var ErrRefused = errors.New("policy: ruleset refused")

// Ref names a registered principal, group or resource by its type and registry
// key.
type Ref struct {
	Type string // person, app, agent, vendor_agent, group, model, data_source, tool, system
	Key  string
}

// Source is one applied ruleset as plain values, read by registry.Ruleset.
// Nothing in it is checked yet: Build checks it, and refuses it whole.
type Source struct {
	ApplyID    uuid.UUID
	Principals []PrincipalRow // registered only: declared or seeded, active
	Identities []IdentityRow
	Groups     []string // registered group keys
	Members    []MemberRow
	ClaimMaps  []ClaimMapRow
	Resources  []ResourceRow // registered only
	Tools      []ToolRow
	Labels     []LabelRow
	Policies   []PolicyRow // active policies, with or without rules
	Rules      []RuleRow   // active rules in active policies: one row per (rule, policy)
	Scopes     []ScopeRow  // the active policies' scopes
}

// PrincipalRow is a registered principal.
type PrincipalRow struct {
	Type     PrincipalType
	Key      string
	Owner    *Ref     // its accountable owner, when the owner is registered too
	Purposes []string // an agent's registry.principal.attributes.purposes; empty for any other type or when absent
	// PurposesIgnored is true when a type that holds no purposes has them set,
	// so Build can warn: the purpose rule never reads them.
	PurposesIgnored bool
}

// IdentityRow maps an issuer and subject to a registered principal.
type IdentityRow struct {
	Issuer    string
	Subject   string
	Principal Ref
}

// MemberRow is one registered principal in one registered group, from any
// source.
type MemberRow struct {
	Group     string
	Principal Ref
}

// ClaimMapRow maps a signed token's group claim value, under an issuer, to a
// registered group.
type ClaimMapRow struct {
	Issuer     string
	ClaimValue string
	Group      string
}

// ResourceRow is a registered resource. A null residency or coverage stays
// visible, so Build can refuse the row by name rather than guess a value.
type ResourceRow struct {
	Type               ResourceType
	Key                string
	System             string // the system's key, whatever its state; "" when none. Build refuses a data source or tool whose system isn't registered, and a data source with none
	DataClasses        []DataClass
	Residency          *string // nil when the row has none
	Coverage           []string
	HasCoverage        bool     // false when the row's coverage is null
	Purposes           []string // a data source's registry.resource.attributes.purposes; empty for any other type or when absent
	PurposesIgnored    bool     // as PrincipalRow's: purposes set on a type that holds none
	Approval           string   // the current registry.model_approval's status; "" when none
	AllowedDataClasses []DataClass
}

// ToolRow maps a connector's tool to its registered tool key.
type ToolRow struct {
	Tool Tool
	Key  string
}

// LabelRow maps a vendor's label to a data class (registry.label_mapping).
type LabelRow struct {
	Label     Label
	DataClass DataClass
}

// PolicyRow is an active policy.
type PolicyRow struct {
	Key     string
	Version string // "" when null
	Origin  string // auro_default or custom
}

// RuleRow is one active rule in one active policy. Source is its whole Cedar
// policy, annotations included, as apply writes registry.rule.condition; ""
// when the condition is null. A rule in two policies is two rows with the same
// Key and Source.
type RuleRow struct {
	Key     string
	Policy  string // registry.policy.key
	Version string // registry.policy.version; "" when null
	Source  string
}

// Scope is a policy's scope, kind to values: registry.policy_scope's
// target_kind, which is principal_type, principal, group, resource or
// data_class. Values within a kind are OR'd and kinds are AND'd. An empty
// Scope means every request.
type Scope map[string][]string

// ScopeRow is one value of an active policy's scope. Value is a key; for a
// principal or a resource it's "<type>:<key>". It's "" when the registry row
// names nothing, or has the wrong column filled, and Build refuses it.
type ScopeRow struct {
	Policy string // registry.policy.key
	Kind   string
	Value  string
}
