package toolaccess_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/policy"
	"github.com/Type-B-Digital/auro/internal/policy/policytest"
	"github.com/Type-B-Digital/auro/internal/toolaccess"
)

// The spec's agent, person and tools.
var (
	agent        = policy.Principal{Type: policy.PrincipalAgent, Issuer: "https://idp.northwind.example", Subject: "intake-agent"}
	caseworker   = policy.Principal{Type: policy.PrincipalPerson, Issuer: "https://idp.northwind.example", Subject: "caseworker-17"}
	searchCases  = policy.Tool{Connector: "case-system", Name: "search_cases"}
	updateCase   = policy.Tool{Connector: "case-system", Name: "update_case"}
	sendCaseFile = policy.Tool{Connector: "case-system", Name: "send_case_file"}
	exportCases  = policy.Tool{Connector: "case-system", Name: "export_cases"}
)

const (
	approvalID = "0b9c6f1e-4d7a-4c3e-9a51-2f8e7d6c5b4a"
	token      = policy.Token("apt-example-token")
)

// answers is a Fake's Answer from a tool name to a result. A tool it doesn't
// name is denied.
func answers(results map[string]policy.Result) func(policy.Request) policy.Decision {
	return func(r policy.Request) policy.Decision {
		res, ok := results[r.Resource.Tool.Name]
		if !ok {
			return policy.Decision{Result: policy.ResultDeny, ReasonCode: policy.ReasonNoPermit}
		}
		return policy.Decision{Result: res}
	}
}

// denies is a Fake's Answer that denies the tools it names with their reason
// codes, and allows the rest.
func denies(codes map[string]string) func(policy.Request) policy.Decision {
	return func(r policy.Request) policy.Decision {
		if code, ok := codes[r.Resource.Tool.Name]; ok {
			return policy.Decision{Result: policy.ResultDeny, ReasonCode: code}
		}
		return policy.Decision{Result: policy.ResultAllow}
	}
}

// want is the request both methods build, as "Preview is asked with the tool
// and the agent" lists it.
func want(onBehalfOf *policy.Principal, t policy.Tool, tok policy.Token) policy.Request {
	return policy.Request{
		EntryPoint:     policy.EntryPointGateway,
		Kind:           policy.KindDecision,
		Identification: policy.IdentificationSigned,
		Actor:          agent,
		OnBehalfOf:     onBehalfOf,
		Action:         policy.ActionCall,
		Resource:       &policy.Resource{Type: policy.ResourceTool, Tool: t},
		ApprovalToken:  tok,
	}
}

