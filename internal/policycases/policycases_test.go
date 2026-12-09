package policycases_test

import (
	"encoding/json"
	"errors"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"

	pb "github.com/Type-B-Digital/auro/internal/generated/authorizerpb"
	"github.com/Type-B-Digital/auro/internal/policy"
	"github.com/Type-B-Digital/auro/internal/policycases"
)

const minimal = `
  - name: the intake agent invokes Model X
    principal: agent:intake-agent
    action: invoke
    resource: model:model-x
    expect: allow
`

func TestParse(t *testing.T) {
	calls, err := policycases.Parse([]byte(`schema_version: 1
cases:
  - name: Copilot exports for Jordan
    entry_point: hook
    principal: vendor_agent:applicant-helper
    on_behalf_of: person:jordan.blake
    action: export
    resource: data_source:applicant-files
    purpose: application_assessment
    data_classes: [pii, internal]
    approved: true
    expect: deny
    rule: no-pii-export-by-vendor-agents
    reason_code: forbidden
    routed_to: model:model-y
    tags: [scene-2, hook]
    known_failure: none
` + minimal))
	if err != nil {
		t.Fatal(err)
	}
	want := []policy.Call{
		{
			EntryPoint: policy.EntryPointHook, Actor: policy.Ref{Type: "vendor_agent", Key: "applicant-helper"},
			OnBehalfOf: &policy.Ref{Type: "person", Key: "jordan.blake"}, Action: policy.ActionExport,
			Resource:    policy.Ref{Type: "data_source", Key: "applicant-files"},
			DataClasses: []policy.DataClass{policy.DataClassPII, policy.DataClassInternal},
			Purpose:     "application_assessment", Approved: true,
		},
		{
			EntryPoint: policy.EntryPointGateway, Actor: policy.Ref{Type: "agent", Key: "intake-agent"},
			Action: policy.ActionInvoke, Resource: policy.Ref{Type: "model", Key: "model-x"},
		},
	}
	if !reflect.DeepEqual(calls, want) {
		t.Errorf("Parse = %+v, want %+v", calls, want)
	}
}

// Cases keeps what each case expects beside its call, routed_to as a model key.
func TestCases(t *testing.T) {
	cases, err := policycases.Cases([]byte(`schema_version: 1
cases:
  - name: personal information meant for Model X goes to Model Y
    principal: agent:intake-agent
    action: invoke
    resource: model:model-x
    data_classes: [pii]
    expect: allow
    reason_code: routed
    routed_to: model:model-y
    rule: pii-to-approved-model
    known_failure: fixed by AURO-0
` + minimal))
	if err != nil {
		t.Fatal(err)
	}
	invoke := func(dc ...policy.DataClass) policy.Call {
		return policy.Call{EntryPoint: policy.EntryPointGateway, Actor: policy.Ref{Type: "agent", Key: "intake-agent"},
			Action: policy.ActionInvoke, Resource: policy.Ref{Type: "model", Key: "model-x"}, DataClasses: dc}
	}
	want := []policycases.Case{
		{Name: "personal information meant for Model X goes to Model Y", Call: invoke(policy.DataClassPII),
			Expect: policy.ResultAllow, Rule: "pii-to-approved-model", ReasonCode: "routed", RoutedTo: "model-y",
			KnownFailure: "fixed by AURO-0"},
		{Name: "the intake agent invokes Model X", Call: invoke(), Expect: policy.ResultAllow},
	}
	if !reflect.DeepEqual(cases, want) {
		t.Errorf("Cases = %+v, want %+v", cases, want)
	}
}

