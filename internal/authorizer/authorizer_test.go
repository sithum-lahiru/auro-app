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
	none      bool                  // no ruleset is in force
	ev        authorizer.Evaluation // what the rules answer
	appendErr error
	keep      bool // Append writes the row, then returns appendErr
	full      bool // the queue takes nothing
	checkErr  error
	openErr   error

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
	ev.Decision.ID, ev.Decision.ApplyID = uuid.Must(uuid.NewV7()), apply
	return ev
}

func (f *fake) Append(_ context.Context, rec decisionlog.Record, before func(pgx.Tx) error) error {
	f.calls = append(f.calls, "append")
	if before != nil {
		if err := before(nil); err != nil {
			return err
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

func (f *fake) Check(context.Context, policy.Token, policy.Request) (uuid.UUID, error) {
	f.calls = append(f.calls, "check")
	return approval, f.checkErr
}

func (f *fake) Consume(_ context.Context, _ pgx.Tx, _ policy.Token, decision uuid.UUID) error {
	f.calls, f.consumed = append(f.calls, "consume"), decision
	return nil
}

func (f *fake) Open(_ context.Context, o authorizer.Opening) (uuid.UUID, error) {
	f.calls, f.opened = append(f.calls, "open"), append(f.opened, o)
	return approval, f.openErr
}

func answer(result policy.Result, code string) authorizer.Evaluation {
	return authorizer.Evaluation{
		Decision:    policy.Decision{Result: result, ReasonCode: code, Reason: "A reason."},
		DataClasses: []policy.DataClass{policy.DataClassPII},
		Approvers:   "housing-managers", Expires: 4 * time.Hour,
	}
}

func allowed() authorizer.Evaluation { return answer(policy.ResultAllow, policy.ReasonAllowed) }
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
			"no rules configured":             {f: &fake{}, r: gateway(), edit: noRules, cause: "no_ruleset"},
			"no ruleset in force":             {f: &fake{none: true}, r: gateway(), cause: "no_ruleset"},
			"a token and no rules":            {f: &fake{none: true, checkErr: authorizer.ErrTokenInvalid}, r: withToken(), cause: "no_ruleset"},
			"no log":                          {f: &fake{ev: allowed()}, r: gateway(), edit: noLog, cause: "write_failed"},
			"a gateway row it can't write":    {f: &fake{ev: allowed(), appendErr: errDown}, r: gateway(), cause: "write_failed", calls: "evaluate append"},
			"a Connect row it can't write":    {f: &fake{ev: allowed(), appendErr: errDown}, r: connect(), cause: "write_failed", calls: "evaluate append"},
			"a write that commits, and fails": {f: &fake{ev: allowed(), appendErr: errDown, keep: true}, r: gateway(), cause: "write_failed", calls: "evaluate append", kept: 1},
			"a write that times out":          {f: &fake{ev: allowed(), appendErr: errTimedOut}, r: gateway(), cause: "write_failed", calls: "evaluate append", code: "57014"},
			"a full queue":                    {f: &fake{ev: allowed(), full: true}, r: hook(), cause: "queue_full", calls: "evaluate enqueue"},
			"a gate and nothing that opens":   {f: &fake{ev: gated()}, r: gateway(), edit: noApprovals, cause: "no_approvals", calls: "evaluate"},
			"a token and nothing that checks": {f: &fake{ev: allowed()}, r: withToken(), edit: noApprovals, cause: "no_approvals"},
			"a token check that fails":        {f: &fake{checkErr: errDown}, r: withToken(), cause: "approval_failed", calls: "check"},
			"opening the approval fails":      {f: &fake{ev: gated(), openErr: errDown}, r: gateway(), cause: "approval_failed", calls: "evaluate open"},
			"the caller gives up":             {f: &fake{ev: allowed()}, r: gateway(), ctx: gone, cause: "cancelled", calls: "evaluate"},
			"the caller gives up at a gate":   {f: &fake{ev: gated()}, r: gateway(), ctx: gone, cause: "cancelled", calls: "evaluate"},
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

	t.Run("approvals, with a fake behind them", func(t *testing.T) {
		f := &fake{ev: gated()}
		got := decide(t.Context(), f, gateway())
		if got.err != nil || strings.Join(f.calls, " ") != "evaluate open append" || got.d.ApprovalID != approval || f.rows[0].Decision.ApprovalID != approval {
			t.Fatalf("a gate: got %v after %v, with approval %s", got.err, f.calls, got.d.ApprovalID)
		}
		if o := f.opened[0]; o.Approvers != "housing-managers" || o.Expires != 4*time.Hour || o.Decision.ID != got.d.ID {
			t.Errorf("a gate: opened %+v, want the gate's approvers and expiry for decision %s", o, got.d.ID)
		}

		f = &fake{ev: allowed()}
		got = decide(t.Context(), f, withToken())
		if got.err != nil || strings.Join(f.calls, " ") != "check evaluate append consume" || !reflect.DeepEqual(f.approved, []bool{true}) {
			t.Fatalf("a token it accepts: got %v after %v, evaluated with approved %v", got.err, f.calls, f.approved)
		}
		if f.consumed != got.d.ID || f.rows[0].Decision.ApprovalID != approval {
			t.Errorf("a token it accepts: consumed by %s with approval %s on the row", f.consumed, f.rows[0].Decision.ApprovalID)
		}

		f = &fake{ev: allowed(), checkErr: authorizer.ErrTokenInvalid}
		got = decide(t.Context(), f, withToken())
		want := policy.Decision{ID: got.d.ID, Result: policy.ResultDeny, ReasonCode: policy.ReasonApprovalInvalid, Reason: got.d.Reason, ApplyID: apply}
		if got.err != nil || strings.Join(f.calls, " ") != "check append" || got.d.ID == uuid.Nil ||
			!reflect.DeepEqual(got.d, want) || !reflect.DeepEqual(f.rows[0].Decision, want) {
			t.Errorf("a token it refuses: got %+v and %v after %v, want a recorded approval_invalid", got.d, got.err, f.calls)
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
