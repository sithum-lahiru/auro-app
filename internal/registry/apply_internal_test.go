package registry

import (
	"testing"

	"github.com/Type-B-Digital/auro/internal/policy"
	"github.com/Type-B-Digital/auro/internal/policy/repo"
)

// The policy hash ignores the order of each scope kind's values, and nothing
// else (design.md, decision 4 and its test strategy). If it followed that
// order, a policy whose group list was reordered would count as changed on
// every apply, and "the same commit twice" would write it again (Piyal, S1 on
// #570).
// The read-back's refusal names the least key whose rows differ, whatever the
// order the rows come in (Thahsan, #575).
func TestDiffers(t *testing.T) {
	key := func(row policy.ScopeRow) string { return row.Policy + "'s " + row.Kind }
	wrote := []policy.ScopeRow{
		{Policy: "northwind-access", Kind: "group", Value: "finance-leads"},
		{Policy: "staff-models", Kind: "principal", Value: "person:jordan.blake"},
	}
	if got, ok := differs(wrote, []policy.ScopeRow{wrote[1], wrote[0]}, key); ok {
		t.Errorf("the same rows in another order differ at %q", got)
	}
	for name, tc := range map[string]struct {
		read []policy.ScopeRow
		want string
	}{
		"a value":          {[]policy.ScopeRow{wrote[0], {Policy: "staff-models", Kind: "principal", Value: "person:avery.lee"}}, "staff-models's principal"},
		"a row read twice": {append([]policy.ScopeRow{wrote[0]}, wrote...), "northwind-access's group"},
		"a row missing":    {wrote[1:], "northwind-access's group"},
		"two keys":         {[]policy.ScopeRow{{Policy: "staff-models", Kind: "group", Value: "auditors"}}, "northwind-access's group"},
	} {
		if got, ok := differs(tc.read, wrote, key); !ok || got != tc.want {
			t.Errorf("%s: differs = %q, %v; want %q", name, got, ok, tc.want)
		}
	}
}

func TestPolicyHash(t *testing.T) {
	northwind := func() repo.Policy {
		return repo.Policy{
			Key: "northwind-access", Name: "Northwind access", Origin: repo.OriginCustom, Version: "0.1.0",
			MapsTo: []string{"privacy-act"}, Rules: []string{"staff-use-models", "finance-reads"},
			Scope:  policy.Scope{"group": {"finance-leads", "auditors"}, "principal_type": {"agent", "vendor_agent"}},
			Status: "active",
		}
	}
	want := policyHash(northwind())

	reordered := northwind()
	reordered.Scope = policy.Scope{"principal_type": {"vendor_agent", "agent"}, "group": {"auditors", "finance-leads"}}
	if got := policyHash(reordered); got != want {
		t.Errorf("reordering the scope's values changed the hash from %s to %s", want, got)
	}

	for name, change := range map[string]func(*repo.Policy){
		"the name":         func(p *repo.Policy) { p.Name = "Northwind staff access" },
		"the origin":       func(p *repo.Policy) { p.Origin = repo.OriginAuro },
		"the version":      func(p *repo.Policy) { p.Version = "0.2.0" },
		"the base version": func(p *repo.Policy) { p.BaseVersion = "0.1.0" },
		"maps_to":          func(p *repo.Policy) { p.MapsTo = nil },
		"a scope value":    func(p *repo.Policy) { p.Scope["group"] = []string{"finance-leads"} },
		"a scope kind":     func(p *repo.Policy) { delete(p.Scope, "principal_type") },
		"a rule":           func(p *repo.Policy) { p.Rules = p.Rules[:1] },
		"the rules' order": func(p *repo.Policy) { p.Rules = []string{p.Rules[1], p.Rules[0]} },
		"the status":       func(p *repo.Policy) { p.Status = "not_applied" },
	} {
		p := northwind()
		change(&p)
		if policyHash(p) == want {
			t.Errorf("changing %s left the hash as it was", name)
		}
	}
}