func TestCheck(t *testing.T) {
	routed := policycases.Case{Name: "routed", Expect: policy.ResultAllow, Rule: "pii-to-approved-model",
		ReasonCode: "routed", RoutedTo: "model-y"}
	answer := policy.Decision{Result: policy.ResultAllow, ReasonCode: "routed", RoutedTo: "model-y",
		Winning: policy.Match{Rule: "pii-to-approved-model", Policy: "approved-models", Effect: policy.EffectRoute}}
	with := func(change func(*policy.Decision)) policy.Decision {
		d := answer
		change(&d)
		return d
	}
	tests := []struct {
		name string
		c    policycases.Case
		d    policy.Decision
		want []string
	}{
		{"every field matches", routed, answer, nil},
		{"the result", routed, with(func(d *policy.Decision) { d.Result = policy.ResultDeny }),
			[]string{`expect: want "allow", got "deny"`}},
		{"the winning rule", routed, with(func(d *policy.Decision) { d.Winning.Rule = "model-approval" }),
			[]string{`rule: want "pii-to-approved-model", got "model-approval"`}},
		{"no rule decided", routed, with(func(d *policy.Decision) { d.Winning = policy.Match{} }),
			[]string{`rule: want "pii-to-approved-model", got ""`}},
		{"the reason code", routed, with(func(d *policy.Decision) { d.ReasonCode = "allowed" }),
			[]string{`reason_code: want "routed", got "allowed"`}},
		{"the routed-to model", routed, with(func(d *policy.Decision) { d.RoutedTo = "model-x" }),
			[]string{`routed_to: want "model:model-y", got "model:model-x"`}},
		{"not routed", routed, with(func(d *policy.Decision) { d.RoutedTo = "" }),
			[]string{`routed_to: want "model:model-y", got ""`}},
		{"every field, in order", routed, policy.Decision{Result: policy.ResultDeny, ReasonCode: "no_permit"}, []string{
			`expect: want "allow", got "deny"`, `rule: want "pii-to-approved-model", got ""`,
			`reason_code: want "routed", got "no_permit"`, `routed_to: want "model:model-y", got ""`,
		}},
		// A field the case leaves out isn't compared: only the result is.
		{"a case that names only its result", policycases.Case{Name: "bare", Expect: policy.ResultAllow}, answer, nil},
		{"a case that names only its result, answered wrongly", policycases.Case{Name: "bare", Expect: policy.ResultPending}, answer,
			[]string{`expect: want "pending", got "allow"`}},
		// Check leaves the mark to the caller, so a marked case is compared as any other.
		{"a known failure", policycases.Case{Name: "marked", Expect: policy.ResultDeny, KnownFailure: "fixed by AURO-0"}, answer,
			[]string{`expect: want "deny", got "allow"`}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := policycases.Check(tc.c, tc.d); !slices.Equal(got, tc.want) {
				t.Errorf("Check = %q, want %q", got, tc.want)
			}
		})
	}
}

// The doc says YAML or JSON, so a JSON file is held to the same reading.
func TestParseJSON(t *testing.T) {
	calls, err := policycases.Parse([]byte(`{"schema_version": 1, "cases": [{"name": "an approved write", "principal": "agent:intake-agent",
		"action": "write", "resource": "system:case-system", "approved": true, "expect": "allow"}]}`))
	want := []policy.Call{{EntryPoint: policy.EntryPointGateway, Actor: policy.Ref{Type: "agent", Key: "intake-agent"},
		Action: policy.ActionWrite, Resource: policy.Ref{Type: "system", Key: "case-system"}, Approved: true}}
	if err != nil || !reflect.DeepEqual(calls, want) {
		t.Errorf("Parse = %+v, %v; want %+v", calls, err, want)
	}
}

