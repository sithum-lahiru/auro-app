package policy

import (
	"slices"
	"strings"

	"github.com/cedar-policy/cedar-go"
	"github.com/cedar-policy/cedar-go/types"
)

// originAuro is registry.policy.origin for an Auro default.
const originAuro = "auro_default"

// rank orders a client's own policy before an Auro default.
func (p policyState) rank() int {
	if p.origin == originAuro {
		return 1
	}
	return 0
}

// ruleSet is which of AURO-89 decision 2's three sets a rule is in.
type ruleSet int

const (
	decidingSet ruleSet = iota
	routeSet
	gateSet
)

// sets is the three sets for one combination of in-scope policies.
type sets [3]*cedar.PolicySet

// inScope is the policies in scope for one side of c, as principal on resource,
// sorted by key. A policy is in scope when every kind in its scope has a value
// that matches; one with no scope always is.
func (s *Snapshot) inScope(ents types.EntityGetter, c Call, principal, resource Ref) []string {
	var keys []string
	for _, k := range s.policyKeys {
		if s.covers(s.policies[k].scope, ents, c, principal, resource) {
			keys = append(keys, k)
		}
	}
	return keys
}

func (s *Snapshot) covers(scope Scope, ents types.EntityGetter, c Call, principal, resource Ref) bool {
	for kind, values := range scope {
		if !slices.ContainsFunc(values, func(v string) bool { return matches(kind, v, ents, c, principal, resource) }) {
			return false
		}
	}
	return true
}

// matches says whether one scope value matches: the side's principal, its type
// or a group it's in as ents resolves it (claims replace registry groups); the
// resource or the system holding it; or a data class the call carries.
func matches(kind, value string, ents types.EntityGetter, c Call, principal, resource Ref) bool {
	typ, key, _ := strings.Cut(value, ":")
	switch kind {
	case "principal_type":
		return value == principal.Type
	case "principal":
		return typ == principal.Type && key == principal.Key
	case "group":
		return hasParent(ents, principal, Ref{Type: "group", Key: value})
	case "resource":
		return typ == resource.Type && key == resource.Key || hasParent(ents, resource, Ref{Type: typ, Key: key})
	case "data_class":
		return slices.Contains(c.DataClasses, DataClass(value))
	}
	return false
}

func hasParent(ents types.EntityGetter, child, parent Ref) bool {
	e, ok := ents.Get(uid(child))
	return ok && e.Parents.Contains(uid(parent))
}

// setsFor is the three sets holding the rules of the policies keys names,
// built on first use and cached for the snapshot's life.
func (s *Snapshot) setsFor(keys []string) *sets {
	id := strings.Join(keys, ",")
	if v, ok := s.cache.Load(id); ok {
		return v.(*sets)
	}
	st := &sets{cedar.NewPolicySet(), cedar.NewPolicySet(), cedar.NewPolicySet()}
	for key, r := range s.rules {
		if slices.ContainsFunc(r.policies, func(p string) bool { return slices.Contains(keys, p) }) {
			st[r.set].Add(cedar.PolicyID(key), r.policy)
		}
	}
	v, _ := s.cache.LoadOrStore(id, st)
	return v.(*sets)
}

// CachedSets is how many combinations of in-scope policies the snapshot has
// built sets for.
func (s *Snapshot) CachedSets() int {
	n := 0
	s.cache.Range(func(_, _ any) bool { n++; return true })
	return n
}

// SharedRules is how many rules more than one active policy holds.
func (s *Snapshot) SharedRules() int {
	n := 0
	for _, r := range s.rules {
		if len(r.policies) > 1 {
			n++
		}
	}
	return n
}

// PolicySummary is what the snapshot log says about one active policy.
type PolicySummary struct {
	Key, Version string
	Rules        int   // the active rules it holds
	Scope        Scope // nil when it has none
}

// Policies is the active policies, sorted by key, each with its version, rule
// count and scope.
func (s *Snapshot) Policies() []PolicySummary {
	out := make([]PolicySummary, len(s.policyKeys))
	for i, k := range s.policyKeys {
		p := s.policies[k]
		out[i] = PolicySummary{Key: k, Version: p.version, Rules: p.rules, Scope: p.scope}
	}
	return out
}

// ScopeText is the scope as kind=value pairs, sorted, or "" for none. A
// person's key comes from their name, so a scope on a person reads
// principal=person (ADR-022): the Authorizer logs this on every rebuild.
func (p PolicySummary) ScopeText() string {
	var pairs []string
	for kind, values := range p.Scope {
		for _, v := range values {
			if strings.HasPrefix(v, string(PrincipalPerson)+":") {
				v = string(PrincipalPerson)
			}
			pairs = append(pairs, kind+"="+v)
		}
	}
	slices.Sort(pairs)
	return strings.Join(pairs, ",")
}
