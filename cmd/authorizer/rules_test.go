package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"

	"github.com/Type-B-Digital/auro/internal/authorizer"
	"github.com/Type-B-Digital/auro/internal/policy"
	"github.com/Type-B-Digital/auro/internal/registry"
)

// built is a ruleset as a test's build makes it: one apply's, built at a
// time, and allowing everything under that apply.
type built struct {
	apply    uuid.UUID
	at       time.Time
	warnings []string
}

func (b *built) ApplyID() uuid.UUID { return b.apply }
func (b *built) BuiltAt() time.Time { return b.at }
func (b *built) Warnings() []string { return b.warnings }

func (b *built) Evaluate(policy.Request, bool) authorizer.Evaluation {
	return authorizer.Evaluation{Decision: policy.Decision{ID: uuid.Must(uuid.NewV7()), Result: policy.ResultAllow, ApplyID: b.apply}}
}

// holder puts one ruleset in force at a time, as D-002's Holder does.
type holder struct {
	mu sync.Mutex
	in *built
}

func (h *holder) swap(b *built) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.in = b
}

func (h *holder) Current(time.Time) (authorizer.Ruleset, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.in == nil {
		return nil, false
	}
	return h.in, true
}

func inForce(at time.Time) *holder {
	return &holder{in: &built{apply: uuid.Must(uuid.NewV7()), at: at}}
}

// stillDecides fails unless a hook request is answered under rules.
func stillDecides(t *testing.T, rules authorizer.Rules) policy.Decision {
	t.Helper()
	svc := authorizer.New(authorizer.Config{Rules: rules, Log: noLog{}, Logger: slog.New(slog.DiscardHandler)})
	d, err := svc.Decide(t.Context(), policy.Request{
		EntryPoint: policy.EntryPointHook, Kind: policy.KindDecision, Identification: policy.IdentificationAsserted,
		Actor:  policy.Principal{Type: policy.PrincipalVendorAgent, Issuer: "urn:test:agents", Subject: "agent-subject-0005"},
		Action: policy.ActionExport, Resource: &policy.Resource{Type: policy.ResourceDataSource, Key: "applicant-files"},
	})
	if err != nil || d.Result != policy.ResultAllow {
		t.Fatalf("Decide answered %+v and %v, want an answer", d, err)
	}
	return d
}

type result struct {
	b   *built
	err error
}

func TestTheRulesAreKeptFresh(t *testing.T) {
	h, log := &holder{}, &output{}
	builds, asked, fire := make(chan result), make(chan time.Duration), make(chan time.Time)
	f := freshness[*built]{
		build:   func(context.Context) (*built, error) { r := <-builds; return r.b, r.err },
		swap:    h.swap,
		inForce: func() bool { _, ok := h.Current(time.Now()); return ok },
		log:     slog.New(slog.NewJSONHandler(log, nil)),
		wait:    func(d time.Duration) <-chan time.Time { asked <- d; return fire },
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		f.run(ctx)
		close(done)
	}()
	// next answers one build, then returns how long the loop waits after it.
	next := func(r result) time.Duration {
		t.Helper()
		builds <- r
		select {
		case d := <-asked:
			return d
		case <-time.After(2 * time.Second):
			t.Fatal("the loop didn't wait after a build")
			return 0
		}
	}
	first, later := &built{apply: uuid.Must(uuid.NewV7())}, &built{apply: uuid.Must(uuid.NewV7()), warnings: []string{"rule reads-only-for-a-held-purpose names no purpose"}}

	// At start, with nothing applied: no rules, so it tries again in 5 seconds,
	// and nothing failed.
	if d := next(result{err: fmt.Errorf("registry: find the latest apply: %w", registry.ErrNoApply)}); d != 5*time.Second {
		t.Errorf("with nothing applied, it waits %s, want 5s", d)
	}
	fire <- time.Now()
	if d := next(result{err: errors.New("the registry's rule no-pii-reads-by-vendor-agents doesn't parse")}); d != 5*time.Second {
		t.Errorf("after a failed build with no rules, it waits %s, want 5s", d)
	}
	fire <- time.Now()
	if d := next(result{b: first}); d != 5*time.Minute {
		t.Errorf("with rules in force, it waits %s, want 5m", d)
	}
	if got := stillDecides(t, h).ApplyID; got != first.apply {
		t.Errorf("a decision's apply is %s, want the first's", got)
	}

	// A build that fails leaves the first apply deciding.
	fire <- time.Now()
	if d := next(result{err: errors.New("the registry's policy approved-models has no rules")}); d != 5*time.Minute {
		t.Errorf("after a failed build, it waits %s, want 5m", d)
	}
	if got := stillDecides(t, h).ApplyID; got != first.apply {
		t.Errorf("after a failed build, a decision's apply is %s, want the first's", got)
	}

	// A rebuild: the next decision is under the later apply.
	fire <- time.Now()
	next(result{b: later})
	if got := stillDecides(t, h).ApplyID; got != later.apply {
		t.Errorf("after a rebuild, a decision's apply is %s, want the later one's", got)
	}

	// Nothing applied any more, as under a database rebuilt while it runs: no
	// rules in force, so it tries again in 5 seconds, and nothing failed.
	fire <- time.Now()
	if d := next(result{err: fmt.Errorf("registry: find the latest apply: %w", registry.ErrNoApply)}); d != 5*time.Second {
		t.Errorf("after the registry's apply went, it waits %s, want 5s", d)
	}
	if _, ok := h.Current(time.Now()); ok {
		t.Error("after the registry's apply went, the later apply's rules are still in force, want none")
	}

	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("the loop didn't stop when its context ended")
	}
	out := log.String()
	if n := strings.Count(out, `"msg":"authorizer.rules_failed"`); n != 2 {
		t.Errorf("logged %d rules_failed, want 2, and none for nothing applied:\n%s", n, out)
	}
	if n := strings.Count(out, `"msg":"authorizer.rules_loaded"`); n != 2 || !strings.Contains(out, `"apply_id":"`+later.apply.String()+`"`) {
		t.Errorf("want two rules_loaded lines, the later naming its apply:\n%s", out)
	}
	if !strings.Contains(out, `"msg":"authorizer.rules_warning","warning":"rule reads-only-for-a-held-purpose names no purpose"`) ||
		!strings.Contains(out, `"warnings":1`) {
		t.Errorf("want the later build's warning logged and counted:\n%s", out)
	}
}

