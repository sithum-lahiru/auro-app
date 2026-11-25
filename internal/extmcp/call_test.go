package extmcp_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/Type-B-Digital/auro/internal/generated/extmcppb"
	"github.com/Type-B-Digital/auro/internal/policy"
	"github.com/Type-B-Digital/auro/internal/policy/policytest"
)

const (
	approvalID = "0b9c6f1e-4d7a-4c3e-9a51-2f8e7d6c5b4a"
	token      = "apt-example-token"
)

func call(t *testing.T, c extmcppb.ExtMcpClient, md *structpb.Struct, params string, services ...string) *extmcppb.McpRequestResult {
	t.Helper()
	if services == nil {
		services = []string{"case-system"}
	}
	out, err := c.CheckRequest(t.Context(), &extmcppb.McpRequest{
		ServiceNames: services, Method: "tools/call", MetadataContext: md, McpRequest: []byte(params),
	})
	if err != nil {
		t.Fatalf("CheckRequest: %v", err)
	}
	return out
}

const callSearch = `{"name":"search_cases","arguments":{"applicant":"Jordan Example"}}`
const callUpdate = `{"name":"update_case","arguments":{}}`

func TestCall(t *testing.T) {
	allowSearch := answers(map[string]policy.Result{"search_cases": policy.ResultAllow})

	t.Run("a permitted call drops the approval token header", func(t *testing.T) {
		c, _ := start(t, &policytest.Fake{Answer: allowSearch})
		out := call(t, c, metadata(t, map[string]any{"auro_approval_token": token}), callSearch)
		if out.GetPass() == nil || !reflect.DeepEqual(out.GetHeaderMutation().GetRemove(), []string{"x-auro-approval-token"}) {
			t.Errorf("result = %v, want pass removing x-auro-approval-token", out)
		}
	})

	t.Run("a forbidden call", func(t *testing.T) {
		reason := "Blocked by agent-registration: this agent may only read the case system."
		c, _ := start(t, &policytest.Fake{Answer: func(policy.Request) policy.Decision {
			return policy.Decision{Result: policy.ResultDeny, Reason: reason}
		}})
		out := call(t, c, metadata(t, nil), callUpdate)
		if code(out) != extmcppb.AuthorizationError_PERMISSION_DENIED || out.GetError().GetReason() != reason {
			t.Errorf("result = %v, want PERMISSION_DENIED with the reason", out)
		}
	})

	t.Run("a call that needs approval", func(t *testing.T) {
		reason := "Waiting for approval under case-updates-need-approval in the Privacy Act starter."
		c, _ := start(t, &policytest.Fake{Answer: func(policy.Request) policy.Decision {
			return policy.Decision{Result: policy.ResultPending, Reason: reason, ApprovalID: uuid.MustParse(approvalID)}
		}})
		out := call(t, c, metadata(t, nil), callUpdate)
		got := out.GetError().GetReason()
		if code(out) != extmcppb.AuthorizationError_PERMISSION_DENIED || !strings.Contains(got, reason) || !strings.Contains(got, "Approval ID: "+approvalID) {
			t.Errorf("result = %v, want PERMISSION_DENIED with the reason and the approval ID", out)
		}
		var e struct {
			Code    int
			Message string
			Data    map[string]string
		}
		if err := json.Unmarshal(out.GetError().GetMcpError(), &e); err != nil {
			t.Fatalf("mcp_error isn't JSON: %v", err)
		}
		if e.Code != -32001 || e.Message != got || e.Data["code"] != "pending" || e.Data["approval_id"] != approvalID {
			t.Errorf("mcp_error = %+v, want -32001, the reason, and pending with the approval ID", e)
		}
	})

	// AURO-163: a call that names a person says a message is coming, and the
	// approval ID stays last, where the intake agent looks for it.
	t.Run("a pending reply says a message is coming only when a person is named", func(t *testing.T) {
		reason := "Waiting for approval under case-updates-need-approval in the Privacy Act starter."
		c, _ := start(t, &policytest.Fake{Answer: func(policy.Request) policy.Decision {
			return policy.Decision{Result: policy.ResultPending, Reason: reason, ApprovalID: uuid.MustParse(approvalID)}
		}})
		for _, tc := range []struct {
			name string
			md   map[string]any
			want string
		}{
			{"for a person", map[string]any{"auro_obo_issuer": issuer, "auro_obo_subject": "caseworker-17"},
				reason + " Auro Approvals will message you when it's decided. Approval ID: " + approvalID},
			{"for nobody", nil, reason + " Approval ID: " + approvalID},
		} {
			out := call(t, c, metadata(t, tc.md), callUpdate)
			if got := out.GetError().GetReason(); got != tc.want {
				t.Errorf("%s: reason = %q, want %q", tc.name, got, tc.want)
			}
		}
	})

	t.Run("a retry carries its approval token, and it's never returned", func(t *testing.T) {
		for _, res := range []policy.Result{policy.ResultAllow, policy.ResultDeny, policy.ResultPending} {
			f := &policytest.Fake{Answer: func(policy.Request) policy.Decision {
				return policy.Decision{Result: res, Reason: "A reason.", ApprovalID: uuid.MustParse(approvalID)}
			}}
			c, l := start(t, f)
			out := call(t, c, metadata(t, map[string]any{"auro_approval_token": token}), callUpdate)
			if r := f.Requests(); len(r) != 1 || r[0].ApprovalToken != token {
				t.Errorf("%s: Decide's request doesn't hold the token", res)
			}
			b, _ := proto.Marshal(out)
			if bytes.Contains(b, []byte(token)) || strings.Contains(l.String(), token) {
				t.Errorf("%s: the token is in the result or the logs", res)
			}
		}
	})

	t.Run("no header is no token, not a refusal", func(t *testing.T) {
		f := &policytest.Fake{Answer: allowSearch}
		c, _ := start(t, f)
		if out := call(t, c, metadata(t, nil), callSearch); out.GetPass() == nil {
			t.Errorf("result = %v, want pass", out)
		}
	})

	t.Run("arguments never reach the Decider", func(t *testing.T) {
		f := &policytest.Fake{Answer: allowSearch}
		c, l := start(t, f)
		call(t, c, metadata(t, nil), callSearch)
		want := policy.Request{
			EntryPoint: policy.EntryPointGateway, Kind: policy.KindDecision, Identification: policy.IdentificationSigned,
			Actor: agent, Action: policy.ActionCall,
			Resource: &policy.Resource{Type: policy.ResourceTool, Tool: policy.Tool{Connector: "case-system", Name: "search_cases"}},
		}
		if r := f.Requests(); len(r) != 1 || !reflect.DeepEqual(r[0], want) {
			t.Errorf("Requests() = %+v, want only %+v", r, want)
		}
		if strings.Contains(l.String(), "Jordan") {
			t.Errorf("the arguments were logged")
		}
	})

	denied := []struct {
		name     string
		fake     *policytest.Fake
		md       map[string]any
		services []string
	}{
		{"a hidden tool called by name", &policytest.Fake{Answer: allowSearch}, nil, nil},
		{"no actor on a call", &policytest.Fake{Answer: allowSearch}, map[string]any{"auro_issuer": ""}, nil},
		{"Decide fails on a call", &policytest.Fake{Fail: func(policy.Request) error { return errors.New("down") }}, nil, nil},
		{"a half-filled person acted for on a call", &policytest.Fake{Answer: allowSearch}, map[string]any{"auro_obo_issuer": issuer}, nil},
		{"an ambiguous target on a call", &policytest.Fake{Answer: allowSearch}, nil, []string{}},
	}
	for _, tc := range denied {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := start(t, tc.fake)
			params := callSearch
			if tc.name == "a hidden tool called by name" {
				params = callUpdate
			}
			out := call(t, c, metadata(t, tc.md), params, tc.services...)
			if code(out) != extmcppb.AuthorizationError_PERMISSION_DENIED || out.GetError().GetReason() == "" {
				t.Errorf("result = %v, want PERMISSION_DENIED with a reason", out)
			}
			if tc.name != "a hidden tool called by name" && len(tc.fake.Requests()) != 0 {
				t.Errorf("the fake decided a request, want none valid")
			}
		})
	}

	t.Run("no person is two empty strings", func(t *testing.T) {
		f := &policytest.Fake{Answer: allowSearch}
		c, _ := start(t, f)
		if out := call(t, c, metadata(t, nil), callSearch); out.GetPass() == nil {
			t.Errorf("result = %v, want pass", out)
		}
		if r := f.Requests(); len(r) != 1 || r[0].OnBehalfOf != nil {
			t.Errorf("OnBehalfOf = %+v, want nil", r)
		}
	})

	missing := []struct {
		name, key string
		md        map[string]any
	}{
		{"a missing value", "auro_obo_subject", map[string]any{"auro_obo_subject": nil}},
		{"a value that isn't a string", "auro_subject", map[string]any{"auro_subject": 17}},
	}
	for _, tc := range missing {
		t.Run(tc.name, func(t *testing.T) {
			f := &policytest.Fake{Answer: allowSearch}
			c, l := start(t, f)
			if out := call(t, c, metadata(t, tc.md), callSearch); code(out) != extmcppb.AuthorizationError_PERMISSION_DENIED {
				t.Errorf("result = %v, want PERMISSION_DENIED", out)
			}
			if len(f.Requests()) != 0 {
				t.Errorf("Decide was called")
			}
			refusedOnce(t, l, "tools/call", tc.key)
			if strings.Contains(l.String(), "17") {
				t.Errorf("the log holds the value")
			}
		})
	}

	t.Run("a malformed call", func(t *testing.T) {
		c, _ := start(t, &policytest.Fake{Answer: allowSearch})
		for _, params := range []string{`{"arguments":{}}`, `{"name":`, ``} {
			if out := call(t, c, metadata(t, nil), params); code(out) != extmcppb.AuthorizationError_INVALID {
				t.Errorf("%q: result = %v, want INVALID", params, out)
			}
		}
	})

	t.Run("an unexpected method", func(t *testing.T) {
		c, _ := start(t, &policytest.Fake{Answer: allowSearch})
		out, err := c.CheckRequest(t.Context(), &extmcppb.McpRequest{
			ServiceNames: []string{"case-system"}, Method: "resources/read", MetadataContext: metadata(t, nil), McpRequest: []byte(callSearch),
		})
		if err != nil || code(out) != extmcppb.AuthorizationError_INVALID {
			t.Errorf("result = %v, %v, want INVALID", out, err)
		}
	})

	t.Run("the name is read from the exact key", func(t *testing.T) {
		f := &policytest.Fake{Answer: allowSearch}
		c, _ := start(t, f)
		out := call(t, c, metadata(t, nil), `{"name":"update_case","Name":"search_cases"}`)
		if code(out) != extmcppb.AuthorizationError_PERMISSION_DENIED {
			t.Errorf("result = %v, want PERMISSION_DENIED", out)
		}
		if r := f.Requests(); len(r) != 1 || r[0].Resource.Tool.Name != "update_case" {
			t.Errorf("Requests() = %+v, want one, for update_case", r)
		}
	})
}