func TestFilter(t *testing.T) {
	ctx := context.Background()
	listed := []policy.Tool{updateCase, {Connector: "case-system", Name: "close_case"}, searchCases}

	t.Run("keeps allowed and pending tools in order", func(t *testing.T) {
		f := &policytest.Fake{Answer: answers(map[string]policy.Result{
			"search_cases": policy.ResultAllow,
			"update_case":  policy.ResultPending,
		})}
		got := toolaccess.New(f).Filter(ctx, agent, nil, listed)
		if w := []policy.Tool{updateCase, searchCases}; !slices.Equal(got, w) {
			t.Errorf("Filter = %v, want %v", got, w)
		}
	})

	t.Run("a forbidden tool is listed", func(t *testing.T) {
		f := &policytest.Fake{Answer: denies(map[string]string{"send_case_file": policy.ReasonForbidden})}
		got := toolaccess.New(f).Filter(ctx, agent, nil, []policy.Tool{searchCases, sendCaseFile})
		if w := []policy.Tool{searchCases, sendCaseFile}; !slices.Equal(got, w) {
			t.Errorf("Filter = %v, want %v", got, w)
		}
	})

	t.Run("forbidden with no result is hidden", func(t *testing.T) {
		f := &policytest.Fake{Answer: func(r policy.Request) policy.Decision {
			if r.Resource.Tool == sendCaseFile {
				return policy.Decision{ReasonCode: policy.ReasonForbidden}
			}
			return policy.Decision{Result: policy.ResultAllow}
		}}
		got := toolaccess.New(f).Filter(ctx, agent, nil, []policy.Tool{searchCases, sendCaseFile})
		if w := []policy.Tool{searchCases}; !slices.Equal(got, w) {
			t.Errorf("Filter = %v, want %v", got, w)
		}
	})

	t.Run("an unknown tool is hidden", func(t *testing.T) {
		f := &policytest.Fake{Answer: denies(map[string]string{"export_cases": policy.ReasonUnknownResource})}
		got := toolaccess.New(f).Filter(ctx, agent, nil, []policy.Tool{searchCases, exportCases})
		if w := []policy.Tool{searchCases}; !slices.Equal(got, w) {
			t.Errorf("Filter = %v, want %v", got, w)
		}
	})

	// Every code in policy.go but forbidden, and an empty one, so only
	// forbidden lists a denied tool.
	for _, code := range []string{
		policy.ReasonAllowed, policy.ReasonRouted, policy.ReasonNoPermit, policy.ReasonApprovalRequired, policy.ReasonApprovalInvalid, policy.ReasonUnknownPrincipal,
		policy.ReasonUnknownResource, policy.ReasonUnknownLabel, policy.ReasonRouteConflict,
		policy.ReasonEvaluationError, policy.ReasonInvalidRequest, policy.ReasonUnavailable, "",
	} {
		t.Run("every other deny hidden: "+code, func(t *testing.T) {
			f := &policytest.Fake{Answer: denies(map[string]string{"update_case": code})}
			got := toolaccess.New(f).Filter(ctx, agent, nil, []policy.Tool{searchCases, updateCase})
			if w := []policy.Tool{searchCases}; !slices.Equal(got, w) {
				t.Errorf("Filter = %v, want %v", got, w)
			}
		})
	}

	t.Run("listing never decides", func(t *testing.T) {
		f := &policytest.Fake{Answer: answers(map[string]policy.Result{
			"search_cases": policy.ResultAllow,
			"update_case":  policy.ResultPending,
		})}
		toolaccess.New(f).Filter(ctx, agent, nil, listed)
		if got := f.Requests(); len(got) != 0 {
			t.Errorf("Decide answered %d requests, want none", len(got))
		}
		if got := f.Previews(); len(got) != len(listed) {
			t.Errorf("Preview answered %d requests, want one per tool, %d", len(got), len(listed))
		}
	})

	t.Run("Preview is asked with the tool and the agent", func(t *testing.T) {
		f := &policytest.Fake{}
		toolaccess.New(f).Filter(ctx, agent, nil, []policy.Tool{searchCases})
		got := f.Previews()
		if len(got) != 1 || !reflect.DeepEqual(got[0], want(nil, searchCases, "")) {
			t.Errorf("Previews() = %+v, want only %+v", got, want(nil, searchCases, ""))
		}
	})

	t.Run("an agent acting for a person", func(t *testing.T) {
		f := &policytest.Fake{}
		toolaccess.New(f).Filter(ctx, agent, &caseworker, []policy.Tool{searchCases})
		got := f.Previews()
		if len(got) != 1 || !reflect.DeepEqual(got[0], want(&caseworker, searchCases, "")) {
			t.Errorf("Previews() = %+v, want only %+v", got, want(&caseworker, searchCases, ""))
		}
	})

	t.Run("Preview fails for one tool", func(t *testing.T) {
		f := &policytest.Fake{
			Answer: answers(map[string]policy.Result{"search_cases": policy.ResultAllow, "update_case": policy.ResultAllow}),
			Fail: func(r policy.Request) error {
				if r.Resource.Tool == updateCase {
					return errors.New("evaluator unavailable")
				}
				return nil
			},
		}
		got := toolaccess.New(f).Filter(ctx, agent, nil, []policy.Tool{searchCases, updateCase})
		if w := []policy.Tool{searchCases}; !slices.Equal(got, w) {
			t.Errorf("Filter = %v, want %v", got, w)
		}
	})

	t.Run("no actor", func(t *testing.T) {
		f := &policytest.Fake{Answer: answers(map[string]policy.Result{"search_cases": policy.ResultAllow})}
		noSubject := agent
		noSubject.Subject = ""
		if got := toolaccess.New(f).Filter(ctx, noSubject, nil, []policy.Tool{searchCases}); len(got) != 0 {
			t.Errorf("Filter = %v, want no tools", got)
		}
		if got := f.Previews(); len(got) != 0 {
			t.Errorf("the fake answered %d previews, want none valid", len(got))
		}
	})

	t.Run("a half-filled person acted for", func(t *testing.T) {
		f := &policytest.Fake{Answer: answers(map[string]policy.Result{"search_cases": policy.ResultAllow})}
		half := caseworker
		half.Issuer = ""
		if got := toolaccess.New(f).Filter(ctx, agent, &half, []policy.Tool{searchCases}); len(got) != 0 {
			t.Errorf("Filter = %v, want no tools", got)
		}
		if got := f.Previews(); len(got) != 0 {
			t.Errorf("the fake answered %d previews, want none valid", len(got))
		}
	})

	t.Run("an empty connector", func(t *testing.T) {
		f := &policytest.Fake{Answer: answers(map[string]policy.Result{"search_cases": policy.ResultAllow})}
		got := toolaccess.New(f).Filter(ctx, agent, nil, []policy.Tool{{Name: "search_cases"}})
		if len(got) != 0 {
			t.Errorf("Filter = %v, want no tools", got)
		}
	})

	t.Run("an empty list is empty, not nil", func(t *testing.T) {
		got := toolaccess.New(&policytest.Fake{}).Filter(ctx, agent, nil, nil)
		if got == nil || len(got) != 0 {
			t.Errorf("Filter = %#v, want an empty, non-nil slice", got)
		}
	})

	t.Run("an error hides the tool whatever the result says", func(t *testing.T) {
		if got := toolaccess.New(brokenDecider{allowed}).Filter(ctx, agent, nil, []policy.Tool{searchCases}); len(got) != 0 {
			t.Errorf("Filter = %v, want no tools", got)
		}
	})

	t.Run("an error hides a forbidden tool", func(t *testing.T) {
		if got := toolaccess.New(brokenDecider{forbidden}).Filter(ctx, agent, nil, []policy.Tool{sendCaseFile}); len(got) != 0 {
			t.Errorf("Filter = %v, want no tools", got)
		}
	})
}

