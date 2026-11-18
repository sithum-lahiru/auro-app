package main

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"net"
	"net/url"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/Type-B-Digital/auro/internal/approvals"
	"github.com/Type-B-Digital/auro/internal/authorizer"
	"github.com/Type-B-Digital/auro/internal/db/dbtest"
	"github.com/Type-B-Digital/auro/internal/decisionlog"
	pb "github.com/Type-B-Digital/auro/internal/generated/authorizerpb"
	"github.com/Type-B-Digital/auro/internal/policy"
	"github.com/Type-B-Digital/auro/internal/registry"
)

const (
	agents = "urn:test:agents"
	people = "urn:test:people"
)

// northwind is a database holding Northwind's seed, and identities for the
// agents and people the cases name: design.md's four, and the intake agent's.
func northwind(t *testing.T) *dbtest.DB {
	t.Helper()
	d := dbtest.New(t)
	d.Seed(t)
	for _, id := range []struct{ issuer, subject, key string }{
		{agents, "agent-subject-0004", "intake-agent"},
		{agents, "agent-subject-0005", "applicant-helper"},
		{agents, "agent-subject-0006", "m365-copilot"},
		{people, "person-subject-0001", "maya.chen"},
		{people, "person-subject-0002", "jordan.blake"},
	} {
		tag, err := d.Pool.Exec(t.Context(), `
			INSERT INTO registry.principal_identity (id, principal_id, issuer, subject, kind, source, created_at)
			SELECT gen_random_uuid(), p.id, $1::text, $2::text, 'vendor', 'seeded', now()
			FROM registry.principal p WHERE p.key = $3::text`, id.issuer, id.subject, id.key)
		if err != nil || tag.RowsAffected() != 1 {
			t.Fatalf("add the identity for %s: %v, %d rows", id.key, err, tag.RowsAffected())
		}
	}
	return d
}

func agent(subject string) policy.Principal {
	return policy.Principal{Type: policy.PrincipalAgent, Issuer: agents, Subject: subject}
}

func vendorAgent(subject string) policy.Principal {
	return policy.Principal{Type: policy.PrincipalVendorAgent, Issuer: agents, Subject: subject}
}

func person(subject string) *policy.Principal {
	return &policy.Principal{Type: policy.PrincipalPerson, Issuer: people, Subject: subject}
}

// onGateway is a gateway request for a model. ExtAuthz types every caller an
// agent (design.md, "The gateway's check").
func onGateway(subject string, onBehalfOf *policy.Principal, model string, classes ...policy.DataClass) policy.Request {
	return policy.Request{
		EntryPoint: policy.EntryPointGateway, Kind: policy.KindDecision, Identification: policy.IdentificationSigned,
		Actor: agent(subject), OnBehalfOf: onBehalfOf, Action: policy.ActionInvoke,
		Resource: &policy.Resource{Type: policy.ResourceModel, Key: model}, DataClasses: classes,
	}
}

// appends counts the rows Decide asks to write.
type appends struct {
	mu sync.Mutex
	n  int
}

func (a *appends) Append(context.Context, decisionlog.Record, func(pgx.Tx, decisionlog.Resolved) error) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.n++
	return nil
}

func (a *appends) count() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.n
}

