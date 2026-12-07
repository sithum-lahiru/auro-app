package policy_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Type-B-Digital/auro/internal/policy"
)

var (
	copilot = ref("vendor_agent", "m365-copilot")
	modelY  = ref("model", "model-y")
	update  = ref("tool", "case-system.update-case")
)

// withPolicy adds an active policy holding each rule, keyed by its @id, and a
// scope row for each "kind=value".
func withPolicy(src *policy.Source, key, origin string, scope []string, sources ...string) {
	src.Policies = append(src.Policies, policy.PolicyRow{Key: key, Version: "0.1.0", Origin: origin})
	for _, s := range sources {
		id, _, _ := strings.Cut(strings.TrimPrefix(s, `@id("`), `"`)
		src.Rules = append(src.Rules, policy.RuleRow{Key: id, Policy: key, Version: "0.1.0", Source: s})
	}
	for _, kv := range scope {
		kind, value, _ := strings.Cut(kv, "=")
		src.Scopes = append(src.Scopes, policy.ScopeRow{Policy: key, Kind: kind, Value: value})
	}
}

// holdAlso adds rule key, as the packs hold it, to policy too.
func holdAlso(t *testing.T, src *policy.Source, key, policyKey string) {
	t.Helper()
	i := slices.IndexFunc(src.Rules, func(r policy.RuleRow) bool { return r.Key == key })
	if i < 0 {
		t.Fatalf("no rule %s", key)
	}
	again := src.Rules[i]
	again.Policy = policyKey
	src.Rules = append(src.Rules, again)
}

