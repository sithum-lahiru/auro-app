package extauthz_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	authv3 "github.com/envoyproxy/go-control-plane/envoy/service/auth/v3"
	typev3 "github.com/envoyproxy/go-control-plane/envoy/type/v3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/Type-B-Digital/auro/internal/extauthz"
	"github.com/Type-B-Digital/auro/internal/policy"
	"github.com/Type-B-Digital/auro/internal/policy/policytest"
)

const (
	issuer = "http://127.0.0.1:8081/realms/auro"
	person = "a0000000-0000-4000-8000-000000000002"
	canary = "canary-7f3a"
)

// output is slog's default logger's output for one test, written from the
// server's goroutines.
type output struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (o *output) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.b.Write(p)
}

func (o *output) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.b.String()
}

// decider stands in for Decide where policytest.Fake can't: it is handed the
// context.
type decider func(context.Context, policy.Request) (policy.Decision, error)

func (d decider) Decide(ctx context.Context, r policy.Request) (policy.Decision, error) {
	return d(ctx, r)
}

// serve runs the check in memory, and sends slog's default logger to log for
// the test's length.
func serve(t *testing.T, d extauthz.Decider) (authv3.AuthorizationClient, *output) {
	t.Helper()
	log, before := &output{}, slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(log, nil)))
	t.Cleanup(func() { slog.SetDefault(before) })

	lis := bufconn.Listen(1 << 20)
	s := grpc.NewServer()
	extauthz.Register(s, d)
	go func() { _ = s.Serve(lis) }()
	t.Cleanup(s.Stop)
	conn, err := grpc.NewClient("passthrough:///bufconn", grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return authv3.NewAuthorizationClient(conn), log
}

// values are the four identity values of an agent acting alone.
func values() map[string]any {
	return map[string]any{"auro_issuer": issuer, "auro_subject": "agent-subject-0004", "auro_obo_issuer": "", "auro_obo_subject": ""}
}

// call is a model call as agentgateway v1.7.0 sends it: the body as a string,
// and the identity values under filter_metadata["auro"], or no "auro" entry
// when ids is nil.
func call(t *testing.T, body string, headers map[string]string, ids map[string]any) *authv3.CheckRequest {
	t.Helper()
	all := map[string]string{":method": "POST", "content-type": "application/json"}
	for k, v := range headers {
		all[k] = v
	}
	in := &authv3.CheckRequest{Attributes: &authv3.AttributeContext{
		Request: &authv3.AttributeContext_Request{Http: &authv3.AttributeContext_HttpRequest{
			Method: "POST", Path: "/v1/chat/completions", Headers: all, Body: body, Size: int64(len(body)),
		}},
		MetadataContext: &corev3.Metadata{FilterMetadata: map[string]*structpb.Struct{}},
	}}
	if ids != nil {
		st, err := structpb.NewStruct(ids)
		if err != nil {
			t.Fatal(err)
		}
		in.Attributes.MetadataContext.FilterMetadata["auro"] = st
	}
	return in
}

const chat = `{"model": "model-x", "messages": [{"role": "user", "content": "` + canary + `"}]}`

// isBlocked is whether the response blocks the call with HTTP 403.
func isBlocked(r *authv3.CheckResponse) bool {
	return r.GetStatus().GetCode() == int32(codes.PermissionDenied) &&
		r.GetDeniedResponse().GetStatus().GetCode() == typev3.StatusCode_Forbidden
}

func check(t *testing.T, c authv3.AuthorizationClient, in *authv3.CheckRequest) *authv3.CheckResponse {
	t.Helper()
	got, err := c.Check(t.Context(), in)
	if err != nil {
		t.Fatalf("Check returned %v, want an answer and no gRPC error", err)
	}
	return got
}

