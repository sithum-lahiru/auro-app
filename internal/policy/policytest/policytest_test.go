package policytest_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/policy"
	"github.com/Type-B-Digital/auro/internal/policy/policytest"
)

// gatewayRequest is the spec's gateway request.
func gatewayRequest() policy.Request {
	return policy.Request{
		EntryPoint:     policy.EntryPointGateway,
		Kind:           policy.KindDecision,
		Identification: policy.IdentificationSigned,
		Actor: policy.Principal{
			Type: policy.PrincipalAgent, Issuer: "http://127.0.0.1:8081/realms/auro", Subject: "b0000000-0000-4000-8000-000000000004",
		},
		Action:      policy.ActionInvoke,
		Resource:    &policy.Resource{Type: policy.ResourceModel, Key: "model-x"},
		DataClasses: []policy.DataClass{policy.DataClassPII},
	}
}

func TestFake(t *testing.T) {
	ctx := context.Background()

	t.Run("an invalid request", func(t *testing.T) {
		var f policytest.Fake
		r := gatewayRequest()
		r.Resource = nil
		d, err := f.Decide(ctx, r)
		if !errors.Is(err, policy.ErrInvalid) {
			t.Errorf("err = %v, want one wrapping ErrInvalid", err)
		}
		if d.Result != policy.ResultDeny || d.ReasonCode != policy.ReasonInvalidRequest || d.ID != uuid.Nil {
			t.Errorf("decision = %s %s id %s, want deny invalid_request with a zero id", d.Result, d.ReasonCode, d.ID)
		}
		if got := f.Requests(); len(got) != 0 {
			t.Errorf("Requests() holds %d, want none", len(got))
		}
	})

	t.Run("no answer", func(t *testing.T) {
		var f policytest.Fake
		d, err := f.Decide(ctx, gatewayRequest())
		if err != nil {
			t.Fatalf("err = %v, want nil", err)
		}
		if d.Result != policy.ResultDeny || d.ReasonCode != policy.ReasonNoPermit || d.ID == uuid.Nil {
			t.Errorf("decision = %s %s id %s, want deny no_permit with an id", d.Result, d.ReasonCode, d.ID)
		}
		got := f.Requests()
		if len(got) != 1 || got[0].Resource.Key != "model-x" {
			t.Errorf("Requests() = %v, want the gateway request", got)
		}
	})

	t.Run("an answer", func(t *testing.T) {
		f := policytest.Fake{Answer: func(policy.Request) policy.Decision {
			return policy.Decision{Result: policy.ResultAllow, ReasonCode: policy.ReasonAllowed}
		}}
		d, err := f.Decide(ctx, gatewayRequest())
		if err != nil {
			t.Fatalf("err = %v, want nil", err)
		}
		if d.Result != policy.ResultAllow || d.ReasonCode != policy.ReasonAllowed || d.ID == uuid.Nil {
			t.Errorf("decision = %s %s id %s, want allow allowed with an id", d.Result, d.ReasonCode, d.ID)
		}
	})

	t.Run("an answer's own id is kept", func(t *testing.T) {
		id := uuid.MustParse("e0000000-0000-4000-8000-000000000001")
		f := policytest.Fake{Answer: func(policy.Request) policy.Decision {
			return policy.Decision{ID: id, Result: policy.ResultPending, ReasonCode: policy.ReasonApprovalRequired}
		}}
		if d, _ := f.Decide(ctx, gatewayRequest()); d.ID != id {
			t.Errorf("ID = %s, want the answer's %s", d.ID, id)
		}
	})

	t.Run("a cancelled context", func(t *testing.T) {
		cancelled, cancel := context.WithCancel(ctx)
		cancel()
		f := policytest.Fake{Answer: func(policy.Request) policy.Decision {
			return policy.Decision{Result: policy.ResultAllow, ReasonCode: policy.ReasonAllowed}
		}}
		d, err := f.Decide(cancelled, gatewayRequest())
		if !errors.Is(err, context.Canceled) {
			t.Errorf("err = %v, want context.Canceled", err)
		}
		if d.Result != policy.ResultDeny || d.ReasonCode != policy.ReasonUnavailable {
			t.Errorf("decision = %s %s, want deny unavailable", d.Result, d.ReasonCode)
		}
		if got := f.Requests(); len(got) != 0 {
			t.Errorf("Requests() holds %d, want none", len(got))
		}
	})

	t.Run("an Authorizer that can't answer", func(t *testing.T) {
		down := errors.New("the snapshot is over 24 hours old")
		called := false
		f := policytest.Fake{
			Fail: func(policy.Request) error { return down },
			Answer: func(policy.Request) policy.Decision {
				called = true
				return policy.Decision{Result: policy.ResultAllow, ReasonCode: policy.ReasonAllowed}
			},
		}
		d, err := f.Decide(ctx, gatewayRequest())
		if !errors.Is(err, down) {
			t.Errorf("err = %v, want Fail's", err)
		}
		if d.Result != policy.ResultDeny || d.ReasonCode != policy.ReasonUnavailable || d.ID != uuid.Nil {
			t.Errorf("decision = %s %s id %s, want deny unavailable with a zero id", d.Result, d.ReasonCode, d.ID)
		}
		if called || len(f.Requests()) != 0 {
			t.Errorf("Answer called %t, %d requests recorded, want neither", called, len(f.Requests()))
		}
	})

	t.Run("a Fail that wraps ErrInvalid", func(t *testing.T) {
		f := policytest.Fake{Fail: func(policy.Request) error { return fmt.Errorf("server-side check: %w", policy.ErrInvalid) }}
		if d, _ := f.Decide(ctx, gatewayRequest()); d.ReasonCode != policy.ReasonInvalidRequest {
			t.Errorf("reason code = %s, want invalid_request", d.ReasonCode)
		}
	})

	t.Run("a preview", func(t *testing.T) {
		f := policytest.Fake{Answer: func(policy.Request) policy.Decision {
			return policy.Decision{
				ID:         uuid.MustParse("e0000000-0000-4000-8000-000000000001"),
				Result:     policy.ResultPending,
				ReasonCode: policy.ReasonApprovalRequired,
				ApprovalID: uuid.MustParse("e0000000-0000-4000-8000-000000000002"),
			}
		}}
		d, err := f.Preview(ctx, gatewayRequest())
		if err != nil {
			t.Fatalf("err = %v, want nil", err)
		}
		if d.Result != policy.ResultPending || d.ReasonCode != policy.ReasonApprovalRequired {
			t.Errorf("decision = %s %s, want pending approval_required", d.Result, d.ReasonCode)
		}
		if d.ID != uuid.Nil || d.ApprovalID != uuid.Nil {
			t.Errorf("id %s, approval id %s, want both zero, because nothing was decided", d.ID, d.ApprovalID)
		}
		if got := f.Previews(); len(got) != 1 || got[0].Resource.Key != "model-x" {
			t.Errorf("Previews() = %v, want the gateway request", got)
		}
		if got := f.Requests(); len(got) != 0 {
			t.Errorf("Requests() holds %d, want none", len(got))
		}
	})

	t.Run("a preview the contract refuses", func(t *testing.T) {
		withToken := gatewayRequest()
		withToken.ApprovalToken = "tok-0001"
		hook := gatewayRequest()
		hook.EntryPoint, hook.Identification = policy.EntryPointHook, policy.IdentificationAsserted
		f := policytest.Fake{Answer: func(policy.Request) policy.Decision {
			return policy.Decision{Result: policy.ResultAllow, ReasonCode: policy.ReasonAllowed}
		}}
		for name, r := range map[string]policy.Request{"with a token": withToken, "from the hook": hook} {
			d, err := f.Preview(ctx, r)
			if !errors.Is(err, policy.ErrInvalid) {
				t.Errorf("%s: err = %v, want one wrapping ErrInvalid", name, err)
			}
			if d.Result != policy.ResultDeny || d.ReasonCode != policy.ReasonInvalidRequest {
				t.Errorf("%s: decision = %s %s, want deny invalid_request", name, d.Result, d.ReasonCode)
			}
		}
		if got := f.Previews(); len(got) != 0 {
			t.Errorf("Previews() holds %d, want none", len(got))
		}
	})

	t.Run("a failure", func(t *testing.T) {
		down := errors.New("evaluation timed out")
		f := policytest.Fake{
			Answer: func(policy.Request) policy.Decision {
				return policy.Decision{Result: policy.ResultAllow, ReasonCode: policy.ReasonAllowed}
			},
			Fail: func(r policy.Request) error {
				if r.Resource.Tool.Name == "update_case" {
					return down
				}
				return nil
			},
		}
		call := func(tool string) policy.Request {
			r := gatewayRequest()
			r.Action = policy.ActionCall
			r.Resource = &policy.Resource{Type: policy.ResourceTool, Tool: policy.Tool{Connector: "case-system", Name: tool}}
			return r
		}

		update, err := f.Preview(ctx, call("update_case"))
		if !errors.Is(err, down) || update.Result != policy.ResultDeny || update.ReasonCode != policy.ReasonUnavailable {
			t.Errorf("preview of update_case = %s %s, %v, want deny unavailable with Fail's error", update.Result, update.ReasonCode, err)
		}
		search, err := f.Preview(ctx, call("search_cases"))
		if err != nil || search.Result != policy.ResultAllow {
			t.Errorf("preview of search_cases = %s, %v, want allow", search.Result, err)
		}
		decided, err := f.Decide(ctx, call("update_case"))
		if !errors.Is(err, down) || decided.Result != policy.ResultDeny || decided.ReasonCode != policy.ReasonUnavailable {
			t.Errorf("call to update_case = %s %s, %v, want deny unavailable with Fail's error", decided.Result, decided.ReasonCode, err)
		}

		previews := f.Previews()
		if len(previews) != 1 || previews[0].Resource.Tool.Name != "search_cases" {
			t.Errorf("Previews() = %v, want only search_cases", previews)
		}
		if got := f.Requests(); len(got) != 0 {
			t.Errorf("Requests() holds %d, want none", len(got))
		}
	})

	t.Run("a request changed after Decide", func(t *testing.T) {
		var f policytest.Fake
		r := gatewayRequest()
		r.Refs = map[string]string{"correlation_id": "correlation-0001"}
		if _, err := f.Decide(ctx, r); err != nil {
			t.Fatal(err)
		}
		r.Resource.Key, r.DataClasses[0], r.Refs["correlation_id"] = "model-y", policy.DataClassInternal, "changed"
		got := f.Requests()[0]
		if got.Resource.Key != "model-x" || got.DataClasses[0] != policy.DataClassPII || got.Refs["correlation_id"] != "correlation-0001" {
			t.Errorf("Requests() shows %s %v %v, want what was sent", got.Resource.Key, got.DataClasses, got.Refs)
		}
		f.Requests()[0].Resource.Key = "model-z"
		if again := f.Requests()[0].Resource.Key; again != "model-x" {
			t.Errorf("changing Requests()'s result changed the record to %s", again)
		}
	})

	t.Run("concurrent use", func(t *testing.T) {
		var f policytest.Fake
		var wg sync.WaitGroup
		for range 50 {
			wg.Go(func() { _, _ = f.Decide(ctx, gatewayRequest()) })
			wg.Go(func() { _, _ = f.Preview(ctx, gatewayRequest()) })
		}
		wg.Wait()
		if got, previews := len(f.Requests()), len(f.Previews()); got != 50 || previews != 50 {
			t.Errorf("Requests() holds %d and Previews() %d, want 50 each", got, previews)
		}
	})
}
