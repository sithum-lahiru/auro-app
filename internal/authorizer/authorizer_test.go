package authorizer_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Type-B-Digital/auro/internal/authorizer"
	"github.com/Type-B-Digital/auro/internal/decisionlog"
	"github.com/Type-B-Digital/auro/internal/policy"
)

var (
	apply    = uuid.MustParse("5eed0b00-0000-4000-8000-000000000001")
	approval = uuid.Must(uuid.NewV7())
	errDown  = errors.New("the database is down")
	// A statement timeout, wrapped as the writer wraps it.
	errTimedOut = fmt.Errorf("decisionlog: write the decision: %w", &pgconn.PgError{Code: "57014", Message: "canceling statement due to statement timeout"})
)

// fake is the rules, the log, the queue and approvals at once, and keeps the
// order they were called in.
type fake struct {
	none       bool                  // no ruleset is in force
	ev         authorizer.Evaluation // what the rules answer
	appendErr  error
	keep       bool // Append writes the row, then returns appendErr
	full       bool // the queue takes nothing
	checkErr   error
	openErr    error
	approvedEv *authorizer.Evaluation // what the rules answer when approved is true; nil means ev
	fit        authorizer.Fit         // what Find sees
	findErr    error
	consumeErr error  // Consume's answer, the first time only
	onConsume  func() // runs inside Consume

	calls    []string
	approved []bool // Evaluate's argument, call by call
	rows     []decisionlog.Record
	queued   []decisionlog.Record
	opened   []authorizer.Opening
	consumed uuid.UUID
}

func (f *fake) Current(time.Time) (authorizer.Ruleset, bool) { return f, !f.none }
func (f *fake) ApplyID() uuid.UUID                           { return apply }
func (f *fake) BuiltAt() time.Time                           { return time.Time{} }

func (f *fake) Evaluate(_ policy.Request, approved bool) authorizer.Evaluation {
	f.calls, f.approved = append(f.calls, "evaluate"), append(f.approved, approved)
	ev := f.ev
	if approved && f.approvedEv != nil {
		ev = *f.approvedEv
	}
	ev.Decision.ID, ev.Decision.ApplyID = uuid.Must(uuid.NewV7()), apply
	return ev
}

func (f *fake) Append(_ context.Context, rec decisionlog.Record, before func(pgx.Tx, decisionlog.Resolved) error) error {
	f.calls = append(f.calls, "append")
	if before != nil {
		if err := before(nil, decisionlog.Resolved{}); err != nil {
			return fmt.Errorf("the transaction: %w", err)
		}
	}
	if f.appendErr == nil || f.keep {
		f.rows = append(f.rows, rec)
	}
	return f.appendErr
}

func (f *fake) Enqueue(rec decisionlog.Record) bool {
	f.calls = append(f.calls, "enqueue")
	if !f.full {
		f.queued = append(f.queued, rec)
	}
	return !f.full
}

func (f *fake) Check(context.Context, policy.Token, policy.Request, time.Time) (uuid.UUID, error) {
	f.calls = append(f.calls, "check")
	return approval, f.checkErr
}

func (f *fake) Find(context.Context, policy.Request, time.Time) (authorizer.Fit, error) {
	f.calls = append(f.calls, "find")
	return f.fit, f.findErr
}

func (f *fake) Consume(_ context.Context, _ pgx.Tx, _ decisionlog.Resolved, _ policy.Action, _, decision uuid.UUID, _ time.Time) error {
	f.calls, f.consumed = append(f.calls, "consume"), decision
	if f.onConsume != nil {
		f.onConsume()
	}
	err := f.consumeErr
	f.consumeErr = nil
	return err
}

func (f *fake) Open(_ context.Context, _ pgx.Tx, _ decisionlog.Resolved, o authorizer.Opening) error {
	f.calls, f.opened = append(f.calls, "open"), append(f.opened, o)
	return f.openErr
}

func answer(result policy.Result, code string) authorizer.Evaluation {
	return authorizer.Evaluation{
		Decision:    policy.Decision{Result: result, ReasonCode: code, Reason: "A reason."},
		DataClasses: []policy.DataClass{policy.DataClassPII},
		Approvers:   "housing-managers", Expires: 4 * time.Hour,
	}
}

func allowed() authorizer.Evaluation { return answer(policy.ResultAllow, policy.ReasonAllowed) }
func denied() authorizer.Evaluation  { return answer(policy.ResultDeny, policy.ReasonNoPermit) }

