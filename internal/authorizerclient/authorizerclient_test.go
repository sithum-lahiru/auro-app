package authorizerclient

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	"github.com/Type-B-Digital/auro/internal/generated/authorizerpb"
	"github.com/Type-B-Digital/auro/internal/policy"
)

// server is an Authorizer on a free port that records each request, then answers.
type server struct {
	authorizerpb.UnimplementedAuthorizerServiceServer
	answer func(context.Context, *authorizerpb.DecideRequest) (*authorizerpb.DecideResponse, error)

	mu       sync.Mutex
	requests []*authorizerpb.DecideRequest
}

func (s *server) Decide(ctx context.Context, req *authorizerpb.DecideRequest) (*authorizerpb.DecideResponse, error) {
	s.mu.Lock()
	s.requests = append(s.requests, proto.Clone(req).(*authorizerpb.DecideRequest))
	s.mu.Unlock()
	return s.answer(ctx, req)
}

func (s *server) received() []*authorizerpb.DecideRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.requests
}

func serve(t *testing.T, answer func(context.Context, *authorizerpb.DecideRequest) (*authorizerpb.DecideResponse, error)) (*server, *Client) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &server{answer: answer}
	g := grpc.NewServer()
	authorizerpb.RegisterAuthorizerServiceServer(g, s)
	go func() { _ = g.Serve(ln) }()
	t.Cleanup(g.Stop)
	return s, dial(t, ln.Addr().String())
}

