package main

import (
	"bytes"
	"context"
	"log/slog"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/Type-B-Digital/auro/internal/authorizer"
	"github.com/Type-B-Digital/auro/internal/decisionlog"
	pb "github.com/Type-B-Digital/auro/internal/generated/authorizerpb"
	"github.com/Type-B-Digital/auro/internal/policy"
)

// output is the server's stdout, written from its goroutines.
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

// noLog takes every row, and every gateway report, so the server needs no
// database here.
type noLog struct{}

func (noLog) Append(context.Context, decisionlog.Record, func(pgx.Tx, decisionlog.Resolved) error) error {
	return nil
}

func (noLog) AppendModelResponses(_ context.Context, rs []decisionlog.ModelResponse) (int, error) {
	return len(rs), nil
}

// waiting is a hook queue whose oldest record was decided at oldest, or that
// holds none. Its Run logs when it has drained, so a test can see the order.
type waiting struct {
	oldest time.Time
	log    *slog.Logger
}

func (w waiting) Oldest() (time.Time, bool) { return w.oldest, !w.oldest.IsZero() }

func (w waiting) Run(ctx context.Context) error {
	<-ctx.Done()
	time.Sleep(20 * time.Millisecond)
	w.log.Info("test.drained")
	return nil
}

// start serves on a free loopback port with no rules, as the binary does today.
// stop ends it as a signal would, and returns what serve returned.
func start(t *testing.T) (addr string, conn *grpc.ClientConn, log *output, stop func() error) {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	log = &output{}
	logger := slog.New(slog.NewJSONHandler(log, nil))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- serve(ctx, lis, authorizer.New(authorizer.Config{Log: noLog{}, Logger: logger}), noLog{}, &policy.Previewer{}, nil, waiting{log: logger}, time.Minute, logger)
	}()
	stop = sync.OnceValue(func() error {
		cancel()
		return <-done
	})
	t.Cleanup(func() { _ = stop() })

	conn, err = grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return lis.Addr().String(), conn, log, stop
}

// scene2 is the spec's scene 2 request, with a trace id of n bytes.
func scene2(n int) *pb.DecideRequest {
	return &pb.DecideRequest{
		EntryPoint: pb.EntryPoint_ENTRY_POINT_HOOK, Kind: pb.Kind_KIND_DECISION, Identification: pb.Identification_IDENTIFICATION_ASSERTED,
		Actor:  &pb.Principal{Type: pb.PrincipalType_PRINCIPAL_TYPE_VENDOR_AGENT, Issuer: "urn:test:agents", Subject: "agent-subject-0005"},
		Action: pb.Action_ACTION_EXPORT, Resource: &pb.Resource{Type: pb.ResourceType_RESOURCE_TYPE_DATA_SOURCE, Ref: &pb.Resource_Key{Key: "applicant-files"}},
		TraceId: strings.Repeat("a", n),
	}
}

func TestRunNeedsADatabaseURL(t *testing.T) {
	err := run(t.Context(), "127.0.0.1:0", "", slog.New(slog.DiscardHandler))
	if err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Errorf("got %v, want an error naming DATABASE_URL", err)
	}
}