// notAGate is a pending answer whose winning rule isn't a gate, so the
// ruleset found no approvers or expiry for it.
func notAGate() authorizer.Evaluation {
	ev := gated()
	ev.Approvers, ev.Expires = "", 0
	return ev
}

// gatedBy is a pending answer under a second gate, with its own approvers.
func gatedBy(approvers string, expires time.Duration) *authorizer.Evaluation {
	ev := gated()
	ev.Approvers, ev.Expires = approvers, expires
	return &ev
}
func gated() authorizer.Evaluation {
	return answer(policy.ResultPending, policy.ReasonApprovalRequired)
}

// bare is the deny that goes with an error, when nothing was decided.
func bare(code string) policy.Decision {
	return policy.Decision{Result: policy.ResultDeny, ReasonCode: code}
}

// gateway is a valid request that carries a subject, a ref and a finding, so a
// log capture can look for each.
func gateway() policy.Request {
	return policy.Request{
		EntryPoint: policy.EntryPointGateway, Kind: policy.KindDecision, Identification: policy.IdentificationSigned,
		Actor:      policy.Principal{Type: policy.PrincipalAgent, Issuer: "urn:test:agents", Subject: "agent-subject-0004"},
		OnBehalfOf: &policy.Principal{Type: policy.PrincipalPerson, Issuer: "urn:test:people", Subject: "person-subject-0001"},
		Action:     policy.ActionInvoke, Resource: &policy.Resource{Type: policy.ResourceModel, Key: "model-x"},
		Refs:     map[string]string{"correlation_id": "correlation-0001"},
		Findings: map[string]any{"recipient_domains": []any{"example.com"}},
	}
}

func hook() policy.Request {
	r := gateway()
	r.EntryPoint, r.Identification = policy.EntryPointHook, policy.IdentificationAsserted
	return r
}

func connect() policy.Request {
	r := gateway()
	r.EntryPoint, r.Kind, r.Identification = policy.EntryPointConnect, policy.KindObservation, policy.IdentificationObserved
	return r
}

func withToken() policy.Request {
	r := gateway()
	r.ApprovalToken = "tok-0001"
	return r
}

type outcome struct {
	d   policy.Decision
	err error
	log string
}

// event is the first log line with that msg, or nil.
func (o outcome) event(msg string) map[string]any {
	for line := range strings.Lines(o.log) {
		var e map[string]any
		if json.Unmarshal([]byte(line), &e) == nil && e["msg"] == msg {
			return e
		}
	}
	return nil
}

// decide runs r through a Service whose every seam is f, after edit. Its clock
// moves 5 ms each time it's read.
func decide(ctx context.Context, f *fake, r policy.Request, edit ...func(*authorizer.Config)) outcome {
	var out bytes.Buffer
	now := time.Date(2026, 11, 20, 9, 30, 0, 0, time.UTC)
	c := authorizer.Config{
		Rules: f, Log: f, Deferred: f, Approvals: f, Logger: slog.New(slog.NewJSONHandler(&out, nil)),
		Now: func() time.Time { now = now.Add(5 * time.Millisecond); return now },
	}
	for _, e := range edit {
		if e != nil {
			e(&c)
		}
	}
	d, err := authorizer.New(c).Decide(ctx, r)
	return outcome{d, err, out.String()}
}

func noApprovals(c *authorizer.Config) { c.Approvals = nil }

func ptr[T any](v T) *T { return &v }

