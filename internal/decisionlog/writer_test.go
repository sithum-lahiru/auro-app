package decisionlog_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
	"github.com/Type-B-Digital/auro/internal/decisionlog"
	"github.com/Type-B-Digital/auro/internal/policy"
)

const (
	agents  = "urn:test:agents"
	people  = "urn:test:people"
	policy1 = "privacy-act-starter"
)

// seeded is one of the Northwind seed's fixed ids, 5eedTT00-..., where TT is
// the table: 01 principal, 04 resource, 07 rule, 08 policy, 0b apply and 0d
// interaction.
func seeded(table string, n int) string {
	return fmt.Sprintf("5eed%s00-0000-4000-8000-%012d", table, n)
}

func exec(t *testing.T, d *dbtest.DB, sql string, args ...any) {
	t.Helper()
	if _, err := d.Pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

// setup seeds a database, gives the seed's agents and one person an identity,
// because the seed gives agents none, and adds one tool. The writer runs as
// auro_authorizer, so its grants and row-level security apply.
func setup(t *testing.T) (d *dbtest.DB, w *decisionlog.Writer, tool uuid.UUID) {
	t.Helper()
	d = dbtest.New(t)
	d.Seed(t)
	for _, id := range [][3]string{
		{agents, "agent-subject-0004", "intake-agent"},
		{agents, "agent-subject-0005", "applicant-helper"},
		{agents, "agent-subject-0006", "m365-copilot"},
		{people, "person-subject-0001", "maya.chen"},
	} {
		exec(t, d, `
			INSERT INTO registry.principal_identity (id, principal_id, issuer, subject, kind, source, created_at)
			SELECT gen_random_uuid(), p.id, $1::text, $2::text, 'vendor', 'seeded', now()
			FROM registry.principal p WHERE p.key = $3::text`, id[0], id[1], id[2])
	}
	// The seed's case-system update_case tool (AURO-107).
	tool = uuid.MustParse("5eed0400-0000-4000-8000-00000000000a")
	return d, decisionlog.NewWriter(d.PoolAs(t, "auro_authorizer")), tool
}

// row reads a decision's row as the owner, as JSON text and decoded. ok is
// false when the log holds no such row.
func row(t *testing.T, d *dbtest.DB, id uuid.UUID) (text string, cols map[string]any, ok bool) {
	t.Helper()
	err := d.Pool.QueryRow(t.Context(), `SELECT to_jsonb(d)::text FROM decisions.decision d WHERE d.id = $1`, id).Scan(&text)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, false
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(text), &cols); err != nil {
		t.Fatal(err)
	}
	return text, cols, true
}

// check compares every column of a decision's row with want. want leaves out
// id, seq and at, and a column it doesn't name must be null, or false for
// failure, so a column added later fails here until a test names it.
func check(t *testing.T, d *dbtest.DB, rec decisionlog.Record, want map[string]any) string {
	t.Helper()
	text, got, ok := row(t, d, rec.Decision.ID)
	if !ok {
		t.Fatal("the log holds no row for the decision")
	}
	if seq, _ := got["seq"].(float64); seq < 1 {
		t.Errorf("seq is %v, want a number from the sequence", got["seq"])
	}
	at, err := time.Parse(time.RFC3339Nano, fmt.Sprint(got["at"]))
	if err != nil || !at.Equal(rec.At) {
		t.Errorf("at is %v, want %v", got["at"], rec.At)
	}
	all := map[string]any{"id": rec.Decision.ID.String(), "seq": got["seq"], "at": got["at"], "failure": false}
	maps.Copy(all, want)
	for col, v := range got {
		if !reflect.DeepEqual(v, all[col]) {
			t.Errorf("%s is %v, want %v", col, v, all[col])
		}
	}
	for col := range all {
		if _, ok := got[col]; !ok {
			t.Errorf("the row has no column %s", col)
		}
	}
	return text
}

