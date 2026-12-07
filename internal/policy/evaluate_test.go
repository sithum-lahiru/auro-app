package policy_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/policy"
)

// Grants the fixture lacks, added per case as its scenario needs them.
const (
	invokeModels  = `@id("models-for-everyone") @rule("Anyone may call a model.") permit (principal, action == Action::"invoke", resource is model);`
	financeReads  = `@id("finance-reads") @rule("Finance leads may read data sources.") permit (principal in group::"finance-leads", action == Action::"read", resource is data_source);`
	intakeReads   = `@id("intake-reads") @rule("The intake agent reads the applicant files.") permit (principal == agent::"intake-agent", action == Action::"read", resource == data_source::"applicant-files");`
	vendorReads   = `@id("vendor-agents-read-for-a-person") @rule("A vendor agent reads for a person.") permit (principal is vendor_agent, action == Action::"read", resource is data_source) when { context.delegated };`
	caseWrites    = `@id("case-writes") @rule("Anyone may write to the case system.") permit (principal, action == Action::"write", resource == system::"case-system");`
	auditorsReads = `@id("auditors-read") @rule("Auditors read data sources.") permit (principal in group::"auditors", action == Action::"read", resource is data_source);`
	overflow      = `@id("overflow") @rule("Overflows.") forbid (principal, action == Action::"invoke", resource is model) when { 9223372036854775807 + 1 > 0 };`
	routeYToX     = `@id("y-to-x") @rule("Model Y's traffic goes to Model X.") @outcome("route") @route_to("model-x") forbid (principal, action == Action::"invoke", resource is model) when { resource == model::"model-y" };`
	noCaseWrites  = `@id("no-case-writes") @rule("No writes to the case system.") forbid (principal, action == Action::"write", resource == system::"case-system");`
	intakeWrites  = `@id("intake-writes") @rule("The intake agent writes cases.") permit (principal == agent::"intake-agent", action == Action::"write", resource == system::"case-system");`
	overflowOnY   = `@id("overflow-on-y") @rule("Overflows on Model Y.") forbid (principal, action == Action::"invoke", resource is model) when { resource == model::"model-y" && 9223372036854775807 + 1 > 0 };`
	noPHIFirst    = `@id("a-no-phi") @rule("No health information to models.") forbid (principal, action == Action::"invoke", resource is model) when { context.data_classes.contains(data_class::"phi") };`
	agentsToW     = `@id("pii-to-model-w") @rule("An agent's personal information goes to Model W.") @outcome("route") @route_to("model-w") forbid (principal is agent, action == Action::"invoke", resource is model) when { context.data_classes.contains(data_class::"pii") };`
	peopleWrite   = `@id("people-write") @rule("People write cases.") permit (principal is person, action == Action::"write", resource == system::"case-system");`
	gateOnY       = `@id("y-needs-approval") @rule("Model Y needs approval.") @outcome("pending") @approvers("finance-leads") @expires("1d") forbid (principal, action == Action::"invoke", resource == model::"model-y") unless { context.approved };`
	gateErrsOnY   = `@id("y-gate-overflows") @rule("Overflows.") @outcome("pending") @approvers("finance-leads") @expires("1d") forbid (principal, action == Action::"invoke", resource == model::"model-y") when { 9223372036854775807 + 1 > 0 };`
	routeToW      = `@id("pii-to-model-w") @rule("Personal information goes to Model W.") @outcome("route") @route_to("model-w") forbid (principal, action == Action::"invoke", resource is model) when { resource == model::"model-x" && context.data_classes.contains(data_class::"pii") };`
)

func ref(t, k string) policy.Ref { return policy.Ref{Type: t, Key: k} }

var (
	maya   = ref("person", "maya.chen")
	jordan = ref("person", "jordan.blake")
	priya  = ref("person", "priya.nair")
	intake = ref("agent", "intake-agent")
	helper = ref("vendor_agent", "applicant-helper")
	modelX = ref("model", "model-x")
	files  = ref("data_source", "applicant-files")
	cases  = ref("system", "case-system")
)