// Tasks 8.1 and 8.2: the rules come from the registry through the rebuild's
// build, and decide through Holder, Resolve, Evaluate and Approval.
func TestTheRulesFromTheRegistry(t *testing.T) {
	d := northwind(t)
	pool := d.PoolAs(t, "auro_authorizer")
	s, err := build(pool)(t.Context())
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	var latest uuid.UUID
	err = d.Pool.QueryRow(t.Context(), `SELECT id FROM registry.apply WHERE status = 'applied' ORDER BY started_at DESC, id DESC LIMIT 1`).Scan(&latest)
	if err != nil || s.ApplyID() != latest {
		t.Fatalf("the rules' apply is %s, want the latest applied, %s (%v)", s.ApplyID(), latest, err)
	}
	var h policy.Holder
	h.Swap(s)
	rules := held{&h}
	svc := authorizer.New(authorizer.Config{Rules: rules, Log: noLog{}, Logger: slog.New(slog.DiscardHandler)})

	t.Run("Northwind's cases", func(t *testing.T) {
		helperForJordan := policy.Request{
			EntryPoint: policy.EntryPointHook, Kind: policy.KindDecision, Identification: policy.IdentificationAsserted,
			Actor: vendorAgent("agent-subject-0005"), OnBehalfOf: person("person-subject-0002"), Action: policy.ActionExport,
			Resource: &policy.Resource{Type: policy.ResourceDataSource, Key: "applicant-files"}, DataClasses: []policy.DataClass{"pii"},
		}
		helperClaimedOnTheHook := helperForJordan
		helperClaimedOnTheHook.Actor = agent("agent-subject-0005")
		for _, c := range []struct {
			name             string
			r                policy.Request
			result           policy.Result
			code, rule, sent string
		}{
			{"scene 2: the helper may not export personal information", helperForJordan,
				policy.ResultDeny, policy.ReasonForbidden, "no-pii-export-by-vendor-agents", ""},
			{"scene 3: personal information meant for Model X goes to Model Y", onGateway("agent-subject-0004", nil, "model-x", "pii"),
				policy.ResultAllow, policy.ReasonRouted, "pii-to-approved-model", "model-y"},
			{"scene 3: internal data goes to Model X", onGateway("agent-subject-0004", nil, "model-x", "internal"),
				policy.ResultAllow, policy.ReasonAllowed, "intake-agent-uses-models", ""},
			{"scene 3: a model nobody registered", onGateway("agent-subject-0004", nil, "model-z"),
				policy.ResultDeny, policy.ReasonUnknownResource, "", ""},
			// The gateway types the Applicant helper an agent. Resolve takes its
			// registered type, so the rules see a vendor agent (AURO-19's #241):
			// for Maya it's past the vendor-agent forbid, and Northwind gives it
			// no model, so nothing permits it. For no one, that forbid decides.
			{"the helper on the gateway, for Maya", onGateway("agent-subject-0005", person("person-subject-0001"), "model-x", "internal"),
				policy.ResultDeny, policy.ReasonNoPermit, "", ""},
			{"the helper on the gateway, for no one", onGateway("agent-subject-0005", nil, "model-x", "internal"),
				policy.ResultDeny, policy.ReasonForbidden, "vendor-agents-act-for-a-person", ""},
			// Off the gateway the type must match what's registered.
			{"the helper claimed as an agent on the hook", helperClaimedOnTheHook,
				policy.ResultDeny, policy.ReasonUnknownPrincipal, "", ""},
		} {
			got, err := svc.Decide(t.Context(), c.r)
			if err != nil || got.Result != c.result || got.ReasonCode != c.code || got.Winning.Rule != c.rule || got.RoutedTo != c.sent {
				t.Errorf("%s: %s %s, winning %q, routed to %q (%v); want %s %s, winning %q, routed to %q",
					c.name, got.Result, got.ReasonCode, got.Winning.Rule, got.RoutedTo, err, c.result, c.code, c.rule, c.sent)
			}
			if got.ApplyID != latest || got.ID == uuid.Nil {
				t.Errorf("%s: decision %s under apply %s, want an id under %s", c.name, got.ID, got.ApplyID, latest)
			}
		}
	})

	t.Run("a name Resolve denies", func(t *testing.T) {
		r := onGateway("agent-subject-9999", nil, "model-x", "pii", "internal")
		e := snapshotRuleset{s}.Evaluate(r, false)
		if e.Decision.ReasonCode != policy.ReasonUnknownPrincipal || e.Decision.ID == uuid.Nil || e.Decision.ApplyID != latest {
			t.Errorf("got %s, id %s, apply %s; want unknown_principal with an id under %s", e.Decision.ReasonCode, e.Decision.ID, e.Decision.ApplyID, latest)
		}
		if !slices.Equal(e.DataClasses, r.DataClasses) {
			t.Errorf("the row's data classes are %v, want the request's, %v", e.DataClasses, r.DataClasses)
		}
	})

	t.Run("a gate, and its approved retry", func(t *testing.T) {
		r := policy.Request{
			EntryPoint: policy.EntryPointGateway, Kind: policy.KindDecision, Identification: policy.IdentificationSigned,
			Actor: agent("agent-subject-0004"), Action: policy.ActionWrite,
			Resource: &policy.Resource{Type: policy.ResourceSystem, Key: "case-system"}, DataClasses: []policy.DataClass{"pii"},
		}
		e := snapshotRuleset{s}.Evaluate(r, false)
		if e.Decision.Result != policy.ResultPending || e.Decision.Winning.Rule != "case-writes-need-approval" || e.Approvers != "finance-leads" || e.Expires <= 0 {
			t.Errorf("got %s by %q, approvers %q, expires %s; want pending by case-writes-need-approval, for finance-leads",
				e.Decision.Result, e.Decision.Winning.Rule, e.Approvers, e.Expires)
		}
		if !slices.Equal(e.DataClasses, r.DataClasses) {
			t.Errorf("the row's data classes are %v, want %v", e.DataClasses, r.DataClasses)
		}
		if e := (snapshotRuleset{s}).Evaluate(r, true); e.Decision.Result != policy.ResultAllow || e.Decision.Winning.Rule != "intake-agent-writes-cases" || e.Approvers != "" {
			t.Errorf("approved: got %s by %q, approvers %q; want an allow by intake-agent-writes-cases, with none", e.Decision.Result, e.Decision.Winning.Rule, e.Approvers)
		}
		// On the hook the gate denies, so nothing waits for an approver.
		hook := r
		hook.EntryPoint, hook.Identification = policy.EntryPointHook, policy.IdentificationAsserted
		if e := (snapshotRuleset{s}).Evaluate(hook, false); e.Decision.Result != policy.ResultDeny || e.Decision.Winning.Rule != "case-writes-need-approval" || e.Approvers != "" || e.Expires != 0 {
			t.Errorf("on the hook: got %s by %q, approvers %q, expires %s; want a deny by case-writes-need-approval, with none",
				e.Decision.Result, e.Decision.Winning.Rule, e.Approvers, e.Expires)
		}
	})

	t.Run("rules a day old", func(t *testing.T) {
		log := &appends{}
		late := authorizer.New(authorizer.Config{Rules: rules, Log: log, Logger: slog.New(slog.DiscardHandler),
			Now: func() time.Time { return s.BuiltAt().Add(24*time.Hour + time.Minute) }})
		got, err := late.Decide(t.Context(), onGateway("agent-subject-0004", nil, "model-x", "internal"))
		if !errors.Is(err, authorizer.ErrUnavailable) || got.Result != policy.ResultDeny || got.ReasonCode != policy.ReasonUnavailable {
			t.Errorf("got %s %s and %v; want a deny with unavailable and an error", got.Result, got.ReasonCode, err)
		}
		if n := log.count(); n != 0 {
			t.Errorf("%d rows written, want none", n)
		}
	})

	// These change the registry, so they go last.
	t.Run("a ruleset the evaluator refuses", func(t *testing.T) {
		if _, err := d.Pool.Exec(t.Context(), `UPDATE registry.resource SET residency = NULL WHERE key = 'model-x'`); err != nil {
			t.Fatal(err)
		}
		if _, err := build(pool)(t.Context()); !errors.Is(err, policy.ErrRefused) {
			t.Errorf("build: %v, want an error wrapping policy.ErrRefused", err)
		}
	})
	t.Run("nothing applied", func(t *testing.T) {
		if _, err := d.Pool.Exec(t.Context(), `UPDATE registry.apply SET status = 'failed'`); err != nil {
			t.Fatal(err)
		}
		if _, err := build(pool)(t.Context()); !errors.Is(err, registry.ErrNoApply) {
			t.Errorf("build: %v, want an error wrapping registry.ErrNoApply", err)
		}
		// The rebuild then swaps in no rules, and the Holder holds none.
		h.Swap(nil)
		if _, ok := rules.Current(time.Now()); ok {
			t.Error("rules are still in force after swapping in none")
		}
	})
}