func TestAppend(t *testing.T) {
	d, w, tool := setup(t)
	at := time.Date(2026, 11, 20, 9, 30, 0, 0, time.UTC)
	apply := uuid.MustParse(seeded("0b", 1))
	maya := &policy.Principal{Type: policy.PrincipalPerson, Issuer: people, Subject: "person-subject-0001"}
	export := policy.Match{Rule: "no-pii-export-by-vendor-agents", Policy: policy1, Effect: policy.EffectDeny}

	// hook is scene 2: a vendor agent, acting for a person, exports personal
	// information. Later cases change it.
	hook := func() decisionlog.Record {
		return decisionlog.Record{
			At: at,
			Request: policy.Request{
				EntryPoint: policy.EntryPointHook, Kind: policy.KindDecision, Identification: policy.IdentificationAsserted,
				Actor:      policy.Principal{Type: policy.PrincipalVendorAgent, Issuer: agents, Subject: "agent-subject-0005"},
				OnBehalfOf: maya, Action: policy.ActionExport,
				Resource: &policy.Resource{Type: policy.ResourceDataSource, Key: "applicant-files"},
				Refs:     map[string]string{"correlation_id": "correlation-0001"},
				Findings: map[string]any{"recipient_domains": []any{"example.com"}},
				TraceID:  "4bf92f3577b34da6a3ce929d0e0e4736",
			},
			Decision: policy.Decision{
				ID: uuid.Must(uuid.NewV7()), Result: policy.ResultDeny, ReasonCode: policy.ReasonForbidden,
				Reason:  "Blocked by no-pii-export-by-vendor-agents in the Privacy Act starter.",
				Winning: export, Matched: []policy.Match{export}, ApplyID: apply,
			},
			DataClasses: []policy.DataClass{policy.DataClassPII},
			Latency:     7 * time.Millisecond,
		}
	}
	write := func(t *testing.T, rec decisionlog.Record) {
		t.Helper()
		if err := w.Append(t.Context(), rec, nil); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("a hook record", func(t *testing.T) {
		rec := hook()
		write(t, rec)
		check(t, d, rec, map[string]any{
			"entry_point": "hook", "kind": "decision", "identification": "asserted", "action": "export",
			"actor_id": seeded("01", 5), "on_behalf_of_id": seeded("01", 1), "resource_id": seeded("04", 3),
			"data_classes": []any{"pii"}, "result": "deny", "reason": rec.Decision.Reason, "reason_code": "forbidden",
			"winning_rule_id": seeded("07", 3), "winning_policy_id": seeded("08", 1),
			"matched": []any{map[string]any{
				"rule_id": seeded("07", 3), "policy_id": seeded("08", 1), "effect": "deny", "on_behalf_of": false,
			}},
			"apply_id": apply.String(), "trace_id": rec.Request.TraceID, "latency_ms": float64(7),
			"refs":     map[string]any{"correlation_id": "correlation-0001"},
			"findings": map[string]any{"recipient_domains": []any{"example.com"}},
		})
	})

	t.Run("a Connect record", func(t *testing.T) {
		rec := hook()
		r := &rec.Request
		r.EntryPoint, r.Kind, r.Identification = policy.EntryPointConnect, policy.KindObservation, policy.IdentificationObserved
		r.Actor.Subject, r.Action, r.Resource = "agent-subject-0006", policy.ActionRead, nil
		r.Refs, r.Findings, r.TraceID = nil, nil, ""
		r.InteractionID, r.SupersedesID = uuid.MustParse(seeded("0d", 1)), uuid.Must(uuid.NewV7())
		rec.Decision.ReasonCode, rec.Decision.Reason = policy.ReasonUnknownResource, "Unknown resource."
		rec.Decision.Winning, rec.Decision.Matched = policy.Match{}, nil
		rec.DataClasses, rec.Latency = nil, 0
		write(t, rec)
		check(t, d, rec, map[string]any{
			"entry_point": "connect", "kind": "observation", "identification": "observed", "action": "read",
			"actor_id": seeded("01", 6), "on_behalf_of_id": seeded("01", 1),
			"data_classes": []any{}, "result": "deny", "reason": "Unknown resource.", "reason_code": "unknown_resource",
			"matched": []any{}, "apply_id": apply.String(), "latency_ms": float64(0),
			"interaction_id": seeded("0d", 1), "supersedes_id": r.SupersedesID.String(),
			"refs": map[string]any{}, "findings": map[string]any{},
		})
	})

	t.Run("a gateway record, and no token in any column", func(t *testing.T) {
		rec := hook()
		r := &rec.Request
		r.EntryPoint, r.Identification, r.OnBehalfOf = policy.EntryPointGateway, policy.IdentificationSigned, nil
		r.Actor = policy.Principal{Type: policy.PrincipalAgent, Issuer: agents, Subject: "agent-subject-0004"}
		r.Action, r.Resource = policy.ActionInvoke, &policy.Resource{Type: policy.ResourceModel, Key: "model-x"}
		r.ApprovalToken, r.Refs, r.Findings = "tok-0001", nil, nil
		route := policy.Match{Rule: "pii-to-approved-model", Policy: policy1, Effect: policy.EffectRoute, OnBehalfOf: true}
		rec.Decision.Result, rec.Decision.ReasonCode, rec.Decision.RoutedTo = policy.ResultAllow, policy.ReasonRouted, "model-y"
		rec.Decision.Winning = route
		rec.Decision.Matched = []policy.Match{{Rule: "model-approval", Policy: policy1, Effect: policy.EffectAllow}, route}
		write(t, rec)
		text := check(t, d, rec, map[string]any{
			"entry_point": "gateway", "kind": "decision", "identification": "signed", "action": "invoke",
			"actor_id": seeded("01", 4), "resource_id": seeded("04", 1), "routed_to_id": seeded("04", 2),
			"data_classes": []any{"pii"}, "result": "allow", "reason": rec.Decision.Reason, "reason_code": "routed",
			"winning_rule_id": seeded("07", 2), "winning_policy_id": seeded("08", 1),
			"matched": []any{
				map[string]any{"rule_id": seeded("07", 1), "policy_id": seeded("08", 1), "effect": "allow", "on_behalf_of": false},
				map[string]any{"rule_id": seeded("07", 2), "policy_id": seeded("08", 1), "effect": "route", "on_behalf_of": true},
			},
			"apply_id": apply.String(), "trace_id": r.TraceID, "latency_ms": float64(7),
			"refs": map[string]any{}, "findings": map[string]any{},
		})
		if strings.Contains(text, "tok-0001") {
			t.Error("the row holds the approval token")
		}
	})

	t.Run("an unknown resource, and a tool by its connector's names", func(t *testing.T) {
		for res, want := range map[policy.Resource]any{
			{Type: policy.ResourceTool, Tool: policy.Tool{Connector: "case-system", Name: "update_case"}}: tool.String(),
			{Type: policy.ResourceDataSource, Key: "shadow-db"}:                                           nil,
			// A gateway call can name any key as its model. One held under
			// another type is unknown too (#185, S1).
			{Type: policy.ResourceModel, Key: "applicant-files"}: nil,
		} {
			rec := hook()
			rec.Request.Resource = &res
			write(t, rec)
			if _, got, ok := row(t, d, rec.Decision.ID); !ok || got["resource_id"] != want {
				t.Errorf("%+v: the row is there: %t, with resource_id %v, want %v", res, ok, got["resource_id"], want)
			}
		}
	})

	t.Run("an actor and a person nobody holds", func(t *testing.T) {
		// seen is who a row names, and how the registry holds each: its type, its
		// source and its identity's kind and source, the actor before the person.
		seen := func(id uuid.UUID) (actor, person, held string) {
			t.Helper()
			err := d.Pool.QueryRow(t.Context(), `
				SELECT d.actor_id::text, COALESCE(d.on_behalf_of_id::text, ''),
				       concat_ws(' ', a.type, a.source, ai.kind, ai.source, 'for', p.type, p.source, pi.kind, pi.source)
				FROM decisions.decision d
				JOIN registry.principal a ON a.id = d.actor_id
				JOIN registry.principal_identity ai ON ai.principal_id = a.id
				LEFT JOIN registry.principal p ON p.id = d.on_behalf_of_id
				LEFT JOIN registry.principal_identity pi ON pi.principal_id = p.id
				WHERE d.id = $1`, id).Scan(&actor, &person, &held)
			if err != nil {
				t.Fatal(err)
			}
			return actor, person, held
		}
		fresh := func() decisionlog.Record {
			rec := hook()
			rec.Request.Actor.Subject = "agent-subject-0099"
			rec.Request.OnBehalfOf = &policy.Principal{Type: policy.PrincipalPerson, Issuer: people, Subject: "person-subject-0099"}
			return rec
		}

		first := fresh()
		write(t, first)
		actor, person, held := seen(first.Decision.ID)
		if want := "vendor_agent observed vendor observed for person observed vendor observed"; held != want {
			t.Errorf("the registry holds %q, want %q", held, want)
		}

		second := fresh()
		write(t, second)
		if a, p, _ := seen(second.Decision.ID); a != actor || p != person {
			t.Errorf("a second decision named %s for %s, want the first's %s for %s", a, p, actor, person)
		}

		gateway := fresh()
		gateway.Request.EntryPoint, gateway.Request.OnBehalfOf = policy.EntryPointGateway, nil
		gateway.Request.Actor = policy.Principal{Type: policy.PrincipalAgent, Issuer: agents, Subject: "agent-subject-0098"}
		write(t, gateway)
		if _, _, held := seen(gateway.Decision.ID); held != "agent observed oidc observed for" {
			t.Errorf("the registry holds %q, want an observed agent with an oidc identity", held)
		}
	})

	t.Run("two first decisions for one identity", func(t *testing.T) {
		principals := func() (n int) {
			t.Helper()
			if err := d.Pool.QueryRow(t.Context(), `SELECT count(*) FROM registry.principal`).Scan(&n); err != nil {
				t.Fatal(err)
			}
			return n
		}
		before := principals()
		recs, errs, start := [2]decisionlog.Record{hook(), hook()}, [2]error{}, make(chan struct{})
		var wg sync.WaitGroup
		for i := range recs {
			recs[i].Request.Actor.Subject = "agent-subject-0097"
			wg.Go(func() {
				<-start
				errs[i] = w.Append(context.Background(), recs[i], nil)
			})
		}
		close(start)
		wg.Wait()
		if errs[0] != nil || errs[1] != nil {
			t.Fatalf("%v, %v", errs[0], errs[1])
		}
		_, first, _ := row(t, d, recs[0].Decision.ID)
		_, second, _ := row(t, d, recs[1].Decision.ID)
		if first["actor_id"] != second["actor_id"] || principals() != before+1 {
			t.Errorf("the rows name %v and %v, and the registry gained %d principals, want one actor and one row",
				first["actor_id"], second["actor_id"], principals()-before)
		}
	})

	t.Run("a queued row the database refuses", func(t *testing.T) {
		// An apply the registry doesn't hold is a foreign key the database
		// refuses, 23503, so the queue drops the row and writes the next.
		var log bytes.Buffer
		q := decisionlog.NewQueue(w, 8, slog.New(slog.NewJSONHandler(&log, nil)))
		refused, next := hook(), hook()
		refused.Decision.ApplyID = uuid.Must(uuid.NewV7())
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() { done <- q.Run(ctx) }()
		if !q.Enqueue(refused) || !q.Enqueue(next) {
			t.Fatal("the queue refused a record")
		}
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
			if _, ok := q.Oldest(); !ok {
				break
			}
		}
		cancel()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		if _, _, ok := row(t, d, refused.Decision.ID); ok {
			t.Error("the refused record has a row")
		}
		if _, _, ok := row(t, d, next.Decision.ID); !ok {
			t.Error("the record after it has no row")
		}
		if !strings.Contains(log.String(), `"msg":"decisionlog.record_dropped"`) || !strings.Contains(log.String(), `"sqlstate":"23503"`) {
			t.Errorf("the log is %s, want record_dropped with 23503", log.String())
		}
	})

	t.Run("before fails", func(t *testing.T) {
		rec, failed := hook(), errors.New("the token is used")
		err := w.Append(t.Context(), rec, func(pgx.Tx, decisionlog.Resolved) error { return failed })
		if !errors.Is(err, failed) {
			t.Errorf("got %v, want before's error", err)
		}
		if _, _, ok := row(t, d, rec.Decision.ID); ok {
			t.Error("the row was written")
		}
	})

	t.Run("a key that doesn't resolve runs no before", func(t *testing.T) {
		for want, edit := range map[string]func(*policy.Decision){
			`no rule keyed "no-such-rule"`:     func(d *policy.Decision) { d.Matched = []policy.Match{{Rule: "no-such-rule", Policy: policy1}} },
			`no policy keyed "no-such-policy"`: func(d *policy.Decision) { d.Winning.Policy = "no-such-policy" },
			`no model keyed "model-z"`:         func(d *policy.Decision) { d.RoutedTo = "model-z" },
			`no model keyed "applicant-files"`: func(d *policy.Decision) { d.RoutedTo = "applicant-files" },
		} {
			rec := hook()
			edit(&rec.Decision)
			ran := false
			err := w.Append(t.Context(), rec, func(pgx.Tx, decisionlog.Resolved) error {
				ran = true
				return nil
			})
			if _, _, ok := row(t, d, rec.Decision.ID); err == nil || !strings.Contains(err.Error(), want) || ok || ran {
				t.Errorf("got %v, a row: %t, and before ran: %t, want %s and neither", err, ok, ran, want)
			}
		}
	})
}