// withRules adds each rule to northwind-access, keyed by its @id.
func withRules(src *policy.Source, sources ...string) {
	for _, s := range sources {
		key, _, _ := strings.Cut(strings.TrimPrefix(s, `@id("`), `"`)
		src.Rules = append(src.Rules, policy.RuleRow{Key: key, Policy: "northwind-access", Source: s})
	}
}

// withModelW registers model-w in Canada, approved for internal and public only.
func withModelW(src *policy.Source) {
	ca := "CA"
	src.Resources = append(src.Resources, policy.ResourceRow{Type: policy.ResourceModel, Key: "model-w", Residency: &ca,
		HasCoverage: true, Approval: "approved", AllowedDataClasses: []policy.DataClass{"internal", "public"}})
}

func TestEvaluate(t *testing.T) {
	gateway, hook, connect := policy.EntryPointGateway, policy.EntryPointHook, policy.EntryPointConnect
	pii, phi := []policy.DataClass{"pii"}, []policy.DataClass{"phi"}
	tests := []struct {
		name     string
		setup    func(src *policy.Source)
		call     policy.Call
		result   policy.Result
		code     string
		winning  string // "" for none
		routedTo string
	}{
		// Unknown and unregistered names deny before the rules, naming none.
		{"an unknown agent", nil, policy.Call{EntryPoint: gateway, Actor: ref("agent", "shadow-agent"), Action: "read", Resource: files},
			policy.ResultDeny, policy.ReasonUnknownPrincipal, "", ""},
		{"a registered key under the wrong type", nil, policy.Call{EntryPoint: gateway, Actor: ref("agent", "applicant-helper"), Action: "invoke", Resource: modelX},
			policy.ResultDeny, policy.ReasonUnknownPrincipal, "", ""},
		{"an unknown model", nil, policy.Call{EntryPoint: gateway, Actor: intake, Action: "invoke", Resource: ref("model", "model-z")},
			policy.ResultDeny, policy.ReasonUnknownResource, "", ""},
		{"acting for someone unregistered", nil, policy.Call{EntryPoint: hook, Actor: helper, OnBehalfOf: &policy.Ref{Type: "person", Key: "nobody"}, Action: "read", Resource: files},
			policy.ResultDeny, policy.ReasonUnknownPrincipal, "", ""},

		// Routes run first, and the target's rules still decide.
		{"a route on the gateway", func(src *policy.Source) { withRules(src, invokeModels) },
			policy.Call{EntryPoint: gateway, Actor: maya, Action: "invoke", Resource: modelX, DataClasses: pii},
			policy.ResultAllow, policy.ReasonRouted, "pii-to-approved-model", "model-y"},
		{"no route, and the model's approval forbids", func(src *policy.Source) { withRules(src, invokeModels) },
			policy.Call{EntryPoint: gateway, Actor: maya, Action: "invoke", Resource: modelX, DataClasses: phi},
			policy.ResultDeny, policy.ReasonForbidden, "model-approval", ""},
		{"the target's rules deny", func(src *policy.Source) {
			withRules(src, invokeModels)
			withModelW(src)
			editRule(t, src, "pii-to-approved-model", `@route_to("model-y")`, `@route_to("model-w")`)
		}, policy.Call{EntryPoint: gateway, Actor: intake, Action: "invoke", Resource: modelX, DataClasses: pii},
			policy.ResultDeny, policy.ReasonForbidden, "model-approval", "model-w"},
		{"two targets", func(src *policy.Source) { withRules(src, invokeModels, routeToW); withModelW(src) },
			policy.Call{EntryPoint: gateway, Actor: intake, Action: "invoke", Resource: modelX, DataClasses: pii},
			policy.ResultDeny, policy.ReasonRouteConflict, "", ""},
		{"a route isn't followed twice", func(src *policy.Source) { withRules(src, invokeModels, routeYToX) },
			policy.Call{EntryPoint: gateway, Actor: intake, Action: "invoke", Resource: modelX, DataClasses: pii},
			policy.ResultAllow, policy.ReasonRouted, "pii-to-approved-model", "model-y"},
		{"a route on the hook denies", func(src *policy.Source) { withRules(src, invokeModels) },
			policy.Call{EntryPoint: hook, Actor: helper, OnBehalfOf: &jordan, Action: "invoke", Resource: modelX, DataClasses: pii},
			policy.ResultDeny, policy.ReasonForbidden, "pii-to-approved-model", ""},
		{"a route on Connect denies", func(src *policy.Source) { withRules(src, invokeModels) },
			policy.Call{EntryPoint: connect, Actor: helper, OnBehalfOf: &jordan, Action: "invoke", Resource: modelX, DataClasses: pii},
			policy.ResultDeny, policy.ReasonForbidden, "pii-to-approved-model", ""},

		// Delegation: the stricter answer wins, the actor's rule on a tie.
		{"the person may not", func(src *policy.Source) { withRules(src, intakeReads) },
			policy.Call{EntryPoint: gateway, Actor: intake, OnBehalfOf: &priya, Action: "read", Resource: files},
			policy.ResultDeny, policy.ReasonNoPermit, "", ""},
		{"both may, the actor's rule wins", func(src *policy.Source) { withRules(src, financeReads, vendorReads) },
			policy.Call{EntryPoint: connect, Actor: helper, OnBehalfOf: &jordan, Action: "read", Resource: files},
			policy.ResultAllow, policy.ReasonAllowed, "vendor-agents-read-for-a-person", ""},
		{"no stated purpose", func(src *policy.Source) { withRules(src, intakeReads) },
			policy.Call{EntryPoint: gateway, Actor: intake, Action: "read", Resource: files},
			policy.ResultAllow, policy.ReasonAllowed, "intake-reads", ""},
		{"a purpose the data source isn't held for", func(src *policy.Source) { withRules(src, intakeReads) },
			policy.Call{EntryPoint: gateway, Actor: intake, Action: "read", Resource: files, Purpose: "marketing"},
			policy.ResultDeny, policy.ReasonForbidden, "reads-only-for-a-held-purpose", ""},

		// Gates run only once the deciding set allows, and approval clears only them.
		{"a gate on the gateway", func(src *policy.Source) { withRules(src, caseWrites) },
			policy.Call{EntryPoint: gateway, Actor: intake, Action: "write", Resource: cases, DataClasses: pii},
			policy.ResultPending, policy.ReasonApprovalRequired, "case-writes-need-approval", ""},
		{"a gate on the hook denies", func(src *policy.Source) { withRules(src, caseWrites) },
			policy.Call{EntryPoint: hook, Actor: intake, Action: "write", Resource: cases},
			policy.ResultDeny, policy.ReasonApprovalRequired, "case-writes-need-approval", ""},
		{"approved, the gate clears", func(src *policy.Source) { withRules(src, caseWrites) },
			policy.Call{EntryPoint: gateway, Actor: intake, Action: "write", Resource: cases, Approved: true},
			policy.ResultAllow, policy.ReasonAllowed, "case-writes", ""},
		{"approved but forbidden", func(src *policy.Source) { withRules(src, invokeModels) },
			policy.Call{EntryPoint: gateway, Actor: intake, Action: "invoke", Resource: modelX, DataClasses: phi, Approved: true},
			policy.ResultDeny, policy.ReasonForbidden, "model-approval", ""},
		{"a rule that errors", func(src *policy.Source) { withRules(src, invokeModels, overflow) },
			policy.Call{EntryPoint: gateway, Actor: intake, Action: "invoke", Resource: modelX, DataClasses: []policy.DataClass{"internal"}},
			policy.ResultDeny, policy.ReasonEvaluationError, "", ""},

		// Groups: claims replace group_member, and only a person is in a group.
		{"a claim that maps to finance-leads", func(src *policy.Source) { withRules(src, financeReads) },
			policy.Call{EntryPoint: gateway, Actor: maya, HasActorGroups: true, ActorGroups: []string{"finance-leads"}, Action: "read", Resource: files},
			policy.ResultAllow, policy.ReasonAllowed, "finance-reads", ""},
		{"claims that map to nothing", func(src *policy.Source) { withRules(src, financeReads) },
			policy.Call{EntryPoint: gateway, Actor: jordan, HasActorGroups: true, ActorGroups: []string{"unmapped"}, Action: "read", Resource: files},
			policy.ResultDeny, policy.ReasonNoPermit, "", ""},
		{"an empty claim list", func(src *policy.Source) { withRules(src, financeReads) },
			policy.Call{EntryPoint: gateway, Actor: jordan, HasActorGroups: true, Action: "read", Resource: files},
			policy.ResultDeny, policy.ReasonNoPermit, "", ""},
		{"group_member without claims", func(src *policy.Source) { withRules(src, financeReads) },
			policy.Call{EntryPoint: gateway, Actor: jordan, Action: "read", Resource: files},
			policy.ResultAllow, policy.ReasonAllowed, "finance-reads", ""},
		{"an agent's claims don't count", func(src *policy.Source) { withRules(src, financeReads) },
			policy.Call{EntryPoint: gateway, Actor: intake, HasActorGroups: true, ActorGroups: []string{"finance-leads"}, Action: "read", Resource: files},
			policy.ResultDeny, policy.ReasonNoPermit, "", ""},
		{"a vendor agent alone isn't delegated", func(src *policy.Source) { withRules(src, vendorReads) },
			policy.Call{EntryPoint: connect, Actor: helper, Action: "read", Resource: files},
			policy.ResultDeny, policy.ReasonNoPermit, "", ""},

		// A gate never turns a deny into pending: gates run only once both sides allow.
		{"no permit, and a gate matches", nil, policy.Call{EntryPoint: gateway, Actor: intake, Action: "write", Resource: cases},
			policy.ResultDeny, policy.ReasonNoPermit, "", ""},
		{"forbidden, and a gate matches", func(src *policy.Source) { withRules(src, caseWrites, noCaseWrites) },
			policy.Call{EntryPoint: gateway, Actor: intake, Action: "write", Resource: cases},
			policy.ResultDeny, policy.ReasonForbidden, "no-case-writes", ""},
		{"the person may not, and a gate matches", func(src *policy.Source) { withRules(src, intakeWrites) },
			policy.Call{EntryPoint: gateway, Actor: intake, OnBehalfOf: &priya, Action: "write", Resource: cases},
			policy.ResultDeny, policy.ReasonNoPermit, "", ""},
		{"the actor may not, the person may, and a gate matches", func(src *policy.Source) { withRules(src, peopleWrite) },
			policy.Call{EntryPoint: gateway, Actor: helper, OnBehalfOf: &jordan, Action: "write", Resource: cases},
			policy.ResultDeny, policy.ReasonNoPermit, "", ""},
		{"an error in the gates after a route keeps routed_to", func(src *policy.Source) { withRules(src, invokeModels, gateErrsOnY) },
			policy.Call{EntryPoint: gateway, Actor: intake, Action: "invoke", Resource: modelX, DataClasses: pii},
			policy.ResultDeny, policy.ReasonEvaluationError, "", "model-y"},
		{"an error after a route keeps routed_to", func(src *policy.Source) { withRules(src, invokeModels, overflowOnY) },
			policy.Call{EntryPoint: gateway, Actor: intake, Action: "invoke", Resource: modelX, DataClasses: pii},
			policy.ResultDeny, policy.ReasonEvaluationError, "", "model-y"},
		{"a non-person member isn't in the group", func(src *policy.Source) {
			withRules(src, auditorsReads)
			src.Members = append(src.Members, policy.MemberRow{Group: "auditors", Principal: intake})
		}, policy.Call{EntryPoint: gateway, Actor: intake, Action: "read", Resource: files},
			policy.ResultDeny, policy.ReasonNoPermit, "", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			src := northwind()
			if tc.setup != nil {
				tc.setup(&src)
			}
			s, err := policy.Build(src)
			if err != nil {
				t.Fatal(err)
			}
			d := s.Evaluate(tc.call)
			if d.Result != tc.result || d.ReasonCode != tc.code || d.Winning.Rule != tc.winning || d.RoutedTo != tc.routedTo {
				t.Errorf("Evaluate = %s %s, winning %q, routed to %q; want %s %s, winning %q, routed to %q\nreason: %s",
					d.Result, d.ReasonCode, d.Winning.Rule, d.RoutedTo, tc.result, tc.code, tc.winning, tc.routedTo, d.Reason)
			}
			if d.ID.Version() != 7 || d.ApplyID != applyID || d.ApprovalID != uuid.Nil {
				t.Errorf("id %s (version %d), apply %s, approval %s; want a UUIDv7, %s and none", d.ID, d.ID.Version(), d.ApplyID, d.ApprovalID, applyID)
			}
			if tc.winning == "" && len(d.Matched) > 0 && tc.code != policy.ReasonRouteConflict {
				t.Errorf("matched = %v, want none when no rule won", d.Matched)
			}
		})
	}
}

