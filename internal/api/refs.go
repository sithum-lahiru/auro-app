package api

import (
	"github.com/Type-B-Digital/auro/internal/api/generated"
	"github.com/Type-B-Digital/auro/internal/registry"
)

// The registry's references as the contract names them, shared by decisions and
// approvals. A nil reference stays absent.

func principalRef(r registry.PrincipalRef) generated.PrincipalRef {
	return generated.PrincipalRef{Id: r.ID, Type: generated.PrincipalType(r.Type), DisplayName: r.DisplayName}
}

func optionalPrincipal(r *registry.PrincipalRef) *generated.PrincipalRef {
	if r == nil {
		return nil
	}
	p := principalRef(*r)
	return &p
}

func resourceRef(r *registry.ResourceRef) *generated.ResourceRef {
	if r == nil {
		return nil
	}
	return &generated.ResourceRef{Id: r.ID, Type: generated.ResourceType(r.Type), DisplayName: r.DisplayName}
}

func ruleRef(r *registry.RuleRef) *generated.RuleRef {
	if r == nil {
		return nil
	}
	return &generated.RuleRef{Id: r.ID, Key: r.Key, Description: r.Description}
}

func groupRef(r *registry.GroupRef) *generated.GroupRef {
	if r == nil {
		return nil
	}
	return &generated.GroupRef{Id: r.ID, Key: r.Key, DisplayName: r.DisplayName}
}

func policyRef(r *registry.PolicyRef) *generated.PolicyRef {
	if r == nil {
		return nil
	}
	return &generated.PolicyRef{Id: r.ID, Key: r.Key, Name: r.Name, Version: r.Version}
}