// run stops the rebuild loop however it returns. When serve fails early, the
// signal the loop's context waits for may never come.
func TestBackgroundStopsWithoutItsParent(t *testing.T) {
	var finished atomic.Bool
	stop := background(context.Background(), func(ctx context.Context) {
		<-ctx.Done()
		time.Sleep(20 * time.Millisecond) // a build finishing
		finished.Store(true)
	})
	stopped := make(chan struct{})
	go func() {
		stop()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("stop waited for a parent context that never ends")
	}
	if !finished.Load() {
		t.Error("stop returned before the work did, so the pool could close under a build")
	}
}

// F1 on #199: run's service answers a hook decision once its record is queued,
// while a Connect decision waits for its row. A lock holds back every insert
// into the log.
func TestRunQueuesAHookRecord(t *testing.T) {
	d := northwind(t)
	password := rand.Text()
	if _, err := d.Pool.Exec(t.Context(), "CREATE ROLE run_login LOGIN PASSWORD '"+password+"' IN ROLE auro_authorizer"); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(d.URL)
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword("run_login", password)

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := lis.Addr().String()
	_ = lis.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- run(ctx, addr, u.String(), slog.New(slog.NewJSONHandler(&output{}, nil))) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("run: %v", err)
		}
	})
	for deadline := time.Now().Add(30 * time.Second); healthcheck(addr, decideService) != nil; time.Sleep(100 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("no rules within 30 seconds")
		}
	}
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	client := pb.NewAuthorizerServiceClient(conn)

	lock, err := d.Pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = lock.Rollback(context.Background()) }()
	if _, err := lock.Exec(t.Context(), `LOCK TABLE decisions.decision IN SHARE MODE`); err != nil {
		t.Fatal(err)
	}

	// Connect's row is written before its answer, so it can't answer.
	observed, cancelObserved := context.WithTimeout(t.Context(), time.Second)
	defer cancelObserved()
	if _, err := client.Decide(observed, &pb.DecideRequest{
		EntryPoint: pb.EntryPoint_ENTRY_POINT_CONNECT, Kind: pb.Kind_KIND_OBSERVATION, Identification: pb.Identification_IDENTIFICATION_OBSERVED,
		Actor:      &pb.Principal{Type: pb.PrincipalType_PRINCIPAL_TYPE_VENDOR_AGENT, Issuer: agents, Subject: "agent-subject-0006"},
		OnBehalfOf: &pb.Principal{Type: pb.PrincipalType_PRINCIPAL_TYPE_PERSON, Issuer: people, Subject: "person-subject-0001"},
		Action:     pb.Action_ACTION_READ, Resource: &pb.Resource{Type: pb.ResourceType_RESOURCE_TYPE_DATA_SOURCE, Ref: &pb.Resource_Key{Key: "applicant-files"}},
	}); err == nil {
		t.Fatal("Connect's decision answered while its row couldn't be written")
	}

	// The hook's answers once its record is queued, before the row exists.
	hook, cancelHook := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancelHook()
	resp, err := client.Decide(hook, scene2(0))
	if err != nil {
		t.Fatalf("the hook's decision: %v, want an answer while its row waits", err)
	}
	id := resp.GetDecisionId()
	rows := func() int {
		var n int
		if err := d.Pool.QueryRow(t.Context(), `SELECT count(*) FROM decisions.decision WHERE id = $1::uuid`, id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := rows(); n != 0 {
		t.Fatalf("%d rows for the hook's decision while the log was locked, want 0", n)
	}

	if err := lock.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(5 * time.Second); rows() != 1; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the hook's row wasn't written within 5 seconds of the lock's release")
		}
	}
}