func TestWhatDecideIsAsked(t *testing.T) {
	allow := func(policy.Request) policy.Decision { return policy.Decision{Result: policy.ResultAllow} }
	fake := &policytest.Fake{Answer: allow}
	c, log := serve(t, fake)
	asked := func(t *testing.T, in *authv3.CheckRequest) policy.Request {
		t.Helper()
		before := len(fake.Requests())
		if got := check(t, c, in); got.GetStatus().GetCode() != int32(codes.OK) {
			t.Fatalf("got %v, want the call allowed", got)
		}
		requests := fake.Requests()
		if len(requests) != before+1 {
			t.Fatalf("Decide was asked %d times, want once", len(requests)-before)
		}
		return requests[len(requests)-1]
	}

	t.Run("an allowed call", func(t *testing.T) {
		want := policy.Request{
			EntryPoint: policy.EntryPointGateway, Kind: policy.KindDecision, Identification: policy.IdentificationSigned,
			Actor:  policy.Principal{Type: policy.PrincipalAgent, Issuer: issuer, Subject: "agent-subject-0004"},
			Action: policy.ActionInvoke, Resource: &policy.Resource{Type: policy.ResourceModel, Key: "model-x"},
		}
		if got := asked(t, call(t, chat, nil, values())); !reflect.DeepEqual(got, want) {
			t.Errorf("Decide was asked %+v, want %+v", got, want)
		}
	})

	t.Run("declared data classes and purpose", func(t *testing.T) {
		got := asked(t, call(t, chat, map[string]string{"x-auro-data-classes": "pii, internal", "x-auro-purpose": "tenancy_management"}, values()))
		if !reflect.DeepEqual(got.DataClasses, []policy.DataClass{policy.DataClassPII, policy.DataClassInternal}) || got.Purpose != "tenancy_management" {
			t.Errorf("Decide was asked data classes %v and purpose %q", got.DataClasses, got.Purpose)
		}
	})

	t.Run("acting for a person", func(t *testing.T) {
		ids := values()
		ids["auro_obo_issuer"], ids["auro_obo_subject"] = issuer, person
		want := &policy.Principal{Type: policy.PrincipalPerson, Issuer: issuer, Subject: person}
		if got := asked(t, call(t, chat, nil, ids)); !reflect.DeepEqual(got.OnBehalfOf, want) {
			t.Errorf("Decide was asked to act for %+v, want %+v", got.OnBehalfOf, want)
		}
	})

	t.Run("identity never comes from the request", func(t *testing.T) {
		body := `{"model": "model-x", "user": "a0000000-0000-4000-8000-000000000001", "messages": []}`
		got := asked(t, call(t, body, map[string]string{"x-auro-subject": "someone-else", "x-auro-on-behalf-of": "a0000000-0000-4000-8000-000000000001"}, values()))
		if got.Actor.Subject != "agent-subject-0004" || got.OnBehalfOf != nil {
			t.Errorf("Decide was asked for actor %+v and person %+v, want the metadata's agent alone", got.Actor, got.OnBehalfOf)
		}
	})

	t.Run("an approval token", func(t *testing.T) {
		if got := asked(t, call(t, chat, map[string]string{"x-auro-approval-token": "tok-0001"}, values())); got.ApprovalToken != "tok-0001" {
			t.Errorf("Decide was asked with token %q", string(got.ApprovalToken))
		}
	})

	t.Run("a trace id", func(t *testing.T) {
		in := call(t, chat, map[string]string{"traceparent": "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"}, values())
		if got := asked(t, in); got.TraceID != "4bf92f3577b34da6a3ce929d0e0e4736" {
			t.Errorf("Decide was asked with trace id %q", got.TraceID)
		}
		for _, bad := range []string{"", "not-a-traceparent", "00-4BF92F3577B34DA6A3CE929D0E0E4736-00f067aa0ba902b7-01",
			"00-00000000000000000000000000000000-00f067aa0ba902b7-01", "ff-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"} {
			if got := asked(t, call(t, chat, map[string]string{"traceparent": bad}, values())); got.TraceID != "" {
				t.Errorf("traceparent %q gave trace id %q, want none", bad, got.TraceID)
			}
		}
	})

	t.Run("the body is never kept", func(t *testing.T) {
		for _, r := range fake.Requests() {
			b, err := json.Marshal(r)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(b), canary) {
				t.Errorf("Decide was asked a request holding the body's content: %s", b)
			}
		}
		if strings.Contains(log.String(), canary) || strings.Contains(log.String(), "tok-0001") {
			t.Error("the log holds the body's content or the token")
		}
	})
}