func TestReadinessReadsTheRulesInForce(t *testing.T) {
	named := &healthpb.HealthCheckRequest{Service: decideService}
	now := time.Date(2026, 11, 20, 9, 30, 0, 0, time.UTC)
	for name, c := range map[string]struct {
		built time.Time
		want  healthpb.HealthCheckResponse_ServingStatus
	}{
		// Built by something other than this binary's own rebuild, which
		// readiness never asks.
		"rules built a minute ago":    {now.Add(-time.Minute), healthpb.HealthCheckResponse_SERVING},
		"rules built 14 minutes ago":  {now.Add(-14 * time.Minute), healthpb.HealthCheckResponse_SERVING},
		"stale rules, 16 minutes ago": {now.Add(-16 * time.Minute), healthpb.HealthCheckResponse_NOT_SERVING},
	} {
		in := inForce(c.built)
		got, err := (&health{rules: in, now: func() time.Time { return now }}).Check(t.Context(), named)
		if err != nil || got.GetStatus() != c.want {
			t.Errorf("%s: got %v and %v, want %v", name, got.GetStatus(), err, c.want)
		}
		// Readiness only raises a signal: stale rules still decide.
		stillDecides(t, in)
	}
}

// The snapshot log lists each policy with its version, rule count and scope,
// a person in a scope by type only, and the replaced snapshot's cached sets.
func TestTheSnapshotLogListsPolicies(t *testing.T) {
	ca := "CA"
	src := policy.Source{
		Resources:  []policy.ResourceRow{{Type: policy.ResourceModel, Key: "model-y", Residency: &ca, HasCoverage: true, Approval: "approved"}},
		Principals: []policy.PrincipalRow{{Type: policy.PrincipalPerson, Key: "maya.chen"}, {Type: policy.PrincipalAgent, Key: "intake-agent"}},
		Policies: []policy.PolicyRow{
			{Key: "northwind-access", Version: "0.1.0", Origin: "custom"},
			{Key: "northwind-empty", Version: "0.2.0", Origin: "custom"},
		},
		Rules: []policy.RuleRow{{Key: "staff-use-models", Policy: "northwind-access", Source: `@id("staff-use-models") @rule("Staff may call any model.") permit (principal is person, action == Action::"invoke", resource is model);`}},
		Scopes: []policy.ScopeRow{
			{Policy: "northwind-empty", Kind: "principal_type", Value: "agent"},
			{Policy: "northwind-empty", Kind: "principal", Value: "person:maya.chen"},
		},
	}
	snap := func() *policy.Snapshot {
		s, err := policy.Build(src)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	first := snap()
	builds, fire := make(chan *policy.Snapshot), make(chan time.Time)
	waited := make(chan struct{})
	var h policy.Holder
	log := &output{}
	f := freshness[*policy.Snapshot]{
		build:   func(context.Context) (*policy.Snapshot, error) { return <-builds, nil },
		swap:    h.Swap,
		inForce: func() bool { return true },
		log:     slog.New(slog.NewJSONHandler(log, nil)),
		wait:    func(time.Duration) <-chan time.Time { waited <- struct{}{}; return fire },
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { f.run(ctx); close(done) }()
	builds <- first
	<-waited
	if d := first.Evaluate(policy.Call{Actor: policy.Ref{Type: "person", Key: "maya.chen"}, Action: "invoke", Resource: policy.Ref{Type: "model", Key: "model-y"}}); d.Winning.Rule != "staff-use-models" {
		t.Fatalf("setup: Evaluate = %s %s, want allowed by staff-use-models", d.Result, d.Reason)
	}
	fire <- time.Now()
	builds <- snap()
	<-waited
	cancel()
	<-done

	out := log.String()
	for _, want := range []string{
		`"msg":"authorizer.policy_loaded","policy":"northwind-access","version":"0.1.0","rules":1,"scope":""`,
		`"msg":"authorizer.policy_loaded","policy":"northwind-empty","version":"0.2.0","rules":0,"scope":"principal=person,principal_type=agent"`,
		`"policies":2,"shared_rules":0`,
		`"previous_cached_sets":1`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the log has no %s:\n%s", want, out)
		}
	}
	if strings.Contains(out, "maya.chen") {
		t.Errorf("the log names a person:\n%s", out)
	}
	if n := strings.Count(out, "previous_cached_sets"); n != 1 {
		t.Errorf("previous_cached_sets logged %d times, want once, on the rebuild:\n%s", n, out)
	}
}

// After a gap with nothing applied, the next build replaced no rules, so it
// logs no previous_cached_sets (Piyal's review of #551).
func TestTheSnapshotLogForgetsRulesAfterAGap(t *testing.T) {
	ca := "CA"
	src := policy.Source{
		Resources:  []policy.ResourceRow{{Type: policy.ResourceModel, Key: "model-y", Residency: &ca, HasCoverage: true, Approval: "approved"}},
		Principals: []policy.PrincipalRow{{Type: policy.PrincipalPerson, Key: "maya.chen"}},
		Policies:   []policy.PolicyRow{{Key: "northwind-access", Version: "0.1.0", Origin: "custom"}},
		Rules: []policy.RuleRow{{Key: "staff-use-models", Policy: "northwind-access",
			Source: `@id("staff-use-models") @rule("Staff may call any model.") permit (principal is person, action == Action::"invoke", resource is model);`}},
	}
	snap := func() *policy.Snapshot {
		s, err := policy.Build(src)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	type result struct {
		s   *policy.Snapshot
		err error
	}
	builds, fire, waited := make(chan result), make(chan time.Time), make(chan struct{})
	var h policy.Holder
	log := &output{}
	f := freshness[*policy.Snapshot]{
		build:   func(context.Context) (*policy.Snapshot, error) { r := <-builds; return r.s, r.err },
		swap:    h.Swap,
		inForce: func() bool { return true },
		log:     slog.New(slog.NewJSONHandler(log, nil)),
		wait:    func(time.Duration) <-chan time.Time { waited <- struct{}{}; return fire },
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { f.run(ctx); close(done) }()
	first := snap()
	builds <- result{s: first}
	<-waited
	first.Evaluate(policy.Call{Actor: policy.Ref{Type: "person", Key: "maya.chen"}, Action: "invoke", Resource: policy.Ref{Type: "model", Key: "model-y"}})
	fire <- time.Now()
	builds <- result{err: fmt.Errorf("registry: find the latest apply: %w", registry.ErrNoApply)}
	<-waited
	fire <- time.Now()
	builds <- result{s: snap()}
	<-waited
	cancel()
	<-done

	if out := log.String(); strings.Count(out, `"msg":"authorizer.rules_loaded"`) != 2 || strings.Contains(out, "previous_cached_sets") {
		t.Errorf("want two rules_loaded lines and no previous_cached_sets after the gap:\n%s", out)
	}
}
