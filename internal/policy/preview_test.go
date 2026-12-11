package policy_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/policy"
)

// helperForMaya is the Applicant helper calling tool for Maya through the
// gateway, as AURO-25's Filter asks.
func helperForMaya(tool policy.Tool) policy.Request {
	maya := realmPerson("maya-sub")
	return policy.Request{
		EntryPoint: policy.EntryPointGateway, Kind: policy.KindDecision, Identification: policy.IdentificationSigned,
		Actor:      policy.Principal{Type: policy.PrincipalVendorAgent, Issuer: vendor, Subject: "helper-app"},
		OnBehalfOf: &maya, Action: policy.ActionCall,
		Resource: &policy.Resource{Type: policy.ResourceTool, Tool: tool},
	}
}

// updateCase is the tool case-updates-need-approval gates.
var updateCase = policy.Tool{Connector: "case-system", Name: "update_case"}

// searchCases is a tool the case-tool grants name, so the helper may call it.
var searchCases = policy.Tool{Connector: "case-system", Name: "search_cases"}

// packsSnapshot is the Northwind packs with the fixture's names, update_case,
// and tools more tools in the case system, named tool_00 and on.
func packsSnapshot(t testing.TB, tools int) *policy.Snapshot {
	t.Helper()
	src := northwindPacks(t)
	withNames(&src)
	ca := "CA"
	src.Resources = append(src.Resources, policy.ResourceRow{Type: policy.ResourceTool, Key: "case-system.update-case", System: "case-system", Residency: &ca, HasCoverage: true})
	src.Tools = append(src.Tools, policy.ToolRow{Tool: updateCase, Key: "case-system.update-case"})
	src.Resources = append(src.Resources, policy.ResourceRow{Type: policy.ResourceTool, Key: "case-system.search-cases", System: "case-system", Residency: &ca, HasCoverage: true})
	src.Tools = append(src.Tools, policy.ToolRow{Tool: searchCases, Key: "case-system.search-cases"})
	for i := range tools {
		key := fmt.Sprintf("case-tool-%02d", i)
		src.Resources = append(src.Resources, policy.ResourceRow{Type: policy.ResourceTool, Key: key, System: "case-system", Residency: &ca, HasCoverage: true})
		src.Tools = append(src.Tools, policy.ToolRow{Tool: policy.Tool{Connector: "case-system", Name: fmt.Sprintf("tool_%02d", i)}, Key: key})
	}
	s, err := policy.Build(src)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func held(s *policy.Snapshot) *policy.Holder {
	var h policy.Holder
	h.Swap(s)
	return &h
}

func TestPreview(t *testing.T) {
	s := packsSnapshot(t, 0)

	t.Run("answers as Evaluate, with nothing decided", func(t *testing.T) {
		p := policy.Previewer{Holder: held(s)} // a nil Now is time.Now
		got, err := p.Preview(t.Context(), helperForMaya(searchCases))
		if err != nil {
			t.Fatal(err)
		}
		want := s.Evaluate(policy.Call{EntryPoint: policy.EntryPointGateway, Actor: helper, OnBehalfOf: &maya, Action: policy.ActionCall, Resource: ref("tool", "case-system.search-cases")})
		if got.Result != policy.ResultAllow || got.Result != want.Result || got.ReasonCode != want.ReasonCode || got.Winning != want.Winning {
			t.Errorf("Preview = %s %s %+v, want Evaluate's %s %s %+v", got.Result, got.ReasonCode, got.Winning, want.Result, want.ReasonCode, want.Winning)
		}
		if got.ID != uuid.Nil || got.ApprovalID != uuid.Nil {
			t.Errorf("ID = %s, ApprovalID = %s, want both zero", got.ID, got.ApprovalID)
		}
		if got.ApplyID != s.ApplyID() {
			t.Errorf("ApplyID = %s, want the snapshot's %s", got.ApplyID, s.ApplyID())
		}
	})

	// Preview never evaluates as approved, so a gated tool stays pending, and
	// AURO-25 offers it for the agent to ask for approval.
	t.Run("a gated call stays pending", func(t *testing.T) {
		p := policy.Previewer{Holder: held(s)}
		got, err := p.Preview(t.Context(), helperForMaya(updateCase))
		if err != nil {
			t.Fatal(err)
		}
		if got.Result != policy.ResultPending || got.Winning.Rule != "case-updates-need-approval" || got.ApprovalID != uuid.Nil {
			t.Errorf("Preview = %s %s %q, ApprovalID %s, want pending by case-updates-need-approval with a zero ApprovalID",
				got.Result, got.ReasonCode, got.Winning.Rule, got.ApprovalID)
		}
	})

	t.Run("a name Resolve doesn't know", func(t *testing.T) {
		p := policy.Previewer{Holder: held(s)}
		got, err := p.Preview(t.Context(), helperForMaya(policy.Tool{Connector: "case-system", Name: "delete_case"}))
		if err != nil {
			t.Fatal(err)
		}
		if got.Result != policy.ResultDeny || got.ReasonCode != policy.ReasonUnknownResource || got.ID != uuid.Nil {
			t.Errorf("Preview = %s %s, ID %s, want deny unknown_resource with a zero ID", got.Result, got.ReasonCode, got.ID)
		}
	})

	// The spec's "refusals and no snapshot".
	refused := map[string]policy.Request{
		"an approval token":     with(helperForMaya(lookup), func(r *policy.Request) { r.ApprovalToken = "tok-0001" }),
		"a hook request":        hookRequest(),
		"a Connect observation": observation(),
	}
	for name, r := range refused {
		t.Run(name, func(t *testing.T) {
			p := policy.Previewer{Holder: held(s)}
			got, err := p.Preview(t.Context(), r)
			if !errors.Is(err, policy.ErrInvalid) {
				t.Errorf("err = %v, want one wrapping ErrInvalid", err)
			}
			if got.Result != policy.ResultDeny || got.ReasonCode != policy.ReasonInvalidRequest {
				t.Errorf("Preview = %s %s, want deny invalid_request", got.Result, got.ReasonCode)
			}
		})
	}

	noSnapshot := map[string]policy.Previewer{
		"an empty Holder":  {Holder: &policy.Holder{}},
		"a nil Holder":     {},
		"a stale snapshot": {Holder: held(s), Now: func() time.Time { return s.BuiltAt().Add(25 * time.Hour) }},
	}
	for name, p := range noSnapshot {
		t.Run(name, func(t *testing.T) {
			got, err := p.Preview(t.Context(), helperForMaya(lookup))
			if !errors.Is(err, policy.ErrNoSnapshot) {
				t.Errorf("err = %v, want ErrNoSnapshot", err)
			}
			if got.Result != policy.ResultDeny || got.ReasonCode != policy.ReasonUnavailable {
				t.Errorf("Preview = %s %s, want deny unavailable", got.Result, got.ReasonCode)
			}
		})
	}
}

// design.md: AURO-25 previews each tool of a tools/list, so 50 tools should
// cost under 1 ms. One op is one 50-tool list. The Applicant helper acting for
// Maya is the costlier case: Evaluate runs a pass for each principal.
func BenchmarkPreview(b *testing.B) {
	const tools = 50
	p := policy.Previewer{Holder: held(packsSnapshot(b, tools))}
	intakeAgent := policy.Principal{Type: policy.PrincipalAgent, Issuer: realm, Subject: "intake-client"}
	for name, request := range map[string]func(policy.Tool) policy.Request{
		"the intake agent": func(t policy.Tool) policy.Request {
			r := helperForMaya(t)
			r.Actor, r.OnBehalfOf = intakeAgent, nil
			return r
		},
		"the Applicant helper for Maya": helperForMaya,
	} {
		b.Run(name, func(b *testing.B) {
			list := make([]policy.Request, tools)
			for i := range list {
				list[i] = request(policy.Tool{Connector: "case-system", Name: fmt.Sprintf("tool_%02d", i)})
				if d, err := p.Preview(b.Context(), list[i]); err != nil || d.Result != policy.ResultAllow {
					b.Fatalf("tool_%02d: Preview = %s %s, %v, want allow", i, d.Result, d.ReasonCode, err)
				}
			}
			for b.Loop() {
				for _, r := range list {
					_, _ = p.Preview(b.Context(), r)
				}
			}
		})
	}
}