func mustBuild(t *testing.T, src policy.Source) *policy.Snapshot {
	t.Helper()
	s, err := policy.Build(src)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// scopeSource is the packs, update_case in the case system, and a custom
// policy for each scope kind, each holding one forbid.
func scopeSource(t *testing.T) policy.Source {
	src := northwindPacks(t)
	ca := "CA"
	src.Resources = append(src.Resources, policy.ResourceRow{Type: policy.ResourceTool, Key: "case-system.update-case", System: "case-system", Residency: &ca, HasCoverage: true})
	withPolicy(&src, "northwind-vendor-agents", "custom", []string{"principal_type=vendor_agent"},
		`@id("no-model-x") @rule("No request goes to Model X.") forbid (principal, action == Action::"invoke", resource == model::"model-x");`)
	withPolicy(&src, "northwind-finance", "custom", []string{"group=finance-leads"},
		`@id("finance-leads-no-model-x") @rule("Finance leads don't use Model X.") forbid (principal, action == Action::"invoke", resource == model::"model-x");`)
	withPolicy(&src, "northwind-case-system", "custom", []string{"resource=system:case-system"},
		`@id("no-case-tools") @rule("No one calls a tool where this policy applies.") forbid (principal, action == Action::"call", resource);`)
	withPolicy(&src, "northwind-model-y", "custom", []string{"resource=model:model-y"},
		`@id("no-invokes-where-scoped") @rule("No model is invoked where this policy applies.") forbid (principal, action == Action::"invoke", resource is model);`)
	return src
}

func TestScope(t *testing.T) {
	s := mustBuild(t, scopeSource(t))
	internal := []policy.DataClass{"internal"}
	cases := []struct {
		name     string
		call     policy.Call
		result   policy.Result
		code     string
		rule     string
		routedTo string
	}{
		// The spec's "an out-of-scope forbid doesn't decide" and "an in-scope forbid decides".
		{"an out-of-scope forbid doesn't decide",
			policy.Call{EntryPoint: policy.EntryPointGateway, Actor: intake, Action: "invoke", Resource: modelX, DataClasses: internal},
			policy.ResultAllow, policy.ReasonAllowed, "intake-agent-uses-models", ""},
		{"an in-scope forbid decides on the actor's side",
			policy.Call{EntryPoint: policy.EntryPointGateway, Actor: copilot, OnBehalfOf: &maya, Action: "invoke", Resource: modelX, DataClasses: internal},
			policy.ResultDeny, policy.ReasonForbidden, "no-model-x", ""},
		// The spec's "a group scope follows the token's claims".
		{"claims that map to no group",
			policy.Call{EntryPoint: policy.EntryPointGateway, Actor: maya, HasActorGroups: true, ActorGroups: []string{"no-such-group"}, Action: "invoke", Resource: modelX, DataClasses: internal},
			policy.ResultAllow, policy.ReasonAllowed, "staff-use-models", ""},
		{"claims that map to finance-leads",
			policy.Call{EntryPoint: policy.EntryPointGateway, Actor: maya, HasActorGroups: true, ActorGroups: []string{"finance-leads"}, Action: "invoke", Resource: modelX, DataClasses: internal},
			policy.ResultDeny, policy.ReasonForbidden, "finance-leads-no-model-x", ""},
		{"registry groups, with no claims",
			policy.Call{EntryPoint: policy.EntryPointGateway, Actor: jordan, Action: "invoke", Resource: modelX, DataClasses: internal},
			policy.ResultDeny, policy.ReasonForbidden, "finance-leads-no-model-x", ""},
		// The spec's "a resource scope covers its system's tools".
		{"a tool the scoped system holds",
			policy.Call{EntryPoint: policy.EntryPointGateway, Actor: intake, Action: "call", Resource: update},
			policy.ResultDeny, policy.ReasonForbidden, "no-case-tools", ""},
		// The spec's "a resource scope follows a route", and its control.
		{"a forbid scoped to where the route goes",
			policy.Call{EntryPoint: policy.EntryPointGateway, Actor: intake, Action: "invoke", Resource: modelX, DataClasses: []policy.DataClass{"pii"}},
			policy.ResultDeny, policy.ReasonForbidden, "no-invokes-where-scoped", "model-y"},
		{"no route, so the scope doesn't cover the model",
			policy.Call{EntryPoint: policy.EntryPointGateway, Actor: intake, Action: "invoke", Resource: modelX, DataClasses: internal},
			policy.ResultAllow, policy.ReasonAllowed, "intake-agent-uses-models", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := s.Evaluate(tc.call)
			if d.Result != tc.result || d.ReasonCode != tc.code || d.Winning.Rule != tc.rule || d.RoutedTo != tc.routedTo {
				t.Errorf("Evaluate = %s %s %s routed to %q, want %s %s %s routed to %q\nreason: %s",
					d.Result, d.ReasonCode, d.Winning.Rule, d.RoutedTo, tc.result, tc.code, tc.rule, tc.routedTo, d.Reason)
			}
		})
	}

	// The spec's "a route sees the requested model": approved-models scoped to
	// Model X still routes away from it, though its rules then can't see Model Y.
	t.Run("a route sees the requested model", func(t *testing.T) {
		src := northwindPacks(t)
		src.Scopes = append(src.Scopes, policy.ScopeRow{Policy: "approved-models", Kind: "resource", Value: "model:model-x"})
		d := mustBuild(t, src).Evaluate(policy.Call{EntryPoint: policy.EntryPointGateway, Actor: intake, Action: "invoke", Resource: modelX, DataClasses: []policy.DataClass{"pii"}})
		if d.Result != policy.ResultAllow || d.ReasonCode != policy.ReasonRouted || d.Winning.Rule != "pii-to-approved-model" || d.RoutedTo != "model-y" {
			t.Errorf("Evaluate = %s %s %s routed to %q, want allow, routed by pii-to-approved-model to model-y", d.Result, d.ReasonCode, d.Winning.Rule, d.RoutedTo)
		}
	})

	// The data_class kind, on a forbid scoped to pii calls.
	t.Run("a data_class scope", func(t *testing.T) {
		src := northwindPacks(t)
		withPolicy(&src, "northwind-pii", "custom", []string{"data_class=pii"},
			`@id("no-pii-to-model-y") @rule("Personal information doesn't go to Model Y.") forbid (principal, action == Action::"invoke", resource == model::"model-y");`)
		s := mustBuild(t, src)
		for _, dc := range []policy.DataClass{"pii", "internal"} {
			d := s.Evaluate(policy.Call{EntryPoint: policy.EntryPointGateway, Actor: maya, Action: "invoke", Resource: modelY, DataClasses: []policy.DataClass{dc}})
			if got := d.Winning.Rule == "no-pii-to-model-y"; got != (dc == "pii") {
				t.Errorf("with %s: Evaluate = %s %s, want the forbid to decide only with pii", dc, d.Result, d.Winning.Rule)
			}
		}
	})

	// A principal scope, and each kind AND'd: in scope only for the intake agent
	// with pii.
	t.Run("a principal scope with a data_class", func(t *testing.T) {
		src := northwindPacks(t)
		withPolicy(&src, "northwind-intake", "custom", []string{"principal=agent:intake-agent", "data_class=internal"},
			`@id("intake-no-files") @rule("The intake agent doesn't read files here.") forbid (principal, action == Action::"read", resource);`)
		s := mustBuild(t, src)
		read := func(actor policy.Ref, dc policy.DataClass) string {
			return s.Evaluate(policy.Call{EntryPoint: policy.EntryPointGateway, Actor: actor, Action: "read", Resource: files, DataClasses: []policy.DataClass{dc}, Purpose: "application_assessment"}).Winning.Rule
		}
		if got := read(intake, "internal"); got != "intake-no-files" {
			t.Errorf("the intake agent with internal: won by %q, want intake-no-files", got)
		}
		if got := read(intake, "public"); got == "intake-no-files" {
			t.Error("the intake agent with public: won by intake-no-files, want it out of scope")
		}
		if got := read(maya, "internal"); got == "intake-no-files" {
			t.Error("Maya with internal: won by intake-no-files, want it out of scope")
		}
	})
}