func dial(t *testing.T, addr string) *Client {
	t.Helper()
	c, err := Dial(addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func allow(context.Context, *authorizerpb.DecideRequest) (*authorizerpb.DecideResponse, error) {
	return &authorizerpb.DecideResponse{DecisionId: uuid.NewString(), Result: authorizerpb.Result_RESULT_ALLOW}, nil
}

// slow allows after a second unless the call ends first, so no deadline fails, not hangs.
func slow(ctx context.Context, req *authorizerpb.DecideRequest) (*authorizerpb.DecideResponse, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(time.Second):
		return allow(ctx, req)
	}
}

// observation is a Connect request with every field an observation can carry.
func observation() policy.Request {
	return policy.Request{
		EntryPoint: policy.EntryPointConnect, Kind: policy.KindObservation, Identification: policy.IdentificationObserved,
		Actor:         policy.Principal{Type: policy.PrincipalVendorAgent, Issuer: "urn:auro:microsoft:copilot", Subject: "microsoft-365-copilot"},
		OnBehalfOf:    &policy.Principal{Type: policy.PrincipalPerson, Issuer: "https://login.example/northwind/v2.0", Subject: "nw-oid-maya"},
		Action:        policy.ActionRead,
		Resource:      &policy.Resource{Type: policy.ResourceDataSource, Key: "applicant-files"},
		Labels:        []policy.Label{{Vendor: "microsoft", Account: "northwind-tenant", ID: "nw-label-pi"}},
		Refs:          map[string]string{"thread": "nw-thread-1", "message": "nw-msg-1", "app_class": "word"},
		Findings:      map[string]any{"provisional": true, "items": 2, "fields": []string{"a", "b"}},
		InteractionID: uuid.MustParse("019a6f00-0000-7000-8000-000000000001"),
		SupersedesID:  uuid.MustParse("019a6f00-0000-7000-8000-000000000002"),
	}
}

func TestTheRequestCrossesWhole(t *testing.T) {
	t.Run("an observation", func(t *testing.T) {
		s, c := serve(t, allow)
		if _, err := c.Decide(t.Context(), observation()); err != nil {
			t.Fatal(err)
		}
		got := s.received()[0]
		want := &authorizerpb.DecideRequest{
			EntryPoint: authorizerpb.EntryPoint_ENTRY_POINT_CONNECT, Kind: authorizerpb.Kind_KIND_OBSERVATION,
			Identification: authorizerpb.Identification_IDENTIFICATION_OBSERVED,
			Actor:          &authorizerpb.Principal{Type: authorizerpb.PrincipalType_PRINCIPAL_TYPE_VENDOR_AGENT, Issuer: "urn:auro:microsoft:copilot", Subject: "microsoft-365-copilot"},
			OnBehalfOf:     &authorizerpb.Principal{Type: authorizerpb.PrincipalType_PRINCIPAL_TYPE_PERSON, Issuer: "https://login.example/northwind/v2.0", Subject: "nw-oid-maya"},
			Action:         authorizerpb.Action_ACTION_READ,
			Resource:       &authorizerpb.Resource{Type: authorizerpb.ResourceType_RESOURCE_TYPE_DATA_SOURCE, Ref: &authorizerpb.Resource_Key{Key: "applicant-files"}},
			Labels:         []*authorizerpb.Label{{Vendor: "microsoft", Account: "northwind-tenant", Id: "nw-label-pi"}},
			Refs:           map[string]string{"thread": "nw-thread-1", "message": "nw-msg-1", "app_class": "word"},
			InteractionId:  "019a6f00-0000-7000-8000-000000000001",
			SupersedesId:   "019a6f00-0000-7000-8000-000000000002",
		}
		findings := got.GetFindings()
		got.Findings = nil
		if !proto.Equal(got, want) {
			t.Errorf("the Authorizer received a different request; compare field by field") // never print one
		}
		// Through encoding/json, because protojson varies its spacing on purpose.
		if j, _ := json.Marshal(findings.AsMap()); string(j) != `{"fields":["a","b"],"items":2,"provisional":true}` {
			t.Errorf("findings arrived as %s", j)
		}
	})

	t.Run("a hook decision", func(t *testing.T) {
		s, c := serve(t, allow)
		r := policy.Request{
			EntryPoint: policy.EntryPointHook, Kind: policy.KindDecision, Identification: policy.IdentificationAsserted,
			Actor:       policy.Principal{Type: policy.PrincipalPerson, Issuer: "https://login.example/northwind/v2.0", Subject: "nw-oid-maya"},
			Action:      policy.ActionCall,
			Resource:    &policy.Resource{Type: policy.ResourceTool, Tool: policy.Tool{Connector: "northwind-files", Name: "search"}},
			DataClasses: []policy.DataClass{policy.DataClassPII, policy.DataClassPublic},
			Purpose:     "tenancy_management", TraceID: "nw-trace",
		}
		if _, err := c.Decide(t.Context(), r); err != nil {
			t.Fatal(err)
		}
		want := &authorizerpb.DecideRequest{
			EntryPoint: authorizerpb.EntryPoint_ENTRY_POINT_HOOK, Kind: authorizerpb.Kind_KIND_DECISION,
			Identification: authorizerpb.Identification_IDENTIFICATION_ASSERTED,
			Actor:          &authorizerpb.Principal{Type: authorizerpb.PrincipalType_PRINCIPAL_TYPE_PERSON, Issuer: "https://login.example/northwind/v2.0", Subject: "nw-oid-maya"},
			Action:         authorizerpb.Action_ACTION_CALL,
			Resource:       &authorizerpb.Resource{Type: authorizerpb.ResourceType_RESOURCE_TYPE_TOOL, Ref: &authorizerpb.Resource_Tool{Tool: &authorizerpb.Tool{Connector: "northwind-files", Name: "search"}}},
			DataClasses:    []authorizerpb.DataClass{authorizerpb.DataClass_DATA_CLASS_PII, authorizerpb.DataClass_DATA_CLASS_PUBLIC},
			Purpose:        "tenancy_management", TraceId: "nw-trace",
		}
		if !proto.Equal(s.received()[0], want) {
			t.Errorf("the Authorizer received a different request; compare field by field") // never print one
		}
	})
}

func TestTheAnswerComesBackWhole(t *testing.T) {
	id, approval, apply := uuid.New(), uuid.New(), uuid.New()
	_, c := serve(t, func(context.Context, *authorizerpb.DecideRequest) (*authorizerpb.DecideResponse, error) {
		return &authorizerpb.DecideResponse{
			DecisionId: id.String(), Result: authorizerpb.Result_RESULT_PENDING,
			Reason: "Needs an approval.", ReasonCode: policy.ReasonApprovalRequired,
			Winning:    &authorizerpb.Match{Rule: "nw-approve", Policy: "northwind", Effect: authorizerpb.Effect_EFFECT_REQUIRE_APPROVAL, OnBehalfOf: true},
			Matched:    []*authorizerpb.Match{{Rule: "nw-permit", Policy: "northwind", Effect: authorizerpb.Effect_EFFECT_ALLOW}},
			ApprovalId: approval.String(), RoutedTo: "model-y", ApplyId: apply.String(),
		}, nil
	})
	d, err := c.Decide(t.Context(), observation())
	if err != nil {
		t.Fatal(err)
	}
	want := policy.Decision{
		ID: id, Result: policy.ResultPending, Reason: "Needs an approval.", ReasonCode: policy.ReasonApprovalRequired,
		Winning:    policy.Match{Rule: "nw-approve", Policy: "northwind", Effect: policy.EffectRequireApproval, OnBehalfOf: true},
		Matched:    []policy.Match{{Rule: "nw-permit", Policy: "northwind", Effect: policy.EffectAllow}},
		ApprovalID: approval, RoutedTo: "model-y", ApplyID: apply,
	}
	if !reflect.DeepEqual(d, want) {
		t.Errorf("Decide returned %+v, want %+v", d, want)
	}
}

// UNSPECIFIED, and a number from a newer contract, read as "", never an allow.
func TestAnUnknownResultOrEffectIsEmpty(t *testing.T) {
	for _, n := range []int32{0, 99} {
		_, c := serve(t, func(context.Context, *authorizerpb.DecideRequest) (*authorizerpb.DecideResponse, error) {
			return &authorizerpb.DecideResponse{
				DecisionId: uuid.NewString(), Result: authorizerpb.Result(n),
				Winning: &authorizerpb.Match{Rule: "nw-rule", Effect: authorizerpb.Effect(n)},
			}, nil
		})
		d, err := c.Decide(t.Context(), observation())
		if err != nil || d.Result != "" || d.Winning.Effect != "" {
			t.Errorf("for %d Decide returned %q %q, %v, want both empty", n, d.Result, d.Winning.Effect, err)
		}
	}
}

// An OK answer the client can't read is ErrBadAnswer, which a caller doesn't retry.
func TestAnAnswerThatCantBeReadIsABadAnswer(t *testing.T) {
	for name, resp := range map[string]*authorizerpb.DecideResponse{
		"no decision_id":    {Result: authorizerpb.Result_RESULT_ALLOW},
		"a bad decision_id": {DecisionId: "nw-not-a-uuid", Result: authorizerpb.Result_RESULT_ALLOW},
		"a bad approval_id": {DecisionId: uuid.NewString(), Result: authorizerpb.Result_RESULT_PENDING, ApprovalId: "nw-not-a-uuid"},
		"a bad apply_id":    {DecisionId: uuid.NewString(), Result: authorizerpb.Result_RESULT_ALLOW, ApplyId: "nw-not-a-uuid"},
		"the nil UUID":      {DecisionId: uuid.Nil.String(), Result: authorizerpb.Result_RESULT_ALLOW},
	} {
		t.Run(name, func(t *testing.T) {
			_, c := serve(t, func(context.Context, *authorizerpb.DecideRequest) (*authorizerpb.DecideResponse, error) {
				return resp, nil
			})
			d, err := c.Decide(t.Context(), observation())
			if !errors.Is(err, ErrBadAnswer) || errors.Is(err, ErrUnavailable) || d.Result != policy.ResultDeny || d.ID != uuid.Nil {
				t.Errorf("Decide returned %q %v, %v, want a deny with no id and ErrBadAnswer", d.Result, d.ID, err)
			}
		})
	}
}

// INVALID_ARGUMENT is a contract mismatch: policy.ErrInvalid is only this side's refusal.
func TestCodesSortIntoUnavailableOrNeither(t *testing.T) {
	const secret = "nw-message-from-the-authorizer"
	for code, want := range map[codes.Code]error{
		codes.Unavailable:        ErrUnavailable,
		codes.DeadlineExceeded:   ErrUnavailable,
		codes.ResourceExhausted:  ErrUnavailable,
		codes.InvalidArgument:    nil,
		codes.Internal:           nil,
		codes.FailedPrecondition: nil,
		codes.Unimplemented:      nil,
	} {
		t.Run(code.String(), func(t *testing.T) {
			_, c := serve(t, func(context.Context, *authorizerpb.DecideRequest) (*authorizerpb.DecideResponse, error) {
				return nil, status.Error(code, secret)
			})
			d, err := c.Decide(t.Context(), observation())
			switch {
			case err == nil:
				t.Fatal("Decide returned no error")
			case want != nil && !errors.Is(err, want):
				t.Errorf("the error is %v, want it to wrap %v", err, want)
			case want == nil && (errors.Is(err, ErrUnavailable) || errors.Is(err, policy.ErrInvalid)):
				t.Errorf("the error is %v, want it to wrap neither", err)
			}
			if !strings.Contains(err.Error(), code.String()) || strings.Contains(err.Error(), secret) {
				t.Errorf("the error is %q, want the code and not the Authorizer's message", err)
			}
			if d.Result != policy.ResultDeny || d.ReasonCode != policy.ReasonUnavailable || d.ID != uuid.Nil {
				t.Errorf("the decision is %q %q %v, want a deny with unavailable and no id", d.Result, d.ReasonCode, d.ID)
			}
		})
	}
}

// A caller that gives up is told so, not that the Authorizer is unavailable.
func TestACallerThatGivesUpGetsItsOwnError(t *testing.T) {
	asked := make(chan struct{})
	_, c := serve(t, func(ctx context.Context, req *authorizerpb.DecideRequest) (*authorizerpb.DecideResponse, error) {
		close(asked)
		return slow(ctx, req)
	})
	ctx, cancel := context.WithCancel(t.Context())
	go func() {
		select {
		case <-asked:
		case <-ctx.Done():
		}
		cancel()
	}()
	d, err := c.Decide(ctx, observation())
	if !errors.Is(err, context.Canceled) || errors.Is(err, ErrUnavailable) || d.Result != policy.ResultDeny {
		t.Errorf("Decide returned %q, %v, want a deny and context.Canceled", d.Result, err)
	}
}

// A slow Authorizer is unavailable, whichever deadline passes first.
func TestASlowAuthorizerIsUnavailable(t *testing.T) {
	for _, callers := range []bool{false, true} {
		_, c := serve(t, slow)
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		if !callers {
			ctx, c.deadline = t.Context(), 100*time.Millisecond
		}
		start := time.Now()
		_, err := c.Decide(ctx, observation())
		cancel()
		if took := time.Since(start); !errors.Is(err, ErrUnavailable) || took > time.Second {
			t.Errorf("with the caller's deadline %t: %v after %s, want ErrUnavailable at the deadline", callers, err, took)
		}
	}
	if Deadline != 2*time.Second {
		t.Errorf("Deadline is %s, want design.md's 2 s", Deadline)
	}
}

func TestAnAuthorizerNobodyRunsIsUnavailable(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	if _, err := dial(t, addr).Decide(t.Context(), observation()); !errors.Is(err, ErrUnavailable) {
		t.Errorf("the error is %v, want ErrUnavailable", err)
	}
}

// A request this side refuses, a gateway one with its token included, is never sent.
func TestARefusedRequestIsNeverSent(t *testing.T) {
	invalid := observation()
	invalid.OnBehalfOf.Type = policy.PrincipalApp
	gateway := policy.Request{
		EntryPoint: policy.EntryPointGateway, Kind: policy.KindDecision, Identification: policy.IdentificationSigned,
		Actor:         policy.Principal{Type: policy.PrincipalPerson, Issuer: "https://login.example/northwind/v2.0", Subject: "nw-oid-maya", HasGroupClaims: true},
		Action:        policy.ActionCall,
		Resource:      &policy.Resource{Type: policy.ResourceTool, Tool: policy.Tool{Connector: "northwind-files", Name: "search"}},
		ApprovalToken: "nw-approval-token",
	}
	for name, r := range map[string]policy.Request{"one Validate refuses": invalid, "a gateway request": gateway} {
		t.Run(name, func(t *testing.T) {
			s, c := serve(t, allow)
			d, err := c.Decide(t.Context(), r)
			if !errors.Is(err, policy.ErrInvalid) || d.Result != policy.ResultDeny || d.ReasonCode != policy.ReasonInvalidRequest {
				t.Errorf("Decide returned %q %q, %v, want a deny with invalid_request and ErrInvalid", d.Result, d.ReasonCode, err)
			}
			if n := len(s.received()); n != 0 {
				t.Errorf("the Authorizer received %d requests, want none", n)
			}
		})
	}
}
