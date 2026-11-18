package policy_test

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/cedar-policy/cedar-go"

	"github.com/Type-B-Digital/auro/internal/policy"
)

// packFiles are the packs as files, by registry.policy key, relative to the
// repository root.
var packFiles = map[string]string{
	"privacy-act-starter": "packs/privacy-act-starter/privacy-act-starter.cedar",
	"approved-models":     "packs/approved-models/approved-models.cedar",
	"northwind-access":    "demo/northwind/northwind-access.cedar",
}

// packRules reads the packs as the seed holds them: one rule per policy, its key
// the @id and its source the policy's text, from its first annotation to the
// next policy, less the comment lines before that one.
func packRules(t testing.TB) []policy.RuleRow {
	t.Helper()
	var rules []policy.RuleRow
	for _, pack := range slices.Sorted(maps.Keys(packFiles)) {
		src, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(packFiles[pack])))
		if err != nil {
			t.Fatal(err)
		}
		list, err := cedar.NewPolicyListFromBytes(packFiles[pack], src)
		if err != nil {
			t.Fatalf("%s: %v", pack, err)
		}
		for i, p := range list {
			end := len(src)
			if i+1 < len(list) {
				end = list[i+1].Position().Offset
			}
			lines := strings.Split(strings.TrimSpace(string(src[p.Position().Offset:end])), "\n")
			for strings.HasPrefix(lines[len(lines)-1], "//") || strings.TrimSpace(lines[len(lines)-1]) == "" {
				lines = lines[:len(lines)-1]
			}
			rules = append(rules, policy.RuleRow{Key: string(p.Annotations()["id"]), Policy: pack, Source: strings.Join(lines, "\n")})
		}
	}
	return rules
}

// northwindPacks is the fixture's registry with the packs as its rules, plus a
// second agent, and the data sources and the model their scenarios need.
func northwindPacks(t testing.TB) policy.Source {
	t.Helper()
	src := northwind()
	ca, us := "CA", "US"
	src.Principals = append(src.Principals, policy.PrincipalRow{Type: policy.PrincipalAgent, Key: "records-agent"})
	src.Resources = append(src.Resources,
		policy.ResourceRow{Type: policy.ResourceDataSource, Key: "grant-programs", System: "case-system",
			DataClasses: []policy.DataClass{"internal"}, Residency: &ca, HasCoverage: true, Purposes: []string{"program_admin"}},
		policy.ResourceRow{Type: policy.ResourceDataSource, Key: "public-notices", System: "case-system",
			DataClasses: []policy.DataClass{"public"}, Residency: &ca, HasCoverage: true},
		policy.ResourceRow{Type: policy.ResourceDataSource, Key: "staff-handbook", System: "case-system",
			DataClasses: []policy.DataClass{"internal"}, Residency: &ca, HasCoverage: true},
		policy.ResourceRow{Type: policy.ResourceModel, Key: "model-u", Residency: &us, HasCoverage: true, Approval: "approved",
			AllowedDataClasses: []policy.DataClass{"internal", "pii", "public"}},
	)
	src.Rules = packRules(t)
	return src
}