func TestParseRefuses(t *testing.T) {
	// second is a file whose second case is the minimal one with field set to value.
	second := func(field, value string) string {
		fields := map[string]string{"name": "a second case", "principal": "agent:intake-agent", "action": "invoke", "resource": "model:model-x", "expect": "allow"}
		fields[field] = value
		file := "schema_version: 1\ncases:" + minimal + "  -"
		for _, k := range slices.Sorted(maps.Keys(fields)) {
			file += " " + k + ": " + fields[k] + "\n   "
		}
		return file
	}
	tests := []struct{ name, file, want string }{
		{"an empty file", "", "the case file is empty"},
		{"two documents", "schema_version: 1\ncases:" + minimal + "---\nschema_version: 1\n", "more than one YAML document"},
		{"no schema_version", "cases:" + minimal, "schema_version 0 is not a known format"},
		{"schema_version 2", "schema_version: 2\ncases:" + minimal, "schema_version 2 is not a known format"},
		{"no cases", "schema_version: 1\ncases: []\n", "holds no cases"},
		{"an unknown top-level field", "schema_version: 1\nlabels: []\ncases:" + minimal, "field labels not found"},
		{"over 1 MiB", "schema_version: 1\ncases:" + minimal + "# " + strings.Repeat("x", 1<<20), "over the 1 MiB limit"},
		{"on behalf of null", second("on_behalf_of", "~"), "line 11 is null"},
		{"approved null", second("approved", "null"), "line 9 is null"},
		{"an unknown case field", second("labels", "[label-applicant-confidential]"), "field labels not found"},
		{"approved is yes", second("approved", "yes"), `want true or false, not "yes"`},
		{"approved is a string", second("approved", `"true"`), `want true or false, not "true"`},
		{"no name", second("name", `""`), "case 2: name is required"},
		{"an unknown entry point", second("entry_point", "api"), `case 2: entry_point "api"`},
		{"an empty entry point", second("entry_point", `""`), `case 2: entry_point ""`},
		{"a group as principal", second("principal", "group:finance-leads"), `case 2: principal "group:finance-leads"`},
		{"a principal with no type", second("principal", "intake-agent"), `case 2: principal "intake-agent"`},
		{"a principal key in capitals", second("principal", "agent:Intake-Agent"), `case 2: principal "agent:Intake-Agent"`},
		{"on behalf of an agent", second("on_behalf_of", "agent:intake-agent"), `case 2: on_behalf_of "agent:intake-agent"`},
		{"on behalf of no one, said empty", second("on_behalf_of", `""`), `case 2: on_behalf_of ""`},
		{"an unknown action", second("action", "delete"), `case 2: action "delete"`},
		{"a person as resource", second("resource", "person:maya.chen"), `case 2: resource "person:maya.chen"`},
		{"a purpose in capitals", second("purpose", "Marketing"), `case 2: purpose "Marketing"`},
		{"an empty purpose", second("purpose", `""`), `case 2: purpose ""`},
		{"an unknown data class", second("data_classes", "[pi]"), `case 2: data_classes: "pi"`},
		{"a repeated data class", second("data_classes", "[pii, pii]"), `case 2: data_classes: "pii"`},
		{"an unknown expectation", second("expect", "maybe"), `case 2: expect "maybe"`},
		{"routed to a key with no type", second("routed_to", "model-y"), `case 2: routed_to "model-y"`},
		{"a repeated tag", second("tags", "[scene-3, scene-3]"), "case 2: tags repeat a tag"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			calls, err := policycases.Parse([]byte(tc.file))
			if err == nil || !strings.Contains(err.Error(), tc.want) || calls != nil {
				t.Errorf("Parse = %v, %v; want no calls and an error holding %q\n%s", calls, err, tc.want, tc.file)
			}
			cases, err := policycases.Cases([]byte(tc.file))
			if err == nil || !strings.Contains(err.Error(), tc.want) || cases != nil {
				t.Errorf("Cases = %v, %v; want no cases and an error holding %q\n%s", cases, err, tc.want, tc.file)
			}
		})
	}
}

func TestResponse(t *testing.T) {
	ids := []uuid.UUID{uuid.MustParse("01900000-0000-7000-8000-000000000001"), uuid.MustParse("01900000-0000-7000-8000-000000000002"),
		uuid.MustParse("5eed0b00-0000-4000-8000-000000000001")}
	gate := policy.Match{Rule: "case-writes-need-approval", Policy: "privacy-act-starter", Effect: policy.EffectRequireApproval, OnBehalfOf: true}
	got := policycases.Response(policy.Decision{
		ID: ids[0], Result: policy.ResultPending, Reason: "Waiting for approval", ReasonCode: policy.ReasonApprovalRequired,
		Winning: gate, Matched: []policy.Match{gate, {Rule: "intake-agent-writes-cases", Policy: "northwind-access", Effect: policy.EffectAllow}},
		ApprovalID: ids[1], RoutedTo: "model-y", ApplyID: ids[2],
	})
	pbGate := &pb.Match{Rule: "case-writes-need-approval", Policy: "privacy-act-starter", Effect: pb.Effect_EFFECT_REQUIRE_APPROVAL, OnBehalfOf: true}
	want := &pb.DecideResponse{
		DecisionId: ids[0].String(), Result: pb.Result_RESULT_PENDING, Reason: "Waiting for approval", ReasonCode: "approval_required",
		Winning: pbGate, Matched: []*pb.Match{pbGate, {Rule: "intake-agent-writes-cases", Policy: "northwind-access", Effect: pb.Effect_EFFECT_ALLOW}},
		ApprovalId: ids[1].String(), RoutedTo: "model-y", ApplyId: ids[2].String(),
	}
	if !proto.Equal(got, want) {
		t.Errorf("Response = %v, want %v", got, want)
	}

	t.Run("unset values stay unset", func(t *testing.T) {
		got := policycases.Response(policy.Decision{Result: "maybe", Matched: []policy.Match{{Rule: "r", Effect: "maybe"}}})
		if want := (&pb.DecideResponse{Matched: []*pb.Match{{Rule: "r"}}}); !proto.Equal(got, want) {
			t.Errorf("Response = %v, want %v: no ids, no winning, and UNSPECIFIED for what the contract doesn't have", got, want)
		}
	})

	t.Run("every result and effect by name", func(t *testing.T) {
		for result, want := range map[policy.Result]pb.Result{
			policy.ResultAllow: pb.Result_RESULT_ALLOW, policy.ResultDeny: pb.Result_RESULT_DENY, policy.ResultPending: pb.Result_RESULT_PENDING,
		} {
			if got := policycases.Response(policy.Decision{Result: result}).GetResult(); got != want {
				t.Errorf("%s is %s, want %s", result, got, want)
			}
		}
		for effect, want := range map[policy.Effect]pb.Effect{
			policy.EffectAllow: pb.Effect_EFFECT_ALLOW, policy.EffectDeny: pb.Effect_EFFECT_DENY, policy.EffectRequireApproval: pb.Effect_EFFECT_REQUIRE_APPROVAL,
			policy.EffectRoute: pb.Effect_EFFECT_ROUTE, policy.EffectRedact: pb.Effect_EFFECT_REDACT,
		} {
			if got := policycases.Response(policy.Decision{Winning: policy.Match{Effect: effect}}).GetWinning().GetEffect(); got != want {
				t.Errorf("%s is %s, want %s", effect, got, want)
			}
		}
	})
}