func TestServingWithoutRules(t *testing.T) {
	addr, conn, log, stop := start(t)
	if err := healthcheck(addr, ""); err != nil {
		t.Errorf("-healthcheck: got %v, want the server answering", err)
	}
	if err := healthcheck(addr, decideService); err == nil || !strings.Contains(err.Error(), "NOT_SERVING") {
		t.Errorf("-readycheck: got %v, want NOT_SERVING with no rules", err)
	}
	if _, err := healthpb.NewHealthClient(conn).Check(t.Context(), &healthpb.HealthCheckRequest{Service: "auro.other.v1.Service"}); status.Code(err) != codes.NotFound {
		t.Errorf("a service it doesn't have: got %v, want NOT_FOUND", err)
	}

	decide := pb.NewAuthorizerServiceClient(conn)
	if _, err := decide.Decide(t.Context(), scene2(32)); status.Code(err) != codes.Unavailable {
		t.Errorf("Decide with no rules: got %v, want UNAVAILABLE", err)
	}
	// Over gRPC's own 4 MiB limit and under the server's 16 MiB: it's read, and
	// refused for its trace id. Over 16 MiB it isn't read at all.
	if _, err := decide.Decide(t.Context(), scene2(5<<20)); status.Code(err) != codes.InvalidArgument {
		t.Errorf("a 5 MiB request: got %v, want it read and refused as INVALID_ARGUMENT", err)
	}
	if _, err := decide.Decide(t.Context(), scene2(17<<20)); status.Code(err) != codes.ResourceExhausted {
		t.Errorf("a 17 MiB request: got %v, want RESOURCE_EXHAUSTED", err)
	}
	// The gateway's check is served. An empty request is one missing its
	// identity values, so it's answered with a block, not an error. Its types
	// stay in internal/extauthz, so the call names the method.
	if err := conn.Invoke(t.Context(), "/envoy.service.auth.v3.Authorization/Check", &emptypb.Empty{}, &emptypb.Empty{}); err != nil {
		t.Errorf("the gateway's check: got %v, want an answer", err)
	}

	began := time.Now()
	if err := stop(); err != nil || time.Since(began) > 10*time.Second {
		t.Errorf("after a signal: got %v in %s, want a clean stop within 10 seconds", err, time.Since(began))
	}
	out := log.String()
	for _, want := range []string{`"msg":"listening"`, `"msg":"authorizer.rpc"`, `"entry_point":"gateway"`, `"entry_point":"hook"`, `"entry_point":"connect"`} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout holds no %s", want)
		}
	}
	if n := strings.Count(out, `"msg":"authorizer.latency"`); n != 3 {
		t.Errorf("stdout holds %d latency lines at shutdown, want one for each entry point", n)
	}
	if drained, summary := strings.Index(out, `"msg":"test.drained"`), strings.Index(out, `"msg":"authorizer.latency"`); drained < 0 || drained > summary {
		t.Error("the latency summary was logged before the hook's queue drained")
	}
	if strings.Contains(out, "agent-subject-0005") {
		t.Error("stdout holds the actor's subject")
	}
	if err := healthcheck(addr, ""); err == nil {
		t.Error("-healthcheck: got nil after the server stopped, want an error")
	}
}

// The gateway's reports reach LogsService on the same port (AURO-336). depguard
// keeps OTLP's types to internal/gatewaylog, so this calls the method by name:
// an empty export and an answer with nothing rejected are both zero bytes, as
// an Empty is. Export's rules are internal/gatewaylog's tests.
func TestLogsServiceIsServed(t *testing.T) {
	_, conn, _, _ := start(t)
	err := conn.Invoke(t.Context(), "/opentelemetry.proto.collector.logs.v1.LogsService/Export", &emptypb.Empty{}, &emptypb.Empty{})
	if err != nil {
		t.Fatalf("Export: %v, want LogsService served", err)
	}
}

func TestNothingListening(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := lis.Addr().String()
	_ = lis.Close()
	began := time.Now()
	if err := healthcheck(addr, ""); err == nil || time.Since(began) > 5*time.Second {
		t.Errorf("got %v in %s, want an error within 5 seconds", err, time.Since(began))
	}
	if err := healthcheck("no-port", ""); err == nil || !strings.Contains(err.Error(), "ADDR") {
		t.Errorf("got %v, want an error naming ADDR", err)
	}
}

// probing is a hook queue that, when told to stop, asks whether the server
// still answers on a connection opened before, then logs that it drained.
type probing struct {
	check    func(context.Context) error
	answered atomic.Bool
	log      *slog.Logger
}

func (p *probing) Oldest() (time.Time, bool) { return time.Time{}, false }

func (p *probing) Run(ctx context.Context) error {
	<-ctx.Done()
	asked, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	p.answered.Store(p.check(asked) == nil)
	p.log.Info("test.drained")
	return nil
}

// A server that stops on its own shuts down as at a signal before serve
// returns: every connection closes, then the hook's queue drains, so no call
// can queue a record after what's left is counted.
func TestAServerThatFailsDrainsTheQueue(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	// A connection opened before the listener fails.
	conn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	client := healthpb.NewHealthClient(conn)
	check := func(ctx context.Context) error {
		_, err := client.Check(ctx, &healthpb.HealthCheckRequest{})
		return err
	}

	log := &output{}
	logger := slog.New(slog.NewJSONHandler(log, nil))
	q := &probing{check: check, log: logger}
	done := make(chan error, 1)
	go func() {
		done <- serve(context.Background(), lis, authorizer.New(authorizer.Config{Log: noLog{}, Logger: logger}), noLog{}, &policy.Previewer{}, nil, q, time.Minute, logger)
	}()
	for deadline := time.Now().Add(2 * time.Second); !strings.Contains(log.String(), `"msg":"listening"`); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("serve didn't start listening")
		}
	}
	if err := check(t.Context()); err != nil {
		t.Fatalf("health check before the failure: %v", err)
	}
	_ = lis.Close()
	select {
	case err := <-done:
		if err == nil {
			t.Error("serve returned nil after its listener closed, want the error")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("serve didn't return after its listener closed")
	}
	if !strings.Contains(log.String(), `"msg":"test.drained"`) {
		t.Errorf("serve returned before the queue drained:\n%s", log.String())
	}
	if q.answered.Load() {
		t.Error("the queue was stopped while a connection opened before the failure was still answered, want every connection closed first")
	}
	after, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if err := check(after); err == nil {
		t.Error("the connection opened before the failure is still answered after serve returned, want it closed")
	}
}