func TestNorthwindPacks(t *testing.T) {
	t.Run("the packs build", func(t *testing.T) {
		src := northwindPacks(t)
		s, err := policy.Build(src)
		if err != nil {
			t.Fatal(err)
		}
		if len(s.Warnings()) != 0 {
			t.Errorf("warnings = %q, want none", s.Warnings())
		}
		got := map[string][]string{}
		for _, r := range src.Rules {
			got[r.Policy] = append(got[r.Policy], r.Key)
		}
		want := map[string][]string{
			"privacy-act-starter": {"vendor-agents-act-for-a-person", "no-pii-export-by-vendor-agents",
				"no-pii-reads-by-vendor-agents", "reads-only-for-a-held-purpose", "case-writes-need-approval",
				"case-updates-need-approval"},
			"approved-models": {"pii-to-approved-model", "model-approval"},
			"northwind-access": {"intake-agent-uses-models", "intake-agent-writes-cases", "staff-use-models", "finance-reads",
				"vendor-agents-read-for-a-person", "staff-read-public-and-internal", "pii-stays-in-canada",
				"intake-agent-uses-case-tools", "applicant-helper-uses-case-tools",
				"people-call-case-tools-through-an-agent", "case-files-stay-in-the-agency"},
		}
		if !maps.EqualFunc(got, want, slices.Equal) {
			t.Errorf("rules = %q, want %q", got, want)
		}

		// Build checks only that the group is registered and the duration
		// positive, so the plan's values are pinned here.
		for _, r := range src.Rules {
			if r.Key != "case-writes-need-approval" && r.Key != "case-updates-need-approval" {
				continue
			}
			list, err := cedar.NewPolicyListFromBytes(r.Key, []byte(r.Source))
			if err != nil {
				t.Fatal(err)
			}
			if a := list[0].Annotations(); a["approvers"] != "finance-leads" || a["expires"] != "1d" {
				t.Errorf("the gate's approvers %q and expiry %q, want finance-leads and 1d", a["approvers"], a["expires"])
			}
		}
	})

	type outcome struct {
		Result         policy.Result
		Code           string
		Rule, RoutedTo string
	}
	allow := func(rule string) outcome { return outcome{policy.ResultAllow, policy.ReasonAllowed, rule, ""} }
	forbidden := func(rule string) outcome { return outcome{policy.ResultDeny, policy.ReasonForbidden, rule, ""} }
	noPermit := outcome{policy.ResultDeny, policy.ReasonNoPermit, "", ""}
	routed := outcome{policy.ResultAllow, policy.ReasonRouted, "pii-to-approved-model", "model-y"}

	gateway, hook, connect := policy.EntryPointGateway, policy.EntryPointHook, policy.EntryPointConnect
	pii, internal := []policy.DataClass{"pii"}, []policy.DataClass{"internal"}
	copilot, records := ref("vendor_agent", "m365-copilot"), ref("agent", "records-agent")
	programs := ref("data_source", "grant-programs")
	notices, handbook, modelU := ref("data_source", "public-notices"), ref("data_source", "staff-handbook"), ref("model", "model-u")
	approval := func(status string) func(*policy.Source) {
		return func(src *policy.Source) { resource(src, "model-x").Approval = status }
	}
	staffWrites := `@id("staff-write-cases") @rule("Staff may write to the case system.") permit (principal is person, action == Action::"write", resource == system::"case-system");`
	staffExports := `@id("staff-export-handbook") @rule("Staff may export the handbook.") permit (principal is person, action == Action::"export", resource == data_source::"staff-handbook");`
	helperWrites := `@id("helper-write-cases") @rule("The Applicant helper may write to the case system.") permit (principal == vendor_agent::"applicant-helper", action == Action::"write", resource == system::"case-system");`

	tests := []struct {
		name  string
		setup func(src *policy.Source)
		call  policy.Call
		want  outcome
	}{
		// The Privacy Act starter.
		{"a vendor agent acting for no one", nil,
			policy.Call{EntryPoint: hook, Actor: helper, Action: "invoke", Resource: modelX, DataClasses: internal},
			forbidden("vendor-agents-act-for-a-person")},
		{"a vendor agent reading for a person", nil,
			policy.Call{EntryPoint: connect, Actor: copilot, OnBehalfOf: &jordan, Action: "read", Resource: notices},
			allow("vendor-agents-read-for-a-person")},
		{"a vendor agent exports personal information", nil,
			policy.Call{EntryPoint: hook, Actor: helper, OnBehalfOf: &jordan, Action: "export", Resource: files, DataClasses: pii},
			forbidden("no-pii-export-by-vendor-agents")},
		{"a vendor agent exports other data", nil,
			policy.Call{EntryPoint: hook, Actor: helper, OnBehalfOf: &jordan, Action: "export", Resource: handbook, DataClasses: internal},
			noPermit},
		{"a vendor agent reads a source declared pii, unlabelled", nil,
			policy.Call{EntryPoint: connect, Actor: copilot, OnBehalfOf: &maya, Action: "read", Resource: files},
			forbidden("no-pii-reads-by-vendor-agents")},
		{"a vendor agent reads a public source, labelled pii", nil,
			policy.Call{EntryPoint: connect, Actor: copilot, OnBehalfOf: &jordan, Action: "read", Resource: notices, DataClasses: pii},
			forbidden("no-pii-reads-by-vendor-agents")},
		{"an agent reads for a purpose the source isn't held for", nil,
			policy.Call{EntryPoint: gateway, Actor: intake, Action: "read", Resource: files, Purpose: "marketing"},
			forbidden("reads-only-for-a-held-purpose")},
		{"an agent reads for a purpose the source is held for", func(src *policy.Source) { withRules(src, intakeReads) },
			policy.Call{EntryPoint: gateway, Actor: intake, Action: "read", Resource: files, Purpose: "application_assessment"},
			allow("intake-reads")},
		{"an agent reads with no stated purpose, the Demo 1 exception", func(src *policy.Source) { withRules(src, intakeReads) },
			policy.Call{EntryPoint: gateway, Actor: intake, Action: "read", Resource: files},
			allow("intake-reads")},
		{"a vendor agent exports for a person who may", func(src *policy.Source) { withRules(src, staffExports) },
			policy.Call{EntryPoint: connect, Actor: copilot, OnBehalfOf: &maya, Action: "export", Resource: handbook, DataClasses: internal},
			noPermit},
		{"a vendor agent reads for a purpose the source isn't held for", nil,
			policy.Call{EntryPoint: connect, Actor: copilot, OnBehalfOf: &maya, Action: "read", Resource: programs, Purpose: "marketing"},
			forbidden("reads-only-for-a-held-purpose")},
		{"a vendor agent reads a source that declares no purposes", nil,
			policy.Call{EntryPoint: connect, Actor: copilot, OnBehalfOf: &jordan, Action: "read", Resource: notices, Purpose: "marketing"},
			allow("vendor-agents-read-for-a-person")},
		{"a person reads for a purpose the source isn't held for", nil,
			policy.Call{EntryPoint: gateway, Actor: jordan, Action: "read", Resource: files, Purpose: "marketing"},
			allow("finance-reads")},
		{"an agent writes to the case system", nil,
			policy.Call{EntryPoint: gateway, Actor: intake, Action: "write", Resource: cases, DataClasses: pii},
			outcome{policy.ResultPending, policy.ReasonApprovalRequired, "case-writes-need-approval", ""}},
		{"an agent's approved write", nil,
			policy.Call{EntryPoint: gateway, Actor: intake, Action: "write", Resource: cases, DataClasses: pii, Approved: true},
			allow("intake-agent-writes-cases")},
		{"a vendor agent's write for a person", func(src *policy.Source) { withRules(src, staffWrites, helperWrites) },
			policy.Call{EntryPoint: hook, Actor: helper, OnBehalfOf: &jordan, Action: "write", Resource: cases},
			outcome{policy.ResultDeny, policy.ReasonApprovalRequired, "case-writes-need-approval", ""}},
		{"a person's write isn't gated", func(src *policy.Source) { withRules(src, staffWrites) },
			policy.Call{EntryPoint: gateway, Actor: jordan, Action: "write", Resource: cases},
			allow("staff-write-cases")},

		// Approved models.
		{"an agent's personal information is routed", nil,
			policy.Call{EntryPoint: gateway, Actor: intake, Action: "invoke", Resource: modelX, DataClasses: pii}, routed},
		{"a person's personal information is routed", nil,
			policy.Call{EntryPoint: gateway, Actor: maya, Action: "invoke", Resource: modelX, DataClasses: pii}, routed},
		{"on the hook a route denies", nil,
			policy.Call{EntryPoint: hook, Actor: helper, OnBehalfOf: &jordan, Action: "invoke", Resource: modelX, DataClasses: pii},
			forbidden("pii-to-approved-model")},
		{"a class the model's approval doesn't allow", nil,
			policy.Call{EntryPoint: gateway, Actor: maya, Action: "invoke", Resource: modelX, DataClasses: []policy.DataClass{"phi"}},
			forbidden("model-approval")},
		{"a deprecated model", approval("deprecated"),
			policy.Call{EntryPoint: gateway, Actor: intake, Action: "invoke", Resource: modelX, DataClasses: internal},
			forbidden("model-approval")},
		{"a model never approved, with no data classes", approval(""),
			policy.Call{EntryPoint: gateway, Actor: intake, Action: "invoke", Resource: modelX},
			forbidden("model-approval")},

		// Northwind's access.
		{"the intake agent calls a model", nil,
			policy.Call{EntryPoint: gateway, Actor: intake, Action: "invoke", Resource: modelX, DataClasses: internal},
			allow("intake-agent-uses-models")},
		{"another agent calls a model", nil,
			policy.Call{EntryPoint: gateway, Actor: records, Action: "invoke", Resource: modelX, DataClasses: internal},
			noPermit},
		{"another agent's approved write", nil,
			policy.Call{EntryPoint: gateway, Actor: records, Action: "write", Resource: cases, Approved: true},
			noPermit},
		{"a person calls a model", nil,
			policy.Call{EntryPoint: gateway, Actor: maya, Action: "invoke", Resource: modelX, DataClasses: internal},
			allow("staff-use-models")},
		{"a vendor agent calls a model for a person", nil,
			policy.Call{EntryPoint: hook, Actor: helper, OnBehalfOf: &jordan, Action: "invoke", Resource: modelX, DataClasses: internal},
			noPermit},
		{"a Finance lead reads personal information", nil,
			policy.Call{EntryPoint: gateway, Actor: jordan, Action: "read", Resource: files},
			allow("finance-reads")},
		{"a person reads internal data through a vendor agent", nil,
			policy.Call{EntryPoint: connect, Actor: copilot, OnBehalfOf: &maya, Action: "read", Resource: handbook},
			allow("vendor-agents-read-for-a-person")},
		{"a Finance lead exports personal information", nil,
			policy.Call{EntryPoint: gateway, Actor: jordan, Action: "export", Resource: files, DataClasses: pii}, noPermit},
		{"a person reads a source that holds pii", nil,
			policy.Call{EntryPoint: gateway, Actor: maya, Action: "read", Resource: files}, noPermit},
		{"a person reads a file labelled pci through a vendor agent", nil,
			policy.Call{EntryPoint: connect, Actor: copilot, OnBehalfOf: &maya, Action: "read", Resource: handbook,
				DataClasses: []policy.DataClass{"pci"}}, noPermit},
		{"an agent's personal information to a model outside Canada", nil,
			policy.Call{EntryPoint: gateway, Actor: intake, Action: "invoke", Resource: modelU, DataClasses: pii},
			forbidden("pii-stays-in-canada")},
		{"a person's personal information to a model outside Canada", nil,
			policy.Call{EntryPoint: gateway, Actor: maya, Action: "invoke", Resource: modelU, DataClasses: pii},
			forbidden("pii-stays-in-canada")},
		{"other data to a model outside Canada", nil,
			policy.Call{EntryPoint: gateway, Actor: intake, Action: "invoke", Resource: modelU, DataClasses: internal},
			allow("intake-agent-uses-models")},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			src := northwindPacks(t)
			if tc.setup != nil {
				tc.setup(&src)
			}
			s, err := policy.Build(src)
			if err != nil {
				t.Fatal(err)
			}
			d := s.Evaluate(tc.call)
			if got := (outcome{d.Result, d.ReasonCode, d.Winning.Rule, d.RoutedTo}); got != tc.want {
				t.Errorf("Evaluate = %+v, want %+v\nreason: %s", got, tc.want, d.Reason)
			}
		})
	}
}