func TestWrite(t *testing.T) {
	ca, applyID := "CA", uuid.MustParse("5eed0b00-0000-4000-8000-000000000001")
	s, err := policy.Build(policy.Source{
		ApplyID:    applyID,
		Principals: []policy.PrincipalRow{{Type: policy.PrincipalPerson, Key: "maya.chen"}},
		Resources: []policy.ResourceRow{{Type: policy.ResourceModel, Key: "model-y", Residency: &ca, HasCoverage: true,
			Approval: "approved", AllowedDataClasses: []policy.DataClass{"internal"}}},
		Rules: []policy.RuleRow{{Key: "staff-use-models", Policy: "northwind-access",
			Source: `@id("staff-use-models") @rule("Staff may use models.") permit (principal is person, action == Action::"invoke", resource is model);`}},
	})
	if err != nil {
		t.Fatal(err)
	}
	invoke := func(person string) policy.Call {
		return policy.Call{EntryPoint: policy.EntryPointGateway, Actor: policy.Ref{Type: "person", Key: person},
			Action: policy.ActionInvoke, Resource: policy.Ref{Type: "model", Key: "model-y"}}
	}
	var out strings.Builder
	if err := policycases.Write(&out, s, []policy.Call{invoke("maya.chen"), invoke("nobody")}); err != nil {
		t.Fatal(err)
	}

	staff := map[string]any{"rule": "staff-use-models", "policy": "northwind-access", "effect": "EFFECT_ALLOW"}
	want := []map[string]any{
		{"result": "RESULT_ALLOW", "reason": "Allowed by staff-use-models in northwind-access: Staff may use models.",
			"reason_code": "allowed", "winning": staff, "matched": []any{staff}, "apply_id": applyID.String()},
		{"result": "RESULT_DENY", "reason": "The acting person isn't registered", "reason_code": "unknown_principal", "apply_id": applyID.String()},
	}
	lines := strings.Split(out.String(), "\n")
	if len(lines) != len(want)+1 || lines[len(want)] != "" {
		t.Fatalf("Write wrote %q, want %d lines, each ending in a newline", out.String(), len(want))
	}
	for i, line := range lines[:len(want)] {
		var got map[string]any
		if err := json.Unmarshal([]byte(line), &got); err != nil {
			t.Fatalf("line %d isn't one JSON object: %v\n%s", i+1, err, line)
		}
		if id, err := uuid.Parse(got["decision_id"].(string)); err != nil || id.Version() != 7 {
			t.Errorf("line %d: decision_id %v isn't a UUIDv7", i+1, got["decision_id"])
		}
		delete(got, "decision_id")
		if !reflect.DeepEqual(got, want[i]) {
			t.Errorf("line %d is %v, want %v", i+1, got, want[i])
		}
	}

	t.Run("a failed write", func(t *testing.T) {
		if err := policycases.Write(failing{}, s, []policy.Call{invoke("maya.chen")}); !errors.Is(err, errFull) {
			t.Errorf("Write = %v, want %v", err, errFull)
		}
	})
}

var errFull = errors.New("the disk is full")

type failing struct{}

func (failing) Write([]byte) (int, error) { return 0, errFull }