func TestCheck(t *testing.T) {
	ctx := context.Background()

	t.Run("a permitted call", func(t *testing.T) {
		f := &policytest.Fake{Answer: answers(map[string]policy.Result{"search_cases": policy.ResultAllow})}
		if d := toolaccess.New(f).Check(ctx, agent, nil, searchCases, ""); d.Result != policy.ResultAllow {
			t.Errorf("Check = %s, want allow", d.Result)
		}
	})

	t.Run("a forbidden call keeps its reason", func(t *testing.T) {
		reason := "Blocked by agent-registration: this agent may only read the case system."
		f := &policytest.Fake{Answer: func(policy.Request) policy.Decision {
			return policy.Decision{Result: policy.ResultDeny, Reason: reason, ReasonCode: policy.ReasonForbidden}
		}}
		d := toolaccess.New(f).Check(ctx, agent, nil, updateCase, "")
		if d.Result != policy.ResultDeny || d.Reason != reason {
			t.Errorf("Check = %s %q, want deny %q", d.Result, d.Reason, reason)
		}
	})

	t.Run("a call that needs approval keeps its approval ID", func(t *testing.T) {
		id := uuid.MustParse(approvalID)
		f := &policytest.Fake{Answer: func(policy.Request) policy.Decision {
			return policy.Decision{Result: policy.ResultPending, ApprovalID: id, ReasonCode: policy.ReasonApprovalRequired}
		}}
		d := toolaccess.New(f).Check(ctx, agent, nil, updateCase, "")
		if d.Result != policy.ResultPending || d.ApprovalID != id {
			t.Errorf("Check = %s %s, want pending %s", d.Result, d.ApprovalID, id)
		}
	})

	t.Run("a retry carries its approval token", func(t *testing.T) {
		f := &policytest.Fake{}
		toolaccess.New(f).Check(ctx, agent, nil, updateCase, token)
		got := f.Requests()
		if len(got) != 1 || got[0].ApprovalToken != token {
			t.Fatalf("Decide answered %d requests, want one with the approval token", len(got))
		}
	})

	t.Run("arguments never reach the Decider", func(t *testing.T) {
		f := &policytest.Fake{}
		toolaccess.New(f).Check(ctx, agent, nil, searchCases, "")
		got := f.Requests()
		if len(got) != 1 || !reflect.DeepEqual(got[0], want(nil, searchCases, "")) {
			t.Errorf("Requests() = %+v, want only %+v", got, want(nil, searchCases, ""))
		}
	})

	t.Run("an agent acting for a person", func(t *testing.T) {
		f := &policytest.Fake{}
		toolaccess.New(f).Check(ctx, agent, &caseworker, searchCases, token)
		got := f.Requests()
		if len(got) != 1 || !reflect.DeepEqual(got[0], want(&caseworker, searchCases, token)) {
			t.Errorf("Requests() = %+v, want only %+v", got, want(&caseworker, searchCases, token))
		}
	})

	t.Run("Decide fails on a call", func(t *testing.T) {
		f := &policytest.Fake{
			Answer: answers(map[string]policy.Result{"search_cases": policy.ResultAllow}),
			Fail:   func(policy.Request) error { return errors.New("evaluator unavailable") },
		}
		d := toolaccess.New(f).Check(ctx, agent, nil, searchCases, "")
		if d.Result != policy.ResultDeny || d.ReasonCode != policy.ReasonUnavailable {
			t.Errorf("Check = %s %s, want deny unavailable", d.Result, d.ReasonCode)
		}
	})

	t.Run("no actor on a call", func(t *testing.T) {
		f := &policytest.Fake{Answer: answers(map[string]policy.Result{"search_cases": policy.ResultAllow})}
		noIssuer := agent
		noIssuer.Issuer = ""
		d := toolaccess.New(f).Check(ctx, noIssuer, nil, searchCases, "")
		if d.Result != policy.ResultDeny || d.ReasonCode != policy.ReasonInvalidRequest {
			t.Errorf("Check = %s %s, want deny invalid_request", d.Result, d.ReasonCode)
		}
		if got := f.Requests(); len(got) != 0 {
			t.Errorf("the fake answered %d requests, want none valid", len(got))
		}
	})

	t.Run("a half-filled person acted for on a call", func(t *testing.T) {
		f := &policytest.Fake{Answer: answers(map[string]policy.Result{"search_cases": policy.ResultAllow})}
		half := caseworker
		half.Subject = ""
		d := toolaccess.New(f).Check(ctx, agent, &half, searchCases, "")
		if d.Result != policy.ResultDeny || d.ReasonCode != policy.ReasonInvalidRequest {
			t.Errorf("Check = %s %s, want deny invalid_request", d.Result, d.ReasonCode)
		}
		if got := f.Requests(); len(got) != 0 {
			t.Errorf("the fake answered %d requests, want none valid", len(got))
		}
	})

	t.Run("an empty connector on a call", func(t *testing.T) {
		f := &policytest.Fake{Answer: answers(map[string]policy.Result{"search_cases": policy.ResultAllow})}
		d := toolaccess.New(f).Check(ctx, agent, nil, policy.Tool{Name: "search_cases"}, "")
		if d.Result != policy.ResultDeny {
			t.Errorf("Check = %s, want deny", d.Result)
		}
	})

	t.Run("an error is a deny whatever the result says", func(t *testing.T) {
		d := toolaccess.New(brokenDecider{allowed}).Check(ctx, agent, nil, searchCases, "")
		if d.Result != policy.ResultDeny {
			t.Errorf("Check = %s, want deny", d.Result)
		}
	})
}