// call is a gateway tool call to the case system's update_case, decided under
// the export rule only so that the row names a winning rule and policy.
func call(actor policy.Principal, person *policy.Principal) decisionlog.Record {
	export := policy.Match{Rule: "no-pii-export-by-vendor-agents", Policy: policy1, Effect: policy.EffectDeny}
	return decisionlog.Record{
		At: time.Date(2026, 11, 20, 9, 30, 0, 0, time.UTC),
		Request: policy.Request{
			EntryPoint: policy.EntryPointGateway, Kind: policy.KindDecision, Identification: policy.IdentificationSigned,
			Actor: actor, OnBehalfOf: person, Action: policy.ActionCall,
			Resource: &policy.Resource{Type: policy.ResourceTool, Tool: policy.Tool{Connector: "case-system", Name: "update_case"}},
		},
		Decision: policy.Decision{
			ID: uuid.Must(uuid.NewV7()), Result: policy.ResultDeny, ReasonCode: policy.ReasonForbidden,
			Reason: "Blocked.", Winning: export, Matched: []policy.Match{export}, ApplyID: uuid.MustParse(seeded("0b", 1)),
		},
	}
}

// uuidCol reads a uuid column from a row as row decodes it, or nil when null.
func uuidCol(t *testing.T, cols map[string]any, col string) *uuid.UUID {
	t.Helper()
	v, ok := cols[col].(string)
	if !ok {
		return nil
	}
	id, err := uuid.Parse(v)
	if err != nil {
		t.Fatalf("%s is %q: %v", col, v, err)
	}
	return &id
}