// TestRunOpensAndUsesApprovals decides scene 4's write through the Service run
// serves, with Northwind's rules: the gate opens a real approval, and once a
// Finance lead approves it, a retry naming it is allowed once.
func TestRunOpensAndUsesApprovals(t *testing.T) {
	d := northwind(t)
	pool := d.PoolAs(t, "auro_authorizer")
	s, err := build(pool)(t.Context())
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	var h policy.Holder
	h.Swap(s)
	logger := slog.New(slog.DiscardHandler)
	w := decisionlog.NewWriter(pool)
	svc := authorizer.New(serviceConfig(pool, held{&h}, w, decisionlog.NewQueue(w, queueSize, logger), logger))

	write := policy.Request{
		EntryPoint: policy.EntryPointGateway, Kind: policy.KindDecision, Identification: policy.IdentificationSigned,
		Actor: agent("agent-subject-0004"), Action: policy.ActionWrite,
		Resource:    &policy.Resource{Type: policy.ResourceSystem, Key: "case-system"},
		DataClasses: []policy.DataClass{"pii"},
	}
	// The seed's own pending approval binds exactly this request, the intake
	// agent writing to the case system for nobody, so the gate reuses it rather
	// than open another (design.md, decision 9).
	seeded := uuid.MustParse("5eed0c00-0000-4000-8000-000000000001")
	reused, err := svc.Decide(t.Context(), write)
	if err != nil || reused.Result != policy.ResultPending || reused.ApprovalID != seeded {
		t.Fatalf("the write, beside the seed's approval: got %+v and %v, want pending with %s", reused, err, seeded)
	}
	if _, err := d.Pool.Exec(t.Context(), `UPDATE approvals.approval SET status = 'cancelled' WHERE id = $1`, seeded); err != nil {
		t.Fatal(err)
	}

	held, err := svc.Decide(t.Context(), write)
	if err != nil || held.Result != policy.ResultPending || held.ApprovalID == uuid.Nil || held.ApprovalID == seeded {
		t.Fatalf("the write: got %+v and %v, want pending with a new approval", held, err)
	}
	var status string
	var pending uuid.UUID
	var approvers []uuid.UUID
	if err := d.Pool.QueryRow(t.Context(), `
		SELECT a.status, a.pending_decision_id, array_agg(p.principal_id ORDER BY p.principal_id)
		FROM approvals.approval a JOIN approvals.approver p ON p.approval_id = a.id
		WHERE a.id = $1 GROUP BY a.id`, held.ApprovalID).Scan(&status, &pending, &approvers); err != nil {
		t.Fatalf("read the approval: %v", err)
	}
	jordan := uuid.MustParse("5eed0100-0000-4000-8000-000000000002")
	if status != "pending" || pending != held.ID || len(approvers) != 1 || approvers[0] != jordan {
		t.Fatalf("the approval is %s for decision %s with pool %v, want pending for %s with Jordan", status, pending, approvers, held.ID)
	}

	// Jordan approves it, as the registry does.
	if _, err := d.Pool.Exec(t.Context(), `UPDATE approvals.approval SET status = 'approved', decided_at = now(), decided_by_id = $2 WHERE id = $1`,
		held.ApprovalID, jordan); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Pool.Exec(t.Context(), `
		INSERT INTO approvals.token (id, approval_id, token_hash, issued_at, expires_at)
		VALUES (gen_random_uuid(), $1, $2, now(), now() + interval '15 minutes')`, held.ApprovalID, approvals.TokenHash(held.ApprovalID)); err != nil {
		t.Fatal(err)
	}

	retry := write
	retry.ApprovalToken = policy.Token(held.ApprovalID.String())
	allowed, err := svc.Decide(t.Context(), retry)
	if err != nil || allowed.Result != policy.ResultAllow || allowed.ApprovalID != held.ApprovalID {
		t.Fatalf("the retry: got %+v and %v, want an allow carrying the approval", allowed, err)
	}
	var usedBy uuid.UUID
	if err := d.Pool.QueryRow(t.Context(), `SELECT used_by_decision_id FROM approvals.token WHERE approval_id = $1`, held.ApprovalID).Scan(&usedBy); err != nil || usedBy != allowed.ID {
		t.Errorf("the token was used by %s (%v), want the allow %s", usedBy, err, allowed.ID)
	}
	again, err := svc.Decide(t.Context(), retry)
	if err != nil || again.ReasonCode != policy.ReasonApprovalInvalid {
		t.Errorf("the retry again: got %+v and %v, want approval_invalid", again, err)
	}
}