func TestDecide(t *testing.T) {
	t.Run("a row is written before the answer", func(t *testing.T) {
		f := &fake{ev: allowed()}
		got := decide(t.Context(), f, gateway())
		if got.err != nil || len(f.rows) != 1 || strings.Join(f.calls, " ") != "evaluate append" {
			t.Fatalf("got %v after %v, with %d rows", got.err, f.calls, len(f.rows))
		}
		row := f.rows[0]
		at := time.Date(2026, 11, 20, 9, 30, 0, int(10*time.Millisecond), time.UTC)
		if !reflect.DeepEqual(row.Decision, got.d) || got.d.ApplyID != apply || !row.At.Equal(at) ||
			row.Latency != 10*time.Millisecond || !reflect.DeepEqual(row.DataClasses, f.ev.DataClasses) {
			t.Errorf("the row is %+v, for the answer %+v", row, got.d)
		}
		e := got.event("authorizer.decided")
		for k, v := range map[string]any{
			"level": "INFO", "decision_id": got.d.ID.String(), "entry_point": "gateway", "kind": "decision", "result": "allow",
			"reason_code": "allowed", "apply_id": apply.String(), "latency_ms": 10.0, "write_ms": 5.0, "queued": false,
		} {
			if e[k] != v {
				t.Errorf("authorizer.decided has %s %v, want %v", k, e[k], v)
			}
		}
	})

	t.Run("a hook row is queued, or written when there's no queue", func(t *testing.T) {
		f := &fake{ev: allowed()}
		got := decide(t.Context(), f, hook())
		if got.err != nil || len(f.queued) != 1 || len(f.rows) != 0 || got.event("authorizer.decided")["queued"] != true {
			t.Errorf("got %v after %v, want the row queued and logged as queued", got.err, f.calls)
		}
		f = &fake{ev: allowed()}
		got = decide(t.Context(), f, hook(), func(c *authorizer.Config) { c.Deferred = nil })
		if got.err != nil || len(f.rows) != 1 {
			t.Errorf("got %v after %v, want the row written", got.err, f.calls)
		}
	})

	t.Run("it can't decide", func(t *testing.T) {
		gone, cancel := context.WithCancel(t.Context())
		cancel()
		noRules := func(c *authorizer.Config) { c.Rules = nil }
		noLog := func(c *authorizer.Config) { c.Log = nil }
		for name, c := range map[string]struct {
			f     *fake
			r     policy.Request
			edit  func(*authorizer.Config)
			ctx   context.Context
			cause string
			calls string
			kept  int // rows the log still holds
			code  any // the SQLSTATE logged, or nil for none
		}{
			"no rules configured":              {f: &fake{}, r: gateway(), edit: noRules, cause: "no_ruleset"},
			"no ruleset in force":              {f: &fake{none: true}, r: gateway(), cause: "no_ruleset"},
			"a token and no rules":             {f: &fake{none: true, checkErr: authorizer.ErrTokenInvalid}, r: withToken(), cause: "no_ruleset"},
			"no log":                           {f: &fake{ev: allowed()}, r: gateway(), edit: noLog, cause: "write_failed"},
			"a gateway row it can't write":     {f: &fake{ev: allowed(), appendErr: errDown}, r: gateway(), cause: "write_failed", calls: "evaluate append"},
			"a Connect row it can't write":     {f: &fake{ev: allowed(), appendErr: errDown}, r: connect(), cause: "write_failed", calls: "evaluate append"},
			"a write that commits, and fails":  {f: &fake{ev: allowed(), appendErr: errDown, keep: true}, r: gateway(), cause: "write_failed", calls: "evaluate append", kept: 1},
			"a write that times out":           {f: &fake{ev: allowed(), appendErr: errTimedOut}, r: gateway(), cause: "write_failed", calls: "evaluate append", code: "57014"},
			"a full queue":                     {f: &fake{ev: allowed(), full: true}, r: hook(), cause: "queue_full", calls: "evaluate enqueue"},
			"a gate and nothing that opens":    {f: &fake{ev: gated()}, r: gateway(), edit: noApprovals, cause: "no_approvals", calls: "evaluate"},
			"a token and nothing that checks":  {f: &fake{ev: allowed()}, r: withToken(), edit: noApprovals, cause: "no_approvals"},
			"a token check that fails":         {f: &fake{checkErr: errDown}, r: withToken(), cause: "approval_failed", calls: "check"},
			"finding a fit fails":              {f: &fake{ev: gated(), findErr: errDown}, r: gateway(), cause: "approval_failed", calls: "evaluate find"},
			"opening the approval fails":       {f: &fake{ev: gated(), openErr: errDown}, r: gateway(), cause: "write_failed", calls: "evaluate find append open"},
			"nobody left to decide":            {f: &fake{ev: gated(), openErr: authorizer.ErrNoApprovers}, r: gateway(), cause: "no_approvers", calls: "evaluate find append open"},
			"a pending rule that isn't a gate": {f: &fake{ev: notAGate()}, r: gateway(), cause: "no_gate", calls: "evaluate"},
			"the caller gives up":              {f: &fake{ev: allowed()}, r: gateway(), ctx: gone, cause: "cancelled", calls: "evaluate"},
			"the caller gives up at a gate":    {f: &fake{ev: gated()}, r: gateway(), ctx: gone, cause: "cancelled", calls: "evaluate"},
		} {
			if c.ctx == nil {
				c.ctx = t.Context()
			}
			got := decide(c.ctx, c.f, c.r, c.edit)
			if !errors.Is(got.err, authorizer.ErrUnavailable) || errors.Is(got.err, policy.ErrInvalid) ||
				!reflect.DeepEqual(got.d, bare(policy.ReasonUnavailable)) {
				t.Errorf("%s: got %+v and %v, want a bare deny and ErrUnavailable", name, got.d, got.err)
			}
			if calls := strings.Join(c.f.calls, " "); calls != c.calls || len(c.f.rows) != c.kept || len(c.f.queued) != 0 {
				t.Errorf("%s: called %q and kept %d rows, want %q and %d", name, calls, len(c.f.rows), c.calls, c.kept)
			}
			if e := got.event("authorizer.unavailable"); e["cause"] != c.cause || e["sqlstate"] != c.code || e["error"] != nil || e["level"] != "ERROR" || got.event("authorizer.decided") != nil {
				t.Errorf("%s: logged %v, want cause %s, SQLSTATE %v, no error text and no decision", name, e, c.cause, c.code)
			}
		}
	})

	t.Run("a gate opens its approval inside the row's write", func(t *testing.T) {
		f := &fake{ev: gated()}
		got := decide(t.Context(), f, gateway())
		if got.err != nil || strings.Join(f.calls, " ") != "evaluate find append open" {
			t.Fatalf("got %v after %v", got.err, f.calls)
		}
		o := f.opened[0]
		if got.d.ApprovalID == uuid.Nil || o.ID != got.d.ApprovalID || f.rows[0].Decision.ApprovalID != o.ID {
			t.Errorf("answered approval %s, opened %s, recorded %s, want one id", got.d.ApprovalID, o.ID, f.rows[0].Decision.ApprovalID)
		}
		if o.Approvers != "housing-managers" || o.Expires != 4*time.Hour || o.Decision.ID != got.d.ID ||
			o.Action != policy.ActionInvoke || !o.At.Equal(f.rows[0].At) {
			t.Errorf("opened %+v, want the gate's approvers and expiry for decision %s at the row's time", o, got.d.ID)
		}
	})

	t.Run("the row's write fails", func(t *testing.T) {
		f := &fake{ev: gated(), appendErr: errDown}
		got := decide(t.Context(), f, gateway())
		if !errors.Is(got.err, authorizer.ErrUnavailable) || strings.Join(f.calls, " ") != "evaluate find append open" {
			t.Errorf("got %v after %v, want unavailable, with Open only inside the write", got.err, f.calls)
		}
	})

	t.Run("a named retry is allowed, and uses its token in the row's write", func(t *testing.T) {
		f := &fake{ev: allowed()}
		got := decide(t.Context(), f, withToken())
		if got.err != nil || strings.Join(f.calls, " ") != "check evaluate append consume" || !reflect.DeepEqual(f.approved, []bool{true}) {
			t.Fatalf("got %v after %v, evaluated with approved %v", got.err, f.calls, f.approved)
		}
		if f.consumed != got.d.ID || got.d.ApprovalID != approval || f.rows[0].Decision.ApprovalID != approval {
			t.Errorf("consumed by %s, answered approval %s", f.consumed, got.d.ApprovalID)
		}
		if e := got.event("authorizer.decided"); e["approved"] != "named" || e["approval_id"] != approval.String() {
			t.Errorf("authorizer.decided is %v, want approved named and the approval id", e)
		}
	})

	t.Run("a token it refuses", func(t *testing.T) {
		f := &fake{ev: allowed(), checkErr: authorizer.ErrTokenInvalid}
		got := decide(t.Context(), f, withToken())
		want := policy.Decision{ID: got.d.ID, Result: policy.ResultDeny, ReasonCode: policy.ReasonApprovalInvalid, Reason: got.d.Reason, ApplyID: apply}
		if got.err != nil || strings.Join(f.calls, " ") != "check append" || got.d.ID == uuid.Nil ||
			!reflect.DeepEqual(got.d, want) || !reflect.DeepEqual(f.rows[0].Decision, want) {
			t.Errorf("got %+v and %v after %v, want a recorded approval_invalid", got.d, got.err, f.calls)
		}
	})

	t.Run("an approved request that's still denied", func(t *testing.T) {
		f := &fake{ev: denied()}
		got := decide(t.Context(), f, withToken())
		if got.err != nil || got.d.Result != policy.ResultDeny || got.d.ApprovalID != uuid.Nil || strings.Join(f.calls, " ") != "check evaluate append" {
			t.Errorf("got %+v and %v after %v, want the deny, with Consume not called", got.d, got.err, f.calls)
		}
	})

	t.Run("one fits", func(t *testing.T) {
		f := &fake{ev: gated(), approvedEv: ptr(allowed()), fit: authorizer.Fit{Approved: 1, Approval: approval}}
		got := decide(t.Context(), f, gateway())
		if got.err != nil || strings.Join(f.calls, " ") != "evaluate find evaluate append consume" || !reflect.DeepEqual(f.approved, []bool{false, true}) {
			t.Fatalf("got %v after %v, evaluated with approved %v", got.err, f.calls, f.approved)
		}
		if got.d.Result != policy.ResultAllow || got.d.ApprovalID != approval || f.consumed != got.d.ID {
			t.Errorf("got %+v, consumed by %s, want an allow that used the approval", got.d, f.consumed)
		}
		if e := got.event("authorizer.decided"); e["approved"] != "matched" {
			t.Errorf("authorizer.decided is %v, want approved matched", e)
		}
	})

	t.Run("one fits, and the approved evaluation denies", func(t *testing.T) {
		f := &fake{ev: gated(), approvedEv: ptr(denied()), fit: authorizer.Fit{Approved: 1, Approval: approval}}
		got := decide(t.Context(), f, gateway())
		if got.err != nil || got.d.Result != policy.ResultDeny || got.d.ReasonCode != policy.ReasonNoPermit ||
			strings.Join(f.calls, " ") != "evaluate find evaluate append" || got.d.ApprovalID != uuid.Nil {
			t.Errorf("got %+v and %v after %v, want the recorded deny, with neither Consume nor Open", got.d, got.err, f.calls)
		}
		if e := got.event("authorizer.decided"); e["approved"] != "matched" {
			t.Errorf("authorizer.decided is %v, want approved matched", e)
		}
	})

	t.Run("one fits, and a second gate still holds it", func(t *testing.T) {
		f := &fake{ev: gated(), approvedEv: gatedBy("auditors", time.Hour), fit: authorizer.Fit{Approved: 1, Approval: approval}}
		got := decide(t.Context(), f, gateway())
		if got.err != nil || got.d.Result != policy.ResultPending || strings.Join(f.calls, " ") != "evaluate find evaluate append open" {
			t.Fatalf("got %+v and %v after %v, want pending, Find once and Open once", got.d, got.err, f.calls)
		}
		if o := f.opened[0]; o.Approvers != "auditors" || o.Expires != time.Hour || got.d.ApprovalID != o.ID {
			t.Errorf("opened %+v, want gate B's approvers and expiry", o)
		}
	})

	t.Run("two fit, and one is waiting", func(t *testing.T) {
		waiting := uuid.Must(uuid.NewV7())
		f := &fake{ev: gated(), fit: authorizer.Fit{Approved: 2, Waiting: waiting}}
		got := decide(t.Context(), f, gateway())
		if got.err != nil || got.d.Result != policy.ResultPending || got.d.ApprovalID != waiting ||
			f.rows[0].Decision.ApprovalID != waiting || strings.Join(f.calls, " ") != "evaluate find append" {
			t.Errorf("got %+v and %v after %v, want pending with the waiting approval and nothing opened", got.d, got.err, f.calls)
		}
		if e := got.event("authorizer.approval_ambiguous"); e["fits"] != 2.0 {
			t.Errorf("authorizer.approval_ambiguous is %v, want fits 2", e)
		}
		if e := got.event("authorizer.approval_reused"); e["decision_id"] != got.d.ID.String() || e["approval_id"] != waiting.String() {
			t.Errorf("authorizer.approval_reused is %v, want this decision and the waiting approval", e)
		}
	})

	t.Run("none fits, and none is waiting", func(t *testing.T) {
		f := &fake{ev: gated()}
		got := decide(t.Context(), f, gateway())
		if got.err != nil || len(f.opened) != 1 || got.event("authorizer.approval_ambiguous") != nil || got.event("authorizer.approval_reused") != nil {
			t.Errorf("got %v after %v, want an approval opened and neither line", got.err, f.calls)
		}
	})

	t.Run("a named retry loses its race", func(t *testing.T) {
		f := &fake{ev: allowed(), consumeErr: fmt.Errorf("approvals: %w", authorizer.ErrTokenInvalid)}
		got := decide(t.Context(), f, withToken())
		if got.err != nil || got.d.ReasonCode != policy.ReasonApprovalInvalid || len(f.rows) != 1 || f.rows[0].Decision.ID != got.d.ID ||
			strings.Join(f.calls, " ") != "check evaluate append consume append" || f.consumed == got.d.ID {
			t.Fatalf("got %+v and %v after %v, want a second write recording approval_invalid under a new id", got.d, got.err, f.calls)
		}
		if e := got.event("authorizer.approval_raced"); e["named"] != true || e["decision_id"] != f.consumed.String() {
			t.Errorf("authorizer.approval_raced is %v, want named, for the allow that lost", e)
		}
		if e := got.event("authorizer.decided"); e["approved"] != nil {
			t.Errorf("authorizer.decided is %v, want no approved", e)
		}
	})

	t.Run("a matched retry loses its race", func(t *testing.T) {
		f := &fake{ev: gated(), approvedEv: ptr(allowed()), fit: authorizer.Fit{Approved: 1, Approval: approval},
			consumeErr: authorizer.ErrTokenInvalid}
		got := decide(t.Context(), f, gateway())
		if got.err != nil || got.d.Result != policy.ResultPending || got.d.ID == f.consumed ||
			strings.Join(f.calls, " ") != "evaluate find evaluate append consume append open" {
			t.Fatalf("got %+v and %v after %v, want pending again with a new approval", got.d, got.err, f.calls)
		}
		if o := f.opened[0]; o.Approvers != "housing-managers" || o.Expires != 4*time.Hour || got.d.ApprovalID != o.ID ||
			o.Decision.ID != got.d.ID || f.rows[0].Decision.ID != got.d.ID {
			t.Errorf("opened %+v for row %s, want the first gate's approvers and expiry, for the row it wrote", o, f.rows[0].Decision.ID)
		}
		if e := got.event("authorizer.approval_raced"); e["named"] != false {
			t.Errorf("authorizer.approval_raced is %v, want named false", e)
		}
	})

	t.Run("the caller gives up before the second write", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		f := &fake{ev: allowed(), consumeErr: authorizer.ErrTokenInvalid, onConsume: cancel}
		got := decide(ctx, f, withToken())
		if !errors.Is(got.err, authorizer.ErrUnavailable) || got.event("authorizer.unavailable")["cause"] != "cancelled" ||
			strings.Join(f.calls, " ") != "check evaluate append consume" {
			t.Errorf("got %v after %v, want unavailable with cause cancelled, and one write", got.err, f.calls)
		}
	})

	t.Run("pending on the hook and Connect opens nothing", func(t *testing.T) {
		for name, r := range map[string]policy.Request{"the hook": hook(), "Connect": connect()} {
			f := &fake{ev: gated()}
			got := decide(t.Context(), f, r)
			recs := append(f.rows, f.queued...)
			if got.err != nil || got.d.Result != policy.ResultPending || got.d.ApprovalID != uuid.Nil || len(f.opened) != 0 ||
				len(recs) != 1 || recs[0].Decision.ApprovalID != uuid.Nil {
				t.Errorf("%s: got %+v and %v after %v, want a recorded pending with no approval", name, got.d, got.err, f.calls)
			}
		}
	})

	t.Run("a request the contract refuses", func(t *testing.T) {
		f, r := &fake{ev: allowed()}, gateway()
		r.Actor.Subject = ""
		got := decide(t.Context(), f, r)
		if !errors.Is(got.err, policy.ErrInvalid) || !reflect.DeepEqual(got.d, bare(policy.ReasonInvalidRequest)) {
			t.Errorf("got %+v and %v, want a bare deny and ErrInvalid", got.d, got.err)
		}
		if e := got.event("authorizer.refused"); len(f.calls) != 0 || e["level"] != "WARN" || e["error"] != got.err.Error() {
			t.Errorf("called %v and logged %v, want nothing called and the refusal logged", f.calls, e)
		}
	})
}
