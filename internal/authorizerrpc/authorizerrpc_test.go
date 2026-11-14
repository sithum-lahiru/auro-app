package authorizerrpc_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"net"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/Type-B-Digital/auro/internal/authorizerrpc"
	pb "github.com/Type-B-Digital/auro/internal/generated/authorizerpb"
	"github.com/Type-B-Digital/auro/internal/policy"
	"github.com/Type-B-Digital/auro/internal/policy/policytest"
)

// decider stands in for Decide where policytest.Fake would refuse the request
// before a test could see how it arrived.
type decider func(policy.Request) (policy.Decision, error)

func (d decider) Decide(_ context.Context, r policy.Request) (policy.Decision, error) { return d(r) }

// output is the server's log, written from its goroutines.
type output struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (o *output) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.b.Write(p)
}

// lines decodes every line logged so far.
func (o *output) lines(t *testing.T) (text string, lines []map[string]any) {
	t.Helper()
	o.mu.Lock()
	defer o.mu.Unlock()
	for line := range strings.Lines(o.b.String()) {
		var l map[string]any
		if err := json.Unmarshal([]byte(line), &l); err != nil {
			t.Fatal(err)
		}
		lines = append(lines, l)
	}
	return o.b.String(), lines
}

// serve runs the server in memory, behind the interceptor.
func serve(t *testing.T, d authorizerrpc.Decider) (pb.AuthorizerServiceClient, *output) {
	t.Helper()
	log, lis := &output{}, bufconn.Listen(1<<20)
	s := grpc.NewServer(grpc.UnaryInterceptor(authorizerrpc.Interceptor(slog.New(slog.NewJSONHandler(log, nil)))))
	authorizerrpc.Register(s, d)
	go func() { _ = s.Serve(lis) }()
	t.Cleanup(s.Stop)
	conn, err := grpc.NewClient("passthrough:///bufconn", grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return pb.NewAuthorizerServiceClient(conn), log
}

// scene2 is the spec's scene 2 request, with a label, a purpose and a trace id.
func scene2(t *testing.T) *pb.DecideRequest {
	t.Helper()
	findings, err := structpb.NewStruct(map[string]any{"recipient_domains": []any{"example.com"}})
	if err != nil {
		t.Fatal(err)
	}
	return &pb.DecideRequest{
		EntryPoint: pb.EntryPoint_ENTRY_POINT_HOOK, Kind: pb.Kind_KIND_DECISION, Identification: pb.Identification_IDENTIFICATION_ASSERTED,
		Actor:       &pb.Principal{Type: pb.PrincipalType_PRINCIPAL_TYPE_VENDOR_AGENT, Issuer: "urn:test:agents", Subject: "agent-subject-0005"},
		OnBehalfOf:  &pb.Principal{Type: pb.PrincipalType_PRINCIPAL_TYPE_PERSON, Issuer: "urn:test:people", Subject: "person-subject-0002"},
		Action:      pb.Action_ACTION_EXPORT,
		Resource:    &pb.Resource{Type: pb.ResourceType_RESOURCE_TYPE_DATA_SOURCE, Ref: &pb.Resource_Key{Key: "applicant-files"}},
		DataClasses: []pb.DataClass{pb.DataClass_DATA_CLASS_PII},
		Labels:      []*pb.Label{{Vendor: "vendor", Account: "account-0001", Id: "label-0001"}},
		Purpose:     "tenancy_management", Refs: map[string]string{"correlation_id": "correlation-0001"},
		Findings: findings, TraceId: "4bf92f3577b34da6a3ce929d0e0e4736",
	}
}

func TestARequestArrivesAsPolicySpellsIt(t *testing.T) {
	fake := &policytest.Fake{}
	client, _ := serve(t, fake)
	if _, err := client.Decide(t.Context(), scene2(t)); err != nil {
		t.Fatal(err)
	}
	want := policy.Request{
		EntryPoint: policy.EntryPointHook, Kind: policy.KindDecision, Identification: policy.IdentificationAsserted,
		Actor:      policy.Principal{Type: policy.PrincipalVendorAgent, Issuer: "urn:test:agents", Subject: "agent-subject-0005"},
		OnBehalfOf: &policy.Principal{Type: policy.PrincipalPerson, Issuer: "urn:test:people", Subject: "person-subject-0002"},
		Action:     policy.ActionExport, Resource: &policy.Resource{Type: policy.ResourceDataSource, Key: "applicant-files"},
		DataClasses: []policy.DataClass{policy.DataClassPII},
		Labels:      []policy.Label{{Vendor: "vendor", Account: "account-0001", ID: "label-0001"}},
		Purpose:     "tenancy_management", Refs: map[string]string{"correlation_id": "correlation-0001"},
		Findings: map[string]any{"recipient_domains": []any{"example.com"}}, TraceID: "4bf92f3577b34da6a3ce929d0e0e4736",
	}
	if got := fake.Requests(); len(got) != 1 || !reflect.DeepEqual(got[0], want) {
		t.Errorf("Decide was asked %+v, want %+v", got, want)
	}

	// The fields scene 2 leaves out, and every value of every enum, through a
	// decider that takes what Validate would refuse.
	var seen policy.Request
	client, _ = serve(t, decider(func(r policy.Request) (policy.Decision, error) { seen = r; return policy.Decision{}, nil }))
	ask := func(edit func(*pb.DecideRequest)) policy.Request {
		t.Helper()
		req := scene2(t)
		edit(req)
		if _, err := client.Decide(t.Context(), req); err != nil {
			t.Fatal(err)
		}
		return seen
	}
	interaction, superseded := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	got := ask(func(r *pb.DecideRequest) {
		r.Actor.GroupClaims, r.OnBehalfOf, r.Findings = &pb.GroupClaims{}, nil, nil
		r.Resource.Ref = &pb.Resource_Tool{Tool: &pb.Tool{Connector: "case-system", Name: "update_case"}}
		r.ApprovalToken, r.InteractionId, r.SupersedesId = "tok-0001", interaction.String(), superseded.String()
	})
	if !got.Actor.HasGroupClaims || len(got.Actor.GroupClaims) != 0 || got.OnBehalfOf != nil || got.Findings != nil ||
		got.Resource.Key != "" || got.Resource.Tool != (policy.Tool{Connector: "case-system", Name: "update_case"}) ||
		got.ApprovalToken != "tok-0001" || got.InteractionID != interaction || got.SupersedesID != superseded {
		t.Errorf("Decide was asked %+v", got)
	}
	if got := ask(func(r *pb.DecideRequest) { r.Actor, r.Resource = nil, nil }); !reflect.DeepEqual(got.Actor, policy.Principal{}) || got.Resource != nil {
		t.Errorf("with no actor and no resource, Decide was asked %+v", got)
	}

	for _, enum := range []struct {
		prefix string
		names  map[int32]string
		set    func(*pb.DecideRequest, int32)
		get    func(policy.Request) string
	}{
		{"ENTRY_POINT_", pb.EntryPoint_name, func(r *pb.DecideRequest, n int32) { r.EntryPoint = pb.EntryPoint(n) }, func(r policy.Request) string { return string(r.EntryPoint) }},
		{"KIND_", pb.Kind_name, func(r *pb.DecideRequest, n int32) { r.Kind = pb.Kind(n) }, func(r policy.Request) string { return string(r.Kind) }},
		{"IDENTIFICATION_", pb.Identification_name, func(r *pb.DecideRequest, n int32) { r.Identification = pb.Identification(n) }, func(r policy.Request) string { return string(r.Identification) }},
		{"PRINCIPAL_TYPE_", pb.PrincipalType_name, func(r *pb.DecideRequest, n int32) { r.Actor.Type = pb.PrincipalType(n) }, func(r policy.Request) string { return string(r.Actor.Type) }},
		{"PRINCIPAL_TYPE_", pb.PrincipalType_name, func(r *pb.DecideRequest, n int32) { r.OnBehalfOf.Type = pb.PrincipalType(n) }, func(r policy.Request) string { return string(r.OnBehalfOf.Type) }},
		{"RESOURCE_TYPE_", pb.ResourceType_name, func(r *pb.DecideRequest, n int32) { r.Resource.Type = pb.ResourceType(n) }, func(r policy.Request) string { return string(r.Resource.Type) }},
		{"ACTION_", pb.Action_name, func(r *pb.DecideRequest, n int32) { r.Action = pb.Action(n) }, func(r policy.Request) string { return string(r.Action) }},
		{"DATA_CLASS_", pb.DataClass_name, func(r *pb.DecideRequest, n int32) { r.DataClasses = []pb.DataClass{pb.DataClass(n)} }, func(r policy.Request) string { return string(r.DataClasses[0]) }},
	} {
		// 99 is a number the contract doesn't have, and it arrives as "" too. It
		// goes in a copy, so the generated map word reads has no entry for it.
		names := maps.Clone(enum.names)
		names[99] = ""
		for n, name := range names {
			if name == "ENTRY_POINT_GATEWAY" {
				continue // refused before Decide, and tested with the statuses
			}
			want := strings.ToLower(strings.TrimPrefix(name, enum.prefix))
			if n == 0 {
				want = ""
			}
			if got := enum.get(ask(func(r *pb.DecideRequest) { enum.set(r, n) })); got != want {
				t.Errorf("%s%d arrived as %q, want %q", enum.prefix, n, got, want)
			}
		}
	}
}

func TestAnAnswerGoesOutAsTheContractSpellsIt(t *testing.T) {
	var answer policy.Decision
	client, _ := serve(t, decider(func(policy.Request) (policy.Decision, error) { return answer, nil }))
	route := policy.Match{Rule: "pii-to-approved-model", Policy: "privacy-act-starter", Effect: policy.EffectRoute, OnBehalfOf: true}
	answer = policy.Decision{
		ID: uuid.Must(uuid.NewV7()), Result: policy.ResultAllow, Reason: "Routed by pii-to-approved-model.", ReasonCode: policy.ReasonRouted,
		Winning: route, Matched: []policy.Match{{Rule: "model-approval", Policy: "privacy-act-starter", Effect: policy.EffectAllow}, route},
		ApprovalID: uuid.Must(uuid.NewV7()), RoutedTo: "model-y", ApplyID: uuid.Must(uuid.NewV7()),
	}
	routed := &pb.Match{Rule: "pii-to-approved-model", Policy: "privacy-act-starter", Effect: pb.Effect_EFFECT_ROUTE, OnBehalfOf: true}
	want := &pb.DecideResponse{
		DecisionId: answer.ID.String(), Result: pb.Result_RESULT_ALLOW, Reason: answer.Reason, ReasonCode: "routed", Winning: routed,
		Matched:    []*pb.Match{{Rule: "model-approval", Policy: "privacy-act-starter", Effect: pb.Effect_EFFECT_ALLOW}, routed},
		ApprovalId: answer.ApprovalID.String(), RoutedTo: "model-y", ApplyId: answer.ApplyID.String(),
	}
	if got, err := client.Decide(t.Context(), scene2(t)); err != nil || !proto.Equal(got, want) {
		t.Errorf("got %v and %v, want the whole answer", err, got)
	}

	// Each result and effect, and the ones the contract doesn't have.
	for word, want := range map[string]pb.Result{"allow": pb.Result_RESULT_ALLOW, "deny": pb.Result_RESULT_DENY, "pending": pb.Result_RESULT_PENDING, "": 0, "maybe": 0} {
		answer = policy.Decision{Result: policy.Result(word)}
		got, err := client.Decide(t.Context(), scene2(t))
		if err != nil || got.GetResult() != want || got.GetDecisionId() != "" || got.GetApplyId() != "" || got.GetApprovalId() != "" || got.GetWinning() != nil {
			t.Errorf("result %q went out as %v with %v, want %v and no ids or winning rule", word, got, err, want)
		}
	}
	for n, name := range pb.Effect_name {
		answer = policy.Decision{Matched: []policy.Match{{Rule: "a-rule", Effect: policy.Effect(strings.ToLower(strings.TrimPrefix(name, "EFFECT_")))}}}
		if got, err := client.Decide(t.Context(), scene2(t)); err != nil || int32(got.GetMatched()[0].GetEffect()) != n {
			t.Errorf("effect %s went out as %v with %v", name, got.GetMatched(), err)
		}
	}
}

func TestTheStatusOfEachOutcome(t *testing.T) {
	asked := 0
	fake := &policytest.Fake{
		Fail: func(r policy.Request) error {
			if r.Purpose == "fail" {
				return errors.New("the database lost agent-subject-0005")
			}
			return nil
		},
		Answer: func(r policy.Request) policy.Decision {
			if r.Purpose == "panic" {
				panic("agent-subject-0005 broke it")
			}
			return policy.Decision{Result: policy.ResultAllow}
		},
	}
	client, log := serve(t, decider(func(r policy.Request) (policy.Decision, error) { asked++; return fake.Decide(t.Context(), r) }))
	for _, c := range []struct {
		name    string
		edit    func(*pb.DecideRequest)
		code    codes.Code
		message string // what the status says, or a part of it
		asked   int
	}{
		{"a decision", func(*pb.DecideRequest) {}, codes.OK, "", 1},
		{"no actor", func(r *pb.DecideRequest) { r.Actor = nil }, codes.InvalidArgument, "actor", 1},
		{"a token outside the gateway", func(r *pb.DecideRequest) { r.ApprovalToken = "tok-0001" }, codes.InvalidArgument, "approval_token", 1},
		{"an id that isn't a UUID", func(r *pb.DecideRequest) { r.InteractionId = "not-a-uuid" }, codes.InvalidArgument, "interaction_id isn't a UUID", 0},
		{"the gateway's way in", func(r *pb.DecideRequest) { r.EntryPoint = pb.EntryPoint_ENTRY_POINT_GATEWAY }, codes.InvalidArgument, "the gateway doesn't call over gRPC", 0},
		{"it can't decide", func(r *pb.DecideRequest) { r.Purpose = "fail" }, codes.Unavailable, "the Authorizer can't decide right now", 1},
		{"a panic", func(r *pb.DecideRequest) { r.Purpose = "panic" }, codes.Internal, "internal error", 1},
		{"the request after a panic", func(*pb.DecideRequest) {}, codes.OK, "", 1},
	} {
		req := scene2(t)
		c.edit(req)
		asked = 0
		_, err := client.Decide(t.Context(), req)
		if s := status.Convert(err); s.Code() != c.code || !strings.Contains(s.Message(), c.message) || asked != c.asked {
			t.Errorf("%s: got %s %q after asking %d times, want %s %q and %d", c.name, s.Code(), s.Message(), asked, c.code, c.message, c.asked)
		}
		if c.code == codes.Unavailable || c.code == codes.Internal {
			if got := status.Convert(err).Message(); got != c.message {
				t.Errorf("%s: the status says %q, want only %q", c.name, got, c.message)
			}
		}
		for _, value := range []string{"tok-0001", "not-a-uuid", "agent-subject-0005"} {
			if strings.Contains(status.Convert(err).Message(), value) {
				t.Errorf("%s: the status holds %s", c.name, value)
			}
		}
	}

	text, lines := log.lines(t)
	want := []string{"OK", "InvalidArgument", "InvalidArgument", "InvalidArgument", "InvalidArgument", "Unavailable", "Internal", "OK"}
	if len(lines) != len(want) {
		t.Fatalf("the log has %d lines, want one for each of %d calls", len(lines), len(want))
	}
	for i, l := range lines {
		_, timed := l["duration_ms"].(float64)
		level := "INFO"
		if want[i] == "Internal" {
			level = "ERROR"
		}
		if l["msg"] != "authorizer.rpc" || l["method"] != pb.AuthorizerService_Decide_FullMethodName || l["status"] != want[i] || !timed || l["level"] != level {
			t.Errorf("line %d is %v, want %s at %s for Decide, with a duration", i, l, want[i], level)
		}
	}
	for _, value := range []string{"agent-subject-0005", "person-subject-0002", "correlation-0001", "example.com", "tok-0001", "not-a-uuid", "label-0001"} {
		if strings.Contains(text, value) {
			t.Errorf("the log holds %s", value)
		}
	}
}