func TestSharedRules(t *testing.T) {
	// The spec's "a shared forbid decides once and names both policies".
	t.Run("a shared forbid names each policy once per side", func(t *testing.T) {
		src := northwindPacks(t)
		withPolicy(&src, "northwind-vendor-agents", "custom", nil)
		holdAlso(t, &src, "case-files-stay-in-the-agency", "northwind-vendor-agents")
		ca := "CA"
		src.Resources = append(src.Resources, policy.ResourceRow{Type: policy.ResourceTool, Key: "case-system.send-case-file", System: "case-system", Residency: &ca, HasCoverage: true})
		s := mustBuild(t, src)
		d := s.Evaluate(policy.Call{EntryPoint: policy.EntryPointGateway, Actor: helper, OnBehalfOf: &maya, Action: "call", Resource: ref("tool", "case-system.send-case-file")})
		const reason = "Blocked by case-files-stay-in-the-agency in northwind-access: A case file is never sent outside the agency."
		if d.Result != policy.ResultDeny || d.Reason != reason {
			t.Fatalf("Evaluate = %s %q, want deny %q", d.Result, d.Reason, reason)
		}
		for _, side := range []bool{false, true} {
			var got []string
			for _, m := range d.Matched {
				if m.Rule == "case-files-stay-in-the-agency" && m.OnBehalfOf == side {
					got = append(got, m.Policy)
				}
			}
			if want := []string{"northwind-access", "northwind-vendor-agents"}; !slices.Equal(got, want) {
				t.Errorf("matched, on behalf of %t: %q, want %q", side, got, want)
			}
		}
	})

	// The spec's "a custom policy is named before an Auro default".
	t.Run("a custom policy is named before an Auro default", func(t *testing.T) {
		src := northwindPacks(t)
		withPolicy(&src, "northwind-models", "custom", nil)
		holdAlso(t, &src, "model-approval", "northwind-models")
		d := mustBuild(t, src).Evaluate(policy.Call{EntryPoint: policy.EntryPointGateway, Actor: maya, Action: "invoke", Resource: modelX, DataClasses: []policy.DataClass{"phi"}})
		var got []string
		for _, m := range d.Matched {
			if m.Rule == "model-approval" {
				got = append(got, m.Policy)
			}
		}
		if want := []string{"northwind-models", "approved-models"}; d.Winning.Policy != "northwind-models" || !slices.Equal(got, want) {
			t.Errorf("won in %s, matched in %q; want northwind-models, then %q", d.Winning.Policy, got, want)
		}
	})

	// A shared rule held by an out-of-scope policy is named only by the
	// in-scope one.
	t.Run("an out-of-scope holder isn't named", func(t *testing.T) {
		src := northwindPacks(t)
		withPolicy(&src, "northwind-vendor-agents", "custom", []string{"principal_type=vendor_agent"})
		holdAlso(t, &src, "model-approval", "northwind-vendor-agents")
		d := mustBuild(t, src).Evaluate(policy.Call{EntryPoint: policy.EntryPointGateway, Actor: maya, Action: "invoke", Resource: modelX, DataClasses: []policy.DataClass{"phi"}})
		if d.Winning.Rule != "model-approval" || len(d.Matched) != 1 || d.Matched[0].Policy != "approved-models" {
			t.Errorf("matched %+v, want model-approval in approved-models alone", d.Matched)
		}
	})
}

