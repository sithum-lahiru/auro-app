package identity

import (
	"fmt"
	"slices"
)

// Claims is what Auro takes from a verified ID token.
type Claims struct {
	Issuer  string
	Subject string
	Name    string
	// HasName is false when the token carries no name, so sign-in keeps the name it
	// already has rather than replacing it.
	HasName bool
	// Roles holds only Auro's roles. Anything else the issuer sends is dropped.
	Roles []string
	// Groups holds the groups claim's values as the issuer sent them.
	Groups []string
	// HasGroups is false when the token has no groups claim. Entra leaves the claim
	// out when someone is in too many groups, so its absence must not read as none.
	HasGroups bool
	// LogoutHint is the value of the issuer's logout hint claim, or "" when the
	// issuer names none or the token's claim is missing or not a string.
	LogoutHint string
}

// roles are the contract's Role values.
var roles = []string{"admin", "approver", "auditor"}

// claims maps a token's raw claims through this issuer's claim names.
func (n claimNames) claims(issuer string, raw map[string]any) (Claims, error) {
	subject, _ := raw[n.Subject].(string)
	if subject == "" {
		return Claims{}, fmt.Errorf("the token has no %s claim", n.Subject)
	}
	c := Claims{Issuer: issuer, Subject: subject}
	if n.Name != "" {
		if name, _ := raw[n.Name].(string); name != "" {
			c.Name, c.HasName = name, true
		}
	}
	if n.Roles != "" {
		values, _ := stringValues(raw[n.Roles])
		for _, v := range values {
			if slices.Contains(roles, v) && !slices.Contains(c.Roles, v) {
				c.Roles = append(c.Roles, v)
			}
		}
	}
	if n.Groups != "" {
		c.Groups, c.HasGroups = stringValues(raw[n.Groups])
	}
	if n.LogoutHint != "" {
		c.LogoutHint, _ = raw[n.LogoutHint].(string)
	}
	return c, nil
}

// stringValues reads a claim that is a list of strings or a single string. ok is
// false when the claim is missing or is neither, so a malformed groups claim
// changes no memberships.
func stringValues(v any) (values []string, ok bool) {
	switch v := v.(type) {
	case string:
		return []string{v}, true
	case []any:
		for _, e := range v {
			if s, isString := e.(string); isString {
				values = append(values, s)
			}
		}
		return values, true
	}
	return nil, false
}
