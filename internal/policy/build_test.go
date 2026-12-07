package policy_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/policy"
)

var applyID = uuid.MustParse("5eed0b00-0000-4000-8000-000000000001")

// northwind is a ruleset at Northwind's size, as registry.Ruleset reads it once
// group 3's packs land. Each call returns a fresh copy to change.
func northwind() policy.Source {
	us, ca := "US", "CA"
	person := func(key string) policy.Ref { return policy.Ref{Type: "person", Key: key} }
	rule := func(key, src string) policy.RuleRow {
		return policy.RuleRow{Key: key, Policy: "privacy-act-starter", Source: src}
	}
	return policy.Source{
		ApplyID: applyID,
		Principals: []policy.PrincipalRow{
			{Type: policy.PrincipalVendorAgent, Key: "applicant-helper"},
			{Type: policy.PrincipalAgent, Key: "intake-agent", Owner: &policy.Ref{Type: "person", Key: "maya.chen"}, Purposes: []string{"application_assessment"}},
			{Type: policy.PrincipalPerson, Key: "jordan.blake"},
			{Type: policy.PrincipalVendorAgent, Key: "m365-copilot"},
			{Type: policy.PrincipalPerson, Key: "maya.chen"},
			{Type: policy.PrincipalPerson, Key: "priya.nair"},
		},
		Groups: []string{"administrators", "auditors", "finance-leads"},
		Members: []policy.MemberRow{
			{Group: "administrators", Principal: person("priya.nair")},
			{Group: "auditors", Principal: person("maya.chen")},
			{Group: "finance-leads", Principal: person("jordan.blake")},
		},
		Resources: []policy.ResourceRow{
			{Type: policy.ResourceDataSource, Key: "applicant-files", System: "case-system", DataClasses: []policy.DataClass{"pii"},
				Residency: &ca, HasCoverage: true, Purposes: []string{"application_assessment"}},
			{Type: policy.ResourceSystem, Key: "case-system", DataClasses: []policy.DataClass{"pii"}, Residency: &ca, HasCoverage: true},
			{Type: policy.ResourceModel, Key: "model-x", Residency: &us, HasCoverage: true, Approval: "approved",
				AllowedDataClasses: []policy.DataClass{"internal", "public"}},
			{Type: policy.ResourceModel, Key: "model-y", Residency: &ca, HasCoverage: true, Approval: "approved",
				AllowedDataClasses: []policy.DataClass{"internal", "pii", "public"}},
		},
		Rules: []policy.RuleRow{
			rule("case-writes-need-approval", `@id("case-writes-need-approval") @rule("Writes to the case system need a Finance lead's approval.") @outcome("pending") @approvers("finance-leads") @expires("1d")
forbid (principal, action == Action::"write", resource == system::"case-system") unless { context.approved };`),
			rule("model-approval", `@id("model-approval") @rule("A model may only receive the data classes its current approval allows.")
forbid (principal, action == Action::"invoke", resource is model)
unless { resource.approval == "approved" && resource.allowed_data_classes.containsAll(context.data_classes) };`),
			rule("no-pii-export-by-vendor-agents", `@id("no-pii-export-by-vendor-agents") @rule("A vendor agent may not send personal information outside the agency.")
forbid (principal is vendor_agent, action == Action::"export", resource is data_source)
when { context.data_classes.contains(data_class::"pii") };`),
			rule("pii-to-approved-model", `@id("pii-to-approved-model") @rule("Personal information goes to a model approved for it.") @outcome("route") @route_to("model-y")
forbid (principal, action == Action::"invoke", resource is model)
when { context.data_classes.contains(data_class::"pii") && !resource.allowed_data_classes.contains(data_class::"pii") };`),
			rule("reads-only-for-a-held-purpose", `@id("reads-only-for-a-held-purpose") @rule("A data source is read only for a purpose it is held for.")
forbid (principal, action == Action::"read", resource is data_source)
when { context.purpose != "" && !resource.purposes.isEmpty() && !resource.purposes.contains(context.purpose) };`),
		},
	}
}

// editRule replaces old with new in a rule's condition, failing if old isn't there.
func editRule(t testing.TB, src *policy.Source, key, old, new string) {
	t.Helper()
	for i, r := range src.Rules {
		if r.Key == key && strings.Contains(r.Source, old) {
			src.Rules[i].Source = strings.Replace(r.Source, old, new, 1)
			return
		}
	}
	t.Fatalf("rule %s has no %q", key, old)
}

func resource(src *policy.Source, key string) *policy.ResourceRow {
	for i := range src.Resources {
		if src.Resources[i].Key == key {
			return &src.Resources[i]
		}
	}
	return nil
}