// The spec's "cached sets answer as a fresh build".
func TestCachedSets(t *testing.T) {
	src := scopeSource(t)
	internal := []policy.DataClass{"internal"}
	calls := []policy.Call{
		{EntryPoint: policy.EntryPointGateway, Actor: intake, Action: "invoke", Resource: modelX, DataClasses: internal},
		{EntryPoint: policy.EntryPointGateway, Actor: intake, Action: "invoke", Resource: modelX, DataClasses: []policy.DataClass{"pii"}},
		{EntryPoint: policy.EntryPointGateway, Actor: copilot, OnBehalfOf: &maya, Action: "invoke", Resource: modelX, DataClasses: internal},
		{EntryPoint: policy.EntryPointGateway, Actor: maya, HasActorGroups: true, ActorGroups: []string{"finance-leads"}, Action: "invoke", Resource: modelX, DataClasses: internal},
		{EntryPoint: policy.EntryPointGateway, Actor: jordan, Action: "invoke", Resource: modelY, DataClasses: internal},
		{EntryPoint: policy.EntryPointGateway, Actor: intake, Action: "call", Resource: update},
		{EntryPoint: policy.EntryPointGateway, Actor: priya, Action: "read", Resource: files, Purpose: "application_assessment"},
	}
	warm := mustBuild(t, src)
	first := make([]policy.Decision, len(calls))
	for i, c := range calls {
		first[i] = warm.Evaluate(c)
	}
	if n := warm.CachedSets(); n < 4 {
		t.Fatalf("CachedSets = %d after %d calls, want one per combination met, at least 4", n, len(calls))
	}
	n := warm.CachedSets()
	for i, c := range calls {
		again, fresh := warm.Evaluate(c), mustBuild(t, src).Evaluate(c)
		for _, d := range []*policy.Decision{&first[i], &again, &fresh} {
			d.ID = first[i].ID
		}
		if !reflect.DeepEqual(again, first[i]) || !reflect.DeepEqual(fresh, first[i]) {
			t.Errorf("call %d: first %+v, again %+v, fresh %+v, want all equal", i, first[i], again, fresh)
		}
	}
	if got := warm.CachedSets(); got != n {
		t.Errorf("CachedSets = %d after the same calls again, want %d", got, n)
	}
}

// Task 3.2: Preview goes through the same scoped path. case-lookup is in the
// case system, so a forbid scoped to it decides.
func TestPreviewScope(t *testing.T) {
	src := scopeSource(t)
	withNames(&src)
	p := policy.Previewer{Holder: held(mustBuild(t, src))}
	got, err := p.Preview(t.Context(), helperForMaya(lookup))
	if err != nil {
		t.Fatal(err)
	}
	if got.Result != policy.ResultDeny || got.Winning.Rule != "no-case-tools" || got.Winning.Policy != "northwind-case-system" {
		t.Errorf("Preview = %s %+v, want deny by no-case-tools in northwind-case-system", got.Result, got.Winning)
	}
}

func TestPolicies(t *testing.T) {
	src := northwindPacks(t)
	withPolicy(&src, "northwind-empty", "custom", []string{"principal_type=agent"})
	withPolicy(&src, "northwind-models", "custom", nil)
	holdAlso(t, &src, "model-approval", "northwind-models")
	s := mustBuild(t, src)
	got := s.Policies()
	want := []policy.PolicySummary{
		{Key: "approved-models", Version: "0.1.0", Rules: 2},
		{Key: "northwind-access", Version: "0.1.0", Rules: 11},
		{Key: "northwind-empty", Version: "0.1.0", Scope: policy.Scope{"principal_type": {"agent"}}},
		{Key: "northwind-models", Version: "0.1.0", Rules: 1},
		{Key: "privacy-act-starter", Version: "0.1.0", Rules: 6, Scope: policy.Scope{"principal_type": {"agent", "vendor_agent"}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Policies = %+v\nwant %+v", got, want)
	}
	if n := s.SharedRules(); n != 1 {
		t.Errorf("SharedRules = %d, want 1", n)
	}
}

// A gate only runs for the policies in scope: the same gate pends the intake
// agent's call when its policy covers agents, and doesn't when it covers only
// vendor agents (Piyal's review of #550).
func TestGateScope(t *testing.T) {
	const gate = `@id("model-x-needs-approval") @rule("Model X needs a finance lead's approval.") @outcome("pending") @approvers("finance-leads") @expires("1d")
forbid (principal, action == Action::"invoke", resource == model::"model-x") unless { context.approved };`
	call := policy.Call{EntryPoint: policy.EntryPointGateway, Actor: intake, Action: "invoke", Resource: modelX, DataClasses: []policy.DataClass{"internal"}}
	for _, tc := range []struct {
		scope string
		want  policy.Result
	}{
		{"principal_type=agent", policy.ResultPending},
		{"principal_type=vendor_agent", policy.ResultAllow},
	} {
		src := northwindPacks(t)
		withPolicy(&src, "northwind-gate", "custom", []string{tc.scope}, gate)
		if d := mustBuild(t, src).Evaluate(call); d.Result != tc.want {
			t.Errorf("scoped %s: Evaluate = %s %s, want %s", tc.scope, d.Result, d.Winning.Rule, tc.want)
		}
	}
}
