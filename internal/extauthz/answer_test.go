package extauthz_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	authv3 "github.com/envoyproxy/go-control-plane/envoy/service/auth/v3"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/encoding/prototext"

	"github.com/Type-B-Digital/auro/internal/policy"
	"github.com/Type-B-Digital/auro/internal/policy/policytest"
)

// refusal is what the client of a blocked call gets: its headers, and the
// body's error.
type refusal struct {
	headers map[string]string
	err     map[string]any
}

func refused(t *testing.T, got *authv3.CheckResponse) refusal {
	t.Helper()
	if !isBlocked(got) {
		t.Fatalf("got %v, want a 403", got)
	}
	r := refusal{headers: map[string]string{}}
	for _, h := range got.GetDeniedResponse().GetHeaders() {
		r.headers[h.GetHeader().GetKey()] = h.GetHeader().GetValue()
	}
	var body struct {
		Error map[string]any `json:"error"`
	}
	if err := json.Unmarshal([]byte(got.GetDeniedResponse().GetBody()), &body); err != nil || body.Error == nil {
		t.Fatalf("the body %q isn't an OpenAI-style error: %v", got.GetDeniedResponse().GetBody(), err)
	}
	r.err = body.Error
	return r
}

// want fails unless every key in want has its value, and every other key the
// test names in none is absent.
func want[V comparable](t *testing.T, what string, got map[string]V, want map[string]V, none ...string) {
	t.Helper()
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s %s is %v, want %v", what, k, got[k], v)
		}
	}
	for _, k := range none {
		if _, ok := got[k]; ok {
			t.Errorf("%s has %s %v, want none", what, k, got[k])
		}
	}
}