func TestACallThatIsBlocked(t *testing.T) {
	fake := &policytest.Fake{Fail: func(r policy.Request) error {
		if r.Purpose == "fail" {
			return errors.New("the database is down")
		}
		return nil
	}}
	c, log := serve(t, fake)
	for _, b := range []struct {
		name string
		in   *authv3.CheckRequest
	}{
		{"a denied call", call(t, chat, nil, values())},
		{"an approval token", call(t, chat, map[string]string{"x-auro-approval-token": "tok-0001"}, values())},
		{"it can't decide", call(t, chat, map[string]string{"x-auro-purpose": "fail"}, values())},
		{"half a person", call(t, chat, nil, map[string]any{"auro_issuer": issuer, "auro_subject": "agent-subject-0004", "auro_obo_issuer": "", "auro_obo_subject": person})},
		{"a body that isn't JSON", call(t, "model=model-x", nil, values())},
		{"a body with no model", call(t, `{"messages": []}`, nil, values())},
		{"an MCP tool call", call(t, `{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": {"name": "update_case"}}`, nil, values())},
	} {
		got := check(t, c, b.in)
		if !isBlocked(got) {
			t.Errorf("%s: got %v, want a 403", b.name, got)
		}
		if strings.Contains(prototext.Format(got), "tok-0001") {
			t.Errorf("%s: the response holds the token", b.name)
		}
	}
	if n := len(fake.Requests()); n != 2 {
		t.Errorf("Decide recorded %d requests, want the denied call and the token's, and no other", n)
	}

	before := len(fake.Requests())
	for name, ids := range map[string]map[string]any{
		"no auro_obo_issuer":          {"auro_issuer": issuer, "auro_subject": "agent-subject-0004", "auro_obo_subject": ""},
		"no auro_subject":             {"auro_issuer": issuer, "auro_obo_issuer": "", "auro_obo_subject": ""},
		"a value that isn't a string": {"auro_issuer": issuer, "auro_subject": "agent-subject-0004", "auro_obo_issuer": nil, "auro_obo_subject": ""},
		"no auro entry":               nil,
	} {
		if got := check(t, c, call(t, chat, nil, ids)); !isBlocked(got) {
			t.Errorf("%s: got %v, want a 403", name, got)
		}
	}
	if n := len(fake.Requests()) - before; n != 0 {
		t.Errorf("Decide was asked %d times for calls missing an identity value, want none", n)
	}
	var refused int
	for line := range strings.Lines(log.String()) {
		var l map[string]any
		if err := json.Unmarshal([]byte(line), &l); err != nil {
			t.Fatal(err)
		}
		if l["msg"] == "authorizer.refused" && l["level"] == "WARN" && l["entry_point"] == "gateway" &&
			strings.Contains(l["error"].(string), "identity value") {
			refused++
		}
	}
	if refused != 4 {
		t.Errorf("the log holds %d lines refusing a missing identity value, want 4:\n%s", refused, log)
	}
	for _, value := range []string{issuer, "agent-subject-0004", "tok-0001", canary} {
		if strings.Contains(log.String(), value) {
			t.Errorf("the log holds %s", value)
		}
	}
}

func TestAnAnswerThatIsNotAllow(t *testing.T) {
	c, _ := serve(t, &policytest.Fake{Answer: func(policy.Request) policy.Decision { return policy.Decision{} }})
	if got := check(t, c, call(t, chat, nil, values())); !isBlocked(got) {
		t.Errorf("got %v, want a 403", got)
	}
}

func TestADecisionSlowerThanTheGatewayWaits(t *testing.T) {
	var ended time.Duration
	start := time.Now()
	c, _ := serve(t, decider(func(ctx context.Context, _ policy.Request) (policy.Decision, error) {
		// The caller sets no deadline, so only Check's own can end this. The
		// timer only keeps a broken Check from hanging the test.
		select {
		case <-ctx.Done():
		case <-time.After(2 * time.Second):
		}
		ended = time.Since(start)
		return policy.Decision{Result: policy.ResultDeny, ReasonCode: policy.ReasonUnavailable}, errors.New("no answer in time")
	}))
	start = time.Now()
	got := check(t, c, call(t, chat, nil, values()))
	took := time.Since(start)
	if !isBlocked(got) || ended < 450*time.Millisecond || took > 500*time.Millisecond {
		t.Errorf("got %v after %s, with Decide's context ended at %s, want a 403 within 500 ms and the context ended from 450 ms", got, took, ended)
	}
	if r := refused(t, got); r.err["code"] != "unavailable" || r.err["type"] != "auro_unavailable" {
		t.Errorf("the body's error is %v, want the one for unavailable", r.err)
	}
}