func TestTheNamedServiceFollowsTheRules(t *testing.T) {
	named := &healthpb.HealthCheckRequest{Service: decideService}
	for name, c := range map[string]struct {
		rules authorizer.Rules
		want  healthpb.HealthCheckResponse_ServingStatus
	}{
		"no rules configured": {nil, healthpb.HealthCheckResponse_NOT_SERVING},
		"no ruleset in force": {&holder{}, healthpb.HealthCheckResponse_NOT_SERVING},
		"a ruleset in force":  {inForce(time.Now()), healthpb.HealthCheckResponse_SERVING},
	} {
		got, err := (&health{rules: c.rules, now: time.Now}).Check(t.Context(), named)
		if err != nil || got.GetStatus() != c.want {
			t.Errorf("%s: got %v and %v, want %v", name, got.GetStatus(), err, c.want)
		}
	}
}

// allowAll is rules that allow everything, under no apply in particular.
type allowAll struct{ authorizer.Ruleset }

func (a allowAll) Current(time.Time) (authorizer.Ruleset, bool) { return a, true }
func (allowAll) ApplyID() uuid.UUID                             { return uuid.Nil }

func (allowAll) Evaluate(policy.Request, bool) authorizer.Evaluation {
	return authorizer.Evaluation{Decision: policy.Decision{ID: uuid.Must(uuid.NewV7()), Result: policy.ResultAllow}}
}

func TestTheSummaryWhileItServes(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	log := &output{}
	logger := slog.New(slog.NewJSONHandler(log, nil))
	svc := authorizer.New(authorizer.Config{Rules: allowAll{}, Log: noLog{}, Logger: logger})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- serve(ctx, lis, svc, noLog{}, &policy.Previewer{}, nil, nil, 10*time.Millisecond, logger)
	}()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()

	if _, err := svc.Decide(t.Context(), policy.Request{
		EntryPoint: policy.EntryPointHook, Kind: policy.KindDecision, Identification: policy.IdentificationAsserted,
		Actor:  policy.Principal{Type: policy.PrincipalVendorAgent, Issuer: "urn:test:agents", Subject: "agent-subject-0005"},
		Action: policy.ActionExport, Resource: &policy.Resource{Type: policy.ResourceDataSource, Key: "applicant-files"},
	}); err != nil {
		t.Fatal(err)
	}
	// Before shutdown, so only the summary while it serves can be this line.
	want := `"msg":"authorizer.latency","entry_point":"hook","count":1`
	for deadline := time.Now().Add(2 * time.Second); !strings.Contains(log.String(), want); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("no summary while it served, want a line holding %s:\n%s", want, log)
		}
	}
}

func TestAHookRecordThatWaits(t *testing.T) {
	named := &healthpb.HealthCheckRequest{Service: decideService}
	now := time.Date(2026, 11, 20, 9, 30, 0, 0, time.UTC)
	in := inForce(now.Add(-time.Minute))
	for name, c := range map[string]struct {
		oldest time.Time
		want   healthpb.HealthCheckResponse_ServingStatus
	}{
		"a record queued 61 seconds ago":   {now.Add(-61 * time.Second), healthpb.HealthCheckResponse_NOT_SERVING},
		"a record queued 59 seconds ago":   {now.Add(-59 * time.Second), healthpb.HealthCheckResponse_SERVING},
		"every record written, after that": {time.Time{}, healthpb.HealthCheckResponse_SERVING},
	} {
		h := &health{rules: in, queue: waiting{oldest: c.oldest}, now: func() time.Time { return now }}
		got, err := h.Check(t.Context(), named)
		if err != nil || got.GetStatus() != c.want {
			t.Errorf("%s: got %v and %v, want %v", name, got.GetStatus(), err, c.want)
		}
	}
	// Readiness only raises a signal: the Authorizer still decides.
	stillDecides(t, in)
}