// brokenDecider breaks the contract: it returns its own decision with an
// error, where the contract returns an unavailable deny.
type brokenDecider struct{ d policy.Decision }

var (
	allowed   = policy.Decision{Result: policy.ResultAllow}
	forbidden = policy.Decision{Result: policy.ResultDeny, ReasonCode: policy.ReasonForbidden}
)

func (b brokenDecider) Decide(context.Context, policy.Request) (policy.Decision, error) {
	return b.d, errors.New("broken")
}

func (b brokenDecider) Preview(context.Context, policy.Request) (policy.Decision, error) {
	return b.d, errors.New("broken")
}

// BenchmarkFilter is design.md's performance check: 50 tools against an
// in-memory fake stays under 1 ms.
func BenchmarkFilter(b *testing.B) {
	tools := make([]policy.Tool, 50)
	for i := range tools {
		tools[i] = policy.Tool{Connector: "case-system", Name: fmt.Sprintf("tool_%02d", i)}
	}
	allow := func(policy.Request) policy.Decision { return policy.Decision{Result: policy.ResultAllow} }
	ctx := context.Background()
	for b.Loop() {
		b.StopTimer()
		// A fresh fake, so its recorded previews don't grow across iterations.
		s := toolaccess.New(&policytest.Fake{Answer: allow})
		b.StartTimer()
		s.Filter(ctx, agent, nil, tools)
	}
}