// matched, for the codes whose list AURO-89's table spells out, and the reasons
// that name more than one rule.
func TestEvaluateMatched(t *testing.T) {
	m := func(rule, pack string, effect policy.Effect) policy.Match {
		return policy.Match{Rule: rule, Policy: pack, Effect: effect}
	}
	obo := func(x policy.Match) policy.Match { x.OnBehalfOf = true; return x }
	gateway := policy.EntryPointGateway
	tests := []struct {
		name   string
		rules  []string
		call   policy.Call
		want   []policy.Match
		reason string // "" for any
	}{
		{"allowed for a person: both sides' permits, the actor's first", []string{financeReads, vendorReads},
			policy.Call{EntryPoint: policy.EntryPointConnect, Actor: helper, OnBehalfOf: &jordan, Action: "read", Resource: files},
			[]policy.Match{m("vendor-agents-read-for-a-person", "northwind-access", policy.EffectAllow), {Rule: "finance-reads", Policy: "northwind-access", Effect: policy.EffectAllow, OnBehalfOf: true}},
			"Allowed by vendor-agents-read-for-a-person in northwind-access: A vendor agent reads for a person."},
		{"routed: the route, then the target's permits", []string{invokeModels},
			policy.Call{EntryPoint: gateway, Actor: maya, Action: "invoke", Resource: modelX, DataClasses: []policy.DataClass{"pii"}},
			[]policy.Match{m("pii-to-approved-model", "privacy-act-starter", policy.EffectRoute), m("models-for-everyone", "northwind-access", policy.EffectAllow)}, ""},
		{"forbidden after a route: the forbids, then the route", []string{invokeModels},
			policy.Call{EntryPoint: gateway, Actor: maya, Action: "invoke", Resource: modelX, DataClasses: []policy.DataClass{"pii", "phi"}},
			[]policy.Match{m("model-approval", "privacy-act-starter", policy.EffectDeny), m("pii-to-approved-model", "privacy-act-starter", policy.EffectRoute)}, ""},
		{"approval_required: the gates, then the permits", []string{caseWrites},
			policy.Call{EntryPoint: gateway, Actor: intake, Action: "write", Resource: cases},
			[]policy.Match{m("case-writes-need-approval", "privacy-act-starter", policy.EffectRequireApproval), m("case-writes", "northwind-access", policy.EffectAllow)}, ""},
		{"two forbids: the first by key wins", []string{invokeModels, noPHIFirst},
			policy.Call{EntryPoint: gateway, Actor: maya, Action: "invoke", Resource: modelX, DataClasses: []policy.DataClass{"phi"}},
			[]policy.Match{m("a-no-phi", "northwind-access", policy.EffectDeny), m("model-approval", "privacy-act-starter", policy.EffectDeny)}, ""},
		{"approval_required after a route: the gates, the permits, then the route", []string{invokeModels, gateOnY},
			policy.Call{EntryPoint: gateway, Actor: maya, Action: "invoke", Resource: modelX, DataClasses: []policy.DataClass{"pii"}},
			[]policy.Match{m("y-needs-approval", "northwind-access", policy.EffectRequireApproval), m("models-for-everyone", "northwind-access", policy.EffectAllow),
				m("pii-to-approved-model", "privacy-act-starter", policy.EffectRoute)}, ""},
		{"a person's forbid is marked as theirs", []string{invokeModels},
			policy.Call{EntryPoint: gateway, Actor: intake, OnBehalfOf: &maya, Action: "invoke", Resource: modelX, DataClasses: []policy.DataClass{"phi"}},
			[]policy.Match{m("model-approval", "privacy-act-starter", policy.EffectDeny), obo(m("model-approval", "privacy-act-starter", policy.EffectDeny))}, ""},
		{"a person's gate is marked as theirs", []string{caseWrites},
			policy.Call{EntryPoint: gateway, Actor: intake, OnBehalfOf: &jordan, Action: "write", Resource: cases},
			[]policy.Match{m("case-writes-need-approval", "privacy-act-starter", policy.EffectRequireApproval), obo(m("case-writes-need-approval", "privacy-act-starter", policy.EffectRequireApproval)),
				m("case-writes", "northwind-access", policy.EffectAllow), obo(m("case-writes", "northwind-access", policy.EffectAllow))}, ""},
		{"a route conflict names two routes that disagree", []string{invokeModels, agentsToW},
			policy.Call{EntryPoint: gateway, Actor: intake, OnBehalfOf: &maya, Action: "invoke", Resource: modelX, DataClasses: []policy.DataClass{"pii"}},
			nil, "Route rules pii-to-approved-model and pii-to-model-w disagree"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			src := northwind()
			withModelW(&src)
			withRules(&src, tc.rules...)
			s, err := policy.Build(src)
			if err != nil {
				t.Fatal(err)
			}
			d := s.Evaluate(tc.call)
			if tc.want != nil && (len(d.Matched) != len(tc.want) || !slices.Equal(d.Matched, tc.want) || d.Winning != tc.want[0]) {
				t.Errorf("%s %s: winning %+v, matched %+v; want %+v", d.Result, d.ReasonCode, d.Winning, d.Matched, tc.want)
			}
			if tc.reason != "" && d.Reason != tc.reason {
				t.Errorf("reason = %q, want %q", d.Reason, tc.reason)
			}
		})
	}
}

func BenchmarkEvaluate(b *testing.B) {
	s, err := policy.Build(northwindPacks(b))
	if err != nil {
		b.Fatal(err)
	}
	c := policy.Call{EntryPoint: policy.EntryPointGateway, Actor: maya, Action: "invoke", Resource: modelX, DataClasses: []policy.DataClass{"pii"}}
	for b.Loop() {
		s.Evaluate(c)
	}
}

// BenchmarkEvaluateCold times a new snapshot's first request, which builds the
// policy sets for its scope combination (design.md: under 50 µs over warm).
func BenchmarkEvaluateCold(b *testing.B) {
	src := northwindPacks(b)
	c := policy.Call{EntryPoint: policy.EntryPointGateway, Actor: maya, Action: "invoke", Resource: modelX, DataClasses: []policy.DataClass{"pii"}}
	for range b.N {
		b.StopTimer()
		s, err := policy.Build(src)
		if err != nil {
			b.Fatal(err)
		}
		b.StartTimer()
		s.Evaluate(c)
	}
}