func TestBuild(t *testing.T) {
	t.Run("Northwind's ruleset", func(t *testing.T) {
		before := time.Now()
		s, err := policy.Build(northwind())
		if err != nil {
			t.Fatal(err)
		}
		if s.ApplyID() != applyID || s.BuiltAt().Before(before) || len(s.Warnings()) != 0 {
			t.Errorf("apply %s, built %s, warnings %q; want %s, after %s, none", s.ApplyID(), s.BuiltAt(), s.Warnings(), applyID, before)
		}
	})

	gate := "case-writes-need-approval"
	route := "pii-to-approved-model"
	refusals := []struct {
		name, names, reason string // the change, and the key and the words the one refusal must hold
		change              func(t *testing.T, src *policy.Source)
	}{
		{`a condition names data_class::"pi"`, "no-pii-export-by-vendor-agents", "the schema's data_class enum doesn't hold", func(t *testing.T, src *policy.Source) {
			editRule(t, src, "no-pii-export-by-vendor-agents", `data_class::"pii"`, `data_class::"pi"`)
		}},
		{"a gate loses @approvers", gate, "is a gate without both", func(t *testing.T, src *policy.Source) { editRule(t, src, gate, `@approvers("finance-leads")`, "") }},
		{"a gate loses @expires", gate, "is a gate without both", func(t *testing.T, src *policy.Source) { editRule(t, src, gate, `@expires("1d")`, "") }},
		{`@expires("0s")`, gate, "want a positive duration", func(t *testing.T, src *policy.Source) { editRule(t, src, gate, `"1d"`, `"0s"`) }},
		{`@expires("-1h")`, gate, "want a positive duration", func(t *testing.T, src *policy.Source) { editRule(t, src, gate, `"1d"`, `"-1h"`) }},
		{`@expires("soon")`, gate, "want a positive duration", func(t *testing.T, src *policy.Source) { editRule(t, src, gate, `"1d"`, `"soon"`) }},
		{"@expires longer than a time.Duration holds", gate, "want a positive duration", func(t *testing.T, src *policy.Source) {
			editRule(t, src, gate, `"1d"`, `"9223372036855ms"`)
		}},
		{"@approvers names an unregistered group", gate, "isn't a registered group", func(t *testing.T, src *policy.Source) {
			editRule(t, src, gate, `"finance-leads"`, `"finance-team"`)
		}},
		{"@approvers on a rule that isn't a gate", "model-approval", "carries @approvers or @expires", func(t *testing.T, src *policy.Source) {
			editRule(t, src, "model-approval", `@rule(`, `@approvers("finance-leads") @rule(`)
		}},
		{"@expires on a rule that isn't a gate", "model-approval", "carries @approvers or @expires", func(t *testing.T, src *policy.Source) {
			editRule(t, src, "model-approval", `@rule(`, `@expires("1d") @rule(`)
		}},
		{"@route_to names model-q", route, "isn't a registered model", func(t *testing.T, src *policy.Source) { editRule(t, src, route, `"model-y"`, `"model-q"`) }},
		{"@route_to without @outcome", route, "and @route_to together", func(t *testing.T, src *policy.Source) { editRule(t, src, route, `@outcome("route")`, "") }},
		{`@outcome("route") without @route_to`, route, "and @route_to together", func(t *testing.T, src *policy.Source) {
			editRule(t, src, route, `@route_to("model-y")`, "")
		}},
		{"a route outside invoke-on-model", route, "routes outside an invoke-on-model scope", func(t *testing.T, src *policy.Source) {
			editRule(t, src, route, `action == Action::"invoke"`, `action`)
		}},
		{`@outcome("allow")`, "model-approval", "want pending or route", func(t *testing.T, src *policy.Source) {
			editRule(t, src, "model-approval", `@rule(`, `@outcome("allow") @rule(`)
		}},
		{"@outcome on a permit", route, "puts @outcome on a permit", func(t *testing.T, src *policy.Source) { editRule(t, src, route, "forbid (", "permit (") }},
		{"a gate on a permit", gate, "puts @outcome on a permit", func(t *testing.T, src *policy.Source) { editRule(t, src, gate, "forbid (", "permit (") }},
		{"no @rule", "model-approval", "has no @rule", func(t *testing.T, src *policy.Source) {
			editRule(t, src, "model-approval", `@rule("A model may only receive the data classes its current approval allows.")`, "")
		}},
		{"no @id", "model-approval", "has no @id", func(t *testing.T, src *policy.Source) {
			editRule(t, src, "model-approval", `@id("model-approval")`, "")
		}},
		{"an @id that isn't the row's key", "no-pii-export-by-vendor-agents", "want its key", func(t *testing.T, src *policy.Source) {
			editRule(t, src, "no-pii-export-by-vendor-agents", `@id("no-pii-export-by-vendor-agents")`, `@id("case-writes-need-approval")`)
		}},
		// The spec's "a shared rule with two texts is refused".
		{"a shared rule with two texts", "case-files-stay-in-the-agency", "different text in policies northwind-access and northwind-records", func(t *testing.T, src *policy.Source) {
			const files = `@id("case-files-stay-in-the-agency") @rule(%q)
forbid (principal, action == Action::"call", resource == tool::"case-system.send-case-file");`
			src.Rules = append(src.Rules,
				policy.RuleRow{Key: "case-files-stay-in-the-agency", Policy: "northwind-access", Source: fmt.Sprintf(files, "A case file is never sent outside the agency.")},
				policy.RuleRow{Key: "case-files-stay-in-the-agency", Policy: "northwind-records", Source: fmt.Sprintf(files, "Case files stay in the agency.")})
		}},
		{"a principal_type scope that isn't one", "privacy-act-starter", `principal_type scope of "robot"`, func(t *testing.T, src *policy.Source) {
			src.Scopes = append(src.Scopes, policy.ScopeRow{Policy: "privacy-act-starter", Kind: "principal_type", Value: "robot"})
		}},
		{"a data_class scope the schema doesn't hold", "privacy-act-starter", `data_class scope of "pi"`, func(t *testing.T, src *policy.Source) {
			src.Scopes = append(src.Scopes, policy.ScopeRow{Policy: "privacy-act-starter", Kind: "data_class", Value: "pi"})
		}},
		{"a group scope not registered", "privacy-act-starter", `group scope of "old-team"`, func(t *testing.T, src *policy.Source) {
			src.Scopes = append(src.Scopes, policy.ScopeRow{Policy: "privacy-act-starter", Kind: "group", Value: "old-team"})
		}},
		{"a principal scope not registered", "privacy-act-starter", `principal scope of "agent:old-agent"`, func(t *testing.T, src *policy.Source) {
			src.Scopes = append(src.Scopes, policy.ScopeRow{Policy: "privacy-act-starter", Kind: "principal", Value: "agent:old-agent"})
		}},
		{"a principal scope naming a group", "privacy-act-starter", `principal scope of "group:auditors"`, func(t *testing.T, src *policy.Source) {
			src.Scopes = append(src.Scopes, policy.ScopeRow{Policy: "privacy-act-starter", Kind: "principal", Value: "group:auditors"})
		}},
		{"a resource scope not registered", "privacy-act-starter", `resource scope of "model:model-q"`, func(t *testing.T, src *policy.Source) {
			src.Scopes = append(src.Scopes, policy.ScopeRow{Policy: "privacy-act-starter", Kind: "resource", Value: "model:model-q"})
		}},
		{"a resource scope naming a principal", "privacy-act-starter", `resource scope of "agent:intake-agent"`, func(t *testing.T, src *policy.Source) {
			src.Scopes = append(src.Scopes, policy.ScopeRow{Policy: "privacy-act-starter", Kind: "resource", Value: "agent:intake-agent"})
		}},
		{"a scope row that names nothing", "privacy-act-starter", `group scope of ""`, func(t *testing.T, src *policy.Source) {
			src.Scopes = append(src.Scopes, policy.ScopeRow{Policy: "privacy-act-starter", Kind: "group"})
		}},
		// The spec's "an unknown scope kind is refused".
		{"a scope of an unknown kind", "privacy-act-starter", `team scope of "finance-leads"`, func(t *testing.T, src *policy.Source) {
			src.Scopes = append(src.Scopes, policy.ScopeRow{Policy: "privacy-act-starter", Kind: "team", Value: "finance-leads"})
		}},
		{"a condition holds two policies", "model-approval", "want exactly one", func(t *testing.T, src *policy.Source) {
			src.Rules[1].Source += "\n" + `@id("second-policy") @rule("A second.") permit (principal, action, resource);`
		}},
		{"a null condition", "model-approval", "has no condition", func(t *testing.T, src *policy.Source) { src.Rules[1].Source = "" }},
		{"a condition that doesn't parse", "model-approval", "doesn't parse", func(t *testing.T, src *policy.Source) {
			editRule(t, src, "model-approval", "unless {", "unless (")
		}},
		{"a rule the schema refuses", "model-approval", "fails the schema", func(t *testing.T, src *policy.Source) {
			editRule(t, src, "model-approval", `resource.approval`, `resource.hosted_in`)
		}},
		{"a data source in no system", "applicant-files", "is in no system", func(t *testing.T, src *policy.Source) { resource(src, "applicant-files").System = "" }},
		{"a tool in an unregistered system", "case-lookup", "which isn't registered", func(t *testing.T, src *policy.Source) {
			us := "US"
			src.Resources = append(src.Resources, policy.ResourceRow{Type: policy.ResourceTool, Key: "case-lookup", System: "old-system", Residency: &us, HasCoverage: true})
		}},
		{"a data source in a retired system", "applicant-files", "which isn't registered", func(t *testing.T, src *policy.Source) {
			src.Resources = slices.DeleteFunc(src.Resources, func(r policy.ResourceRow) bool { return r.Key == "case-system" })
		}},
		{"a resource with no residency", "model-x", "has no residency", func(t *testing.T, src *policy.Source) { resource(src, "model-x").Residency = nil }},
		{"a resource with null coverage", "model-x", "has no coverage", func(t *testing.T, src *policy.Source) { resource(src, "model-x").HasCoverage = false }},
		{"an entity the schema refuses", "intake-agent", "fails the schema", func(t *testing.T, src *policy.Source) {
			src.Principals[1].Owner = &policy.Ref{Type: "agent", Key: "intake-agent"}
		}},
	}
	for _, r := range refusals {
		t.Run(r.name, func(t *testing.T) {
			src := northwind()
			r.change(t, &src)
			s, err := policy.Build(src)
			if !errors.Is(err, policy.ErrRefused) || s != nil {
				t.Fatalf("Build = %v, %v; want no snapshot and an error wrapping ErrRefused", s, err)
			}
			if !strings.Contains(err.Error(), r.names) || !strings.Contains(err.Error(), r.reason) || strings.Count(err.Error(), "ruleset refused") != 1 {
				t.Errorf("err = %q, want one refusal naming %s for %q", err, r.names, r.reason)
			}
		})
	}

	// A scope can outlive its person: the row is retired, or fails the schema.
	// The refusal names the policy and never the person: it's logged on every
	// rebuild.
	t.Run("a refused scope on a person doesn't name them", func(t *testing.T) {
		for _, kind := range []string{"principal", "resource"} {
			src := northwind()
			src.Scopes = append(src.Scopes, policy.ScopeRow{Policy: "privacy-act-starter", Kind: kind, Value: "person:sam.lee"})
			_, err := policy.Build(src)
			if !errors.Is(err, policy.ErrRefused) || !strings.Contains(err.Error(), "privacy-act-starter has a "+kind+" scope") ||
				strings.Contains(err.Error(), "sam.lee") {
				t.Errorf("err = %v, want a refusal naming privacy-act-starter's %s scope and not the person", err, kind)
			}
		}
	})

	// The schema gives a person no owner, and nothing stops registry.principal
	// setting one (Thahsan, #266). The refusal says it's a person row and never
	// whose: it's logged on every rebuild.
	t.Run("a person the schema refuses isn't named", func(t *testing.T) {
		src := northwind()
		for i := range src.Principals {
			if src.Principals[i].Key == "maya.chen" {
				src.Principals[i].Owner = &policy.Ref{Type: "person", Key: "priya.nair"}
			}
		}
		_, err := policy.Build(src)
		if !errors.Is(err, policy.ErrRefused) || !strings.Contains(err.Error(), "a person row fails the schema") ||
			strings.Contains(err.Error(), "maya.chen") || strings.Contains(err.Error(), "priya.nair") {
			t.Errorf("err = %v, want a refusal of a person row naming neither person", err)
		}
	})

	// A rule in two policies is one rule: parsed once, holding both, sorted.
	t.Run("a shared rule is merged", func(t *testing.T) {
		src := northwind()
		for i := range src.Rules {
			src.Rules[i].Version = "0.1.0"
		}
		again := src.Rules[1]
		again.Policy, again.Version = "approved-models", "0.2.0"
		src.Rules = append(src.Rules, again)
		s, err := policy.Build(src)
		if err != nil {
			t.Fatal(err)
		}
		if got := policy.RulePolicies(s, "model-approval"); !slices.Equal(got, []string{"approved-models", "privacy-act-starter"}) {
			t.Errorf("model-approval is in %q, want approved-models and privacy-act-starter", got)
		}
		if got := policy.RulePolicies(s, "case-writes-need-approval"); !slices.Equal(got, []string{"privacy-act-starter"}) {
			t.Errorf("case-writes-need-approval is in %q, want privacy-act-starter alone", got)
		}
		if v, _ := policy.PolicyState(s, "approved-models"); v != "0.2.0" {
			t.Errorf("approved-models is at %q, want 0.2.0", v)
		}
	})

	t.Run("each scope value is kept on its policy", func(t *testing.T) {
		src := northwind()
		for _, sc := range []policy.ScopeRow{
			{Kind: "data_class", Value: "pii"}, {Kind: "group", Value: "auditors"}, {Kind: "principal", Value: "agent:intake-agent"},
			{Kind: "principal_type", Value: "agent"}, {Kind: "principal_type", Value: "vendor_agent"}, {Kind: "resource", Value: "model:model-y"},
		} {
			sc.Policy = "privacy-act-starter"
			src.Scopes = append(src.Scopes, sc)
		}
		s, err := policy.Build(src)
		if err != nil {
			t.Fatal(err)
		}
		_, got := policy.PolicyState(s, "privacy-act-starter")
		want := policy.Scope{"data_class": {"pii"}, "group": {"auditors"}, "principal": {"agent:intake-agent"},
			"principal_type": {"agent", "vendor_agent"}, "resource": {"model:model-y"}}
		if len(got) != len(want) {
			t.Fatalf("scope = %v, want %v", got, want)
		}
		for k, v := range want {
			if !slices.Equal(got[k], v) {
				t.Errorf("scope[%s] = %q, want %q", k, got[k], v)
			}
		}
	})

	t.Run("every refusal is named", func(t *testing.T) {
		src := northwind()
		resource(&src, "model-x").Residency = nil
		editRule(t, &src, route, `"model-y"`, `"model-q"`)
		_, err := policy.Build(src)
		if err == nil || !strings.Contains(err.Error(), "model-x") || !strings.Contains(err.Error(), route) {
			t.Errorf("err = %v, want both model-x and %s named", err, route)
		}
	})

	// Each change builds, with n warnings, one of them naming each of want.
	warnings := []struct {
		name   string
		change func(src *policy.Source)
		n      int
		want   []string
	}{
		{"a gate whose group has no members", func(src *policy.Source) {
			src.Members = slices.DeleteFunc(src.Members, func(m policy.MemberRow) bool { return m.Group == "finance-leads" })
		}, 1, []string{"policy.approvers_empty", gate, "finance-leads"}},
		{"a group member that isn't a person", func(src *policy.Source) {
			src.Members = append(src.Members, policy.MemberRow{Group: "auditors", Principal: policy.Ref{Type: "agent", Key: "intake-agent"}})
		}, 1, []string{"policy.member_not_person", "auditors", "agent:intake-agent"}},
		{"a gate whose only member isn't a person", func(src *policy.Source) {
			src.Members[2].Principal = policy.Ref{Type: "agent", Key: "intake-agent"} // finance-leads' jordan.blake
		}, 2, []string{"policy.approvers_empty", gate}},
		{"a model in a registered system", func(src *policy.Source) { resource(src, "model-x").System = "case-system" },
			1, []string{"policy.system_ignored", "model:model-x", "case-system"}},
		{"a model in an unregistered system", func(src *policy.Source) { resource(src, "model-x").System = "old-system" },
			1, []string{"policy.system_ignored", "model:model-x", "old-system"}},
		{"purposes on a system", func(src *policy.Source) { resource(src, "case-system").PurposesIgnored = true },
			1, []string{"policy.purposes_ignored", "system:case-system"}},
		{"purposes on two people, counted", func(src *policy.Source) {
			for i := range src.Principals {
				if src.Principals[i].Type == policy.PrincipalPerson && src.Principals[i].Key != "priya.nair" {
					src.Principals[i].PurposesIgnored = true
				}
			}
		}, 1, []string{"policy.purposes_ignored: 2 person rows"}},
	}
	for _, w := range warnings {
		t.Run(w.name, func(t *testing.T) {
			src := northwind()
			w.change(&src)
			s, err := policy.Build(src)
			if err != nil {
				t.Fatal(err)
			}
			got := s.Warnings()
			if len(got) != w.n || !slices.ContainsFunc(got, func(g string) bool { return containsAll(g, w.want...) }) {
				t.Errorf("warnings = %q, want %d, one naming %q", got, w.n, w.want)
			}
		})
	}
}

func containsAll(s string, subs ...string) bool {
	for _, sub := range subs {
		if !strings.Contains(s, sub) {
			return false
		}
	}
	return true
}

func BenchmarkBuild(b *testing.B) {
	src := northwindPacks(b)
	for b.Loop() {
		if _, err := policy.Build(src); err != nil {
			b.Fatal(err)
		}
	}
}
