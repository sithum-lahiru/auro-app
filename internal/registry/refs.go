package registry

import "github.com/google/uuid"

// The references other areas show for a registry row. decisionlog and approvals
// join the registry for these columns only, and return these types, so the API
// maps each kind once (AURO-64's design.md).

// PrincipalRef names a principal. DisplayName is nil for one with no name.
type PrincipalRef struct {
	ID          uuid.UUID
	Type        string
	DisplayName *string
}

// ResourceRef names a resource.
type ResourceRef struct {
	ID          uuid.UUID
	Type        string
	DisplayName *string
}

// RuleRef names a rule. Description is its plain-language line.
type RuleRef struct {
	ID          uuid.UUID
	Key         string
	Description *string
}

// GroupRef names a group, by its key and display name.
type GroupRef struct {
	ID          uuid.UUID
	Key         string
	DisplayName *string
}

// PolicyRef names a policy.
type PolicyRef struct {
	ID      uuid.UUID
	Key     string
	Name    *string
	Version *string
}

// NewPrincipalRef is nil when id is, for a reference a row doesn't have.
func NewPrincipalRef(id *uuid.UUID, typ string, name *string) *PrincipalRef {
	if id == nil {
		return nil
	}
	return &PrincipalRef{ID: *id, Type: typ, DisplayName: name}
}

// NewResourceRef is nil when id is.
func NewResourceRef(id *uuid.UUID, typ string, name *string) *ResourceRef {
	if id == nil {
		return nil
	}
	return &ResourceRef{ID: *id, Type: typ, DisplayName: name}
}

// NewRuleRef is nil when id or key is. A LEFT JOIN that finds no rule leaves both
// nil, and the key is never null on a rule that exists.
func NewRuleRef(id *uuid.UUID, key, description *string) *RuleRef {
	if id == nil || key == nil {
		return nil
	}
	return &RuleRef{ID: *id, Key: *key, Description: description}
}

// NewPolicyRef is nil when id or key is.
func NewPolicyRef(id *uuid.UUID, key, name, version *string) *PolicyRef {
	if id == nil || key == nil {
		return nil
	}
	return &PolicyRef{ID: *id, Key: *key, Name: name, Version: version}
}

// NewGroupRef is nil when id or key is.
func NewGroupRef(id *uuid.UUID, key, displayName *string) *GroupRef {
	if id == nil || key == nil {
		return nil
	}
	return &GroupRef{ID: *id, Key: *key, DisplayName: displayName}
}