func TestTheAnswers(t *testing.T) {
	var answer policy.Decision
	var fail error
	fake := &policytest.Fake{
		Answer: func(policy.Request) policy.Decision { return answer },
		Fail:   func(policy.Request) error { return fail },
	}
	c, _ := serve(t, fake)
	headersRemoved := []string{"x-auro-data-classes", "x-auro-purpose", "x-auro-approval-token"}
	// route also checks the metadata names the allow's decision, which the
	// gateway's report carries back (AURO-336).
	route := func(t *testing.T, got *authv3.CheckResponse) string {
		t.Helper()
		if got.GetStatus().GetCode() != int32(codes.OK) || got.GetDeniedResponse() != nil {
			t.Fatalf("got %v, want the call allowed", got)
		}
		if removed := got.GetOkResponse().GetHeadersToRemove(); !reflect.DeepEqual(removed, headersRemoved) {
			t.Errorf("headers_to_remove is %v, want %v", removed, headersRemoved)
		}
		fields := got.GetDynamicMetadata().GetFields()
		if n := len(fields); n != 2 {
			t.Errorf("the dynamic metadata has %d fields, want only route and decision_id", n)
		}
		if id := fields["decision_id"].GetStringValue(); id != answer.ID.String() {
			t.Errorf("decision_id is %q, want the decision's, %s", id, answer.ID)
		}
		return fields["route"].GetStringValue()
	}

	t.Run("an allowed call", func(t *testing.T) {
		answer = policy.Decision{ID: uuid.Must(uuid.NewV7()), Result: policy.ResultAllow}
		if got := route(t, check(t, c, call(t, chat, nil, values()))); got != "model-x" {
			t.Errorf("route is %q, want model-x", got)
		}
	})

	t.Run("a routed call", func(t *testing.T) {
		answer = policy.Decision{ID: uuid.Must(uuid.NewV7()), Result: policy.ResultAllow, RoutedTo: "model-y"}
		if got := route(t, check(t, c, call(t, chat, nil, values()))); got != "model-y" {
			t.Errorf("route is %q, want model-y", got)
		}
	})

	t.Run("an approval token", func(t *testing.T) {
		answer = policy.Decision{ID: uuid.Must(uuid.NewV7()), Result: policy.ResultAllow}
		got := check(t, c, call(t, chat, map[string]string{"x-auro-approval-token": "tok-0001"}, values()))
		route(t, got)
		if strings.Contains(prototext.Format(got), "tok-0001") {
			t.Error("the response holds the token")
		}
	})

	t.Run("a denied call", func(t *testing.T) {
		id := uuid.Must(uuid.NewV7())
		answer = policy.Decision{ID: id, Result: policy.ResultDeny, ReasonCode: policy.ReasonForbidden,
			Reason: "Blocked by model-approval in Approved models: a model takes traffic only while it is approved."}
		r := refused(t, check(t, c, call(t, chat, nil, values())))
		want(t, "the header", r.headers, map[string]string{
			"content-type": "application/json", "x-auro-decision": "deny", "x-auro-reason-code": "forbidden",
		}, "x-auro-approval-id")
		want(t, "error", r.err, map[string]any{
			"message": answer.Reason, "type": "auro_denied", "code": "forbidden", "decision_id": id.String(),
		}, "approval_id")
	})

	t.Run("a pending call", func(t *testing.T) {
		id, approval := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
		answer = policy.Decision{ID: id, Result: policy.ResultPending, ReasonCode: policy.ReasonApprovalRequired,
			Reason: "Waiting for approval under case-writes-need-approval.", ApprovalID: approval}
		r := refused(t, check(t, c, call(t, chat, nil, values())))
		want(t, "the header", r.headers, map[string]string{
			"x-auro-decision": "pending", "x-auro-reason-code": "approval_required", "x-auro-approval-id": approval.String(),
		})
		want(t, "error", r.err, map[string]any{
			"type": "auro_pending", "code": "approval_required", "decision_id": id.String(), "approval_id": approval.String(),
		})
	})

	t.Run("an answer that isn't allow", func(t *testing.T) {
		answer = policy.Decision{Result: "maybe"}
		r := refused(t, check(t, c, call(t, chat, nil, values())))
		want(t, "the header", r.headers, map[string]string{"x-auro-decision": "deny"})
		want(t, "error", r.err, map[string]any{"type": "auro_denied"})
	})

	// Nothing was decided in these, so none names a decision.
	notDecided := func(t *testing.T, in *authv3.CheckRequest, code, message string) {
		t.Helper()
		r := refused(t, check(t, c, in))
		want(t, "the header", r.headers, map[string]string{"x-auro-decision": "deny", "x-auro-reason-code": code}, "x-auro-approval-id")
		want(t, "error", r.err, map[string]any{"type": "auro_unavailable", "code": code}, "decision_id", "approval_id")
		if m, _ := r.err["message"].(string); !strings.Contains(m, message) {
			t.Errorf("the message is %q, want one holding %q", m, message)
		}
		for _, value := range []string{issuer, "agent-subject-0004", person, canary} {
			if strings.Contains(m(r), value) {
				t.Errorf("the body holds %s", value)
			}
		}
	}

	t.Run("it can't decide", func(t *testing.T) {
		answer, fail = policy.Decision{Result: policy.ResultAllow}, errors.New("the database lost agent-subject-0004")
		defer func() { fail = nil }()
		notDecided(t, call(t, chat, nil, values()), "unavailable", "Auro can't decide right now, so the call is blocked.")
	})

	t.Run("half a person", func(t *testing.T) {
		ids := values()
		ids["auro_obo_subject"] = person
		notDecided(t, call(t, chat, nil, ids), "invalid_request", "on_behalf_of")
	})

	t.Run("a value the gateway dropped", func(t *testing.T) {
		notDecided(t, call(t, chat, nil, nil), "invalid_request", "identity value auro_issuer is missing")
	})

	t.Run("no model", func(t *testing.T) {
		notDecided(t, call(t, "model=model-x", nil, values()), "invalid_request", "resource")
	})
}

// m is a refusal's body as text.
func m(r refusal) string {
	b, _ := json.Marshal(r.err)
	return string(b)
}