func samePtr(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func TestAppendHandsBeforeTheRowsIDs(t *testing.T) {
	d, w, tool := setup(t)
	maya := &policy.Principal{Type: policy.PrincipalPerson, Issuer: people, Subject: "person-subject-0001"}

	for name, rec := range map[string]decisionlog.Record{
		// The gateway sends every actor as an agent, and the seed holds the
		// Applicant helper as a vendor agent.
		"principals already seen": call(policy.Principal{Type: policy.PrincipalAgent, Issuer: agents, Subject: "agent-subject-0005"}, maya),
		"principals observed in the same call": call(
			policy.Principal{Type: policy.PrincipalAgent, Issuer: agents, Subject: "agent-subject-new-1"},
			&policy.Principal{Type: policy.PrincipalPerson, Issuer: people, Subject: "person-subject-new-1"}),
	} {
		t.Run(name, func(t *testing.T) {
			var got decisionlog.Resolved
			if err := w.Append(t.Context(), rec, func(_ pgx.Tx, ids decisionlog.Resolved) error {
				got = ids
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			_, cols, ok := row(t, d, rec.Decision.ID)
			if !ok {
				t.Fatal("no row")
			}
			if a := uuidCol(t, cols, "actor_id"); a == nil || *a != got.Actor {
				t.Errorf("before's actor is %s, the row's %v", got.Actor, a)
			}
			for col, id := range map[string]*uuid.UUID{
				"on_behalf_of_id": got.OnBehalfOf, "resource_id": got.Resource,
				"winning_rule_id": got.WinningRule, "winning_policy_id": got.WinningPolicy,
			} {
				if want := uuidCol(t, cols, col); id == nil || !samePtr(id, want) {
					t.Errorf("before's %s is %v, the row's %v", col, id, want)
				}
			}
			if got.Resource == nil || *got.Resource != tool {
				t.Errorf("before's resource is %v, want the tool %s", got.Resource, tool)
			}
		})
	}
	t.Run("an actor sent as an agent is the seeded vendor agent", func(t *testing.T) {
		rec := call(policy.Principal{Type: policy.PrincipalAgent, Issuer: agents, Subject: "agent-subject-0005"}, nil)
		var got decisionlog.Resolved
		if err := w.Append(t.Context(), rec, func(_ pgx.Tx, ids decisionlog.Resolved) error { got = ids; return nil }); err != nil {
			t.Fatal(err)
		}
		if want := uuid.MustParse(seeded("01", 5)); got.Actor != want || got.OnBehalfOf != nil {
			t.Errorf("before got actor %s and person %v, want %s and none", got.Actor, got.OnBehalfOf, want)
		}
	})
}

func TestLookup(t *testing.T) {
	d, _, tool := setup(t)
	pool := d.PoolAs(t, "auro_authorizer")
	principals := func() int {
		var n int
		if err := d.Pool.QueryRow(t.Context(), `SELECT count(*) FROM registry.principal`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	maya := &policy.Principal{Type: policy.PrincipalPerson, Issuer: people, Subject: "person-subject-0001"}

	t.Run("as Append would, without its type", func(t *testing.T) {
		r := call(policy.Principal{Type: policy.PrincipalAgent, Issuer: agents, Subject: "agent-subject-0005"}, maya).Request
		b, err := decisionlog.Lookup(t.Context(), pool, r)
		if err != nil {
			t.Fatal(err)
		}
		helper, person := uuid.MustParse(seeded("01", 5)), uuid.MustParse(seeded("01", 1))
		if !samePtr(b.Actor, &helper) || !samePtr(b.OnBehalfOf, &person) || !samePtr(b.Resource, &tool) {
			t.Errorf("got %v, %v and %v, want %s, %s and the tool %s", b.Actor, b.OnBehalfOf, b.Resource, helper, person, tool)
		}
	})
	t.Run("nobody the registry has seen, and nobody added", func(t *testing.T) {
		before := principals()
		r := call(policy.Principal{Type: policy.PrincipalAgent, Issuer: agents, Subject: "agent-subject-never"},
			&policy.Principal{Type: policy.PrincipalPerson, Issuer: people, Subject: "person-subject-never"}).Request
		b, err := decisionlog.Lookup(t.Context(), pool, r)
		if err != nil {
			t.Fatal(err)
		}
		if b.Actor != nil || b.OnBehalfOf != nil || b.Resource == nil {
			t.Errorf("got %v, %v and %v, want no actor, no person and the tool", b.Actor, b.OnBehalfOf, b.Resource)
		}
		if after := principals(); after != before {
			t.Errorf("registry.principal went from %d to %d rows", before, after)
		}
	})
	t.Run("no resource, and one the registry doesn't hold", func(t *testing.T) {
		r := call(policy.Principal{Type: policy.PrincipalAgent, Issuer: agents, Subject: "agent-subject-0005"}, nil).Request
		for _, res := range []*policy.Resource{nil, {Type: policy.ResourceTool, Tool: policy.Tool{Connector: "case-system", Name: "no_such_tool"}}} {
			r.Resource = res
			b, err := decisionlog.Lookup(t.Context(), pool, r)
			if err != nil {
				t.Fatal(err)
			}
			if b.Resource != nil {
				t.Errorf("resource %v gave %s, want none", res, *b.Resource)
			}
		}
	})
}
