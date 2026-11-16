package connect_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/connect"
	"github.com/Type-B-Digital/auro/internal/db/dbtest"
	"github.com/Type-B-Digital/auro/internal/policy"
	"github.com/Type-B-Digital/auro/internal/policy/policytest"
)

const (
	copilotIssuer = "urn:auro:microsoft:copilot"
	tenantIssuer  = "https://login.microsoftonline.com/northwind-tenant/v2.0"
	applicantFile = "applicant-files" // seeded, as 5eed0400-0000-4000-8000-000000000003
)

var copilot = connect.Actor{Type: policy.PrincipalVendorAgent, Issuer: copilotIssuer, Subject: "microsoft-365-copilot"}

// committed is the Authorizer's view, as the locked fake has it: before Decide
// answers, the interaction must be committed, and the person's identity too, as
// seen on another connection where a row lock the foreign key would wait on
// times out.
type committed struct {
	fake *policytest.Fake
	d    *dbtest.DB
}

func (c committed) Decide(ctx context.Context, r policy.Request) (policy.Decision, error) {
	err := pgx.BeginFunc(ctx, c.d.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SET LOCAL statement_timeout = '1s'`); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM (SELECT 1 FROM connect.interaction WHERE id = $1 FOR KEY SHARE) x`, r.InteractionID).Scan(&n); err != nil || n != 1 {
			return fmt.Errorf("the interaction isn't committed: %d rows, %v", n, err)
		}
		if p := r.OnBehalfOf; p != nil {
			err := tx.QueryRow(ctx, `SELECT count(*) FROM registry.principal_identity WHERE issuer = $1 AND subject = $2`, p.Issuer, p.Subject).Scan(&n)
			if err != nil || n != 1 {
				return fmt.Errorf("the person isn't committed: %d rows, %v", n, err)
			}
		}
		return nil
	})
	if err != nil {
		return policy.Decision{}, err
	}
	return c.fake.Decide(ctx, r)
}

func prompt(message, subject string, items ...connect.Item) connect.Interaction {
	return connect.Interaction{
		ThreadRef: "nw-thread-1", MessageRef: message, OccurredAt: time.Date(2026, 11, 6, 8, 0, 0, 0, time.UTC),
		Agent: copilot, Person: &connect.Actor{Type: policy.PrincipalPerson, Issuer: tenantIssuer, Subject: subject},
		Items: items, AppClass: ptr("word"),
	}
}

func checked(ref, key, label string) connect.Item {
	return connect.Item{Ref: ref, ResourceKey: ptr(key), LabelAtCheck: ptr(label)}
}

type interactionRow struct {
	status, match string
	items         string
	provisional   *uuid.UUID
}

func interaction(t *testing.T, d *dbtest.DB, message string) (row interactionRow, ok bool) {
	t.Helper()
	err := d.Pool.QueryRow(t.Context(), `
		SELECT status, match_method, items::text, provisional_decision_id FROM connect.interaction
		WHERE thread_ref = 'nw-thread-1' AND message_ref = $1`, message).Scan(&row.status, &row.match, &row.items, &row.provisional)
	if errors.Is(err, pgx.ErrNoRows) {
		return row, false
	}
	if err != nil {
		t.Fatal(err)
	}
	return row, true
}

func TestRecord(t *testing.T) {
	d := dbtest.New(t)
	d.Seed(t)
	s := connect.New(d.PoolAs(t, "auro_registry"), connectID(t, d))
	ctx := t.Context()
	fake := &policytest.Fake{}
	decider := committed{fake: fake, d: d}

	run := mustOpen(t, s, connect.KindInteractionExport, "nw-record")
	t.Run("a new export interaction is written, then decided", func(t *testing.T) {
		// a1b2 twice, then c3d4: the row holds two items, and the resource is the first item's.
		in := prompt("nw-msg-1", "nw-oid-new", checked("a1b2", applicantFile, "nw-label-pi"), checked("a1b2", applicantFile, "nw-label-pi"), checked("c3d4", "nw-unknown", "nw-label-pi"))
		results, err := s.Record(ctx, run.ID, []connect.Interaction{in}, decider)
		if err != nil {
			t.Fatal(err)
		}
		reqs := fake.Requests()
		if len(results) != 1 || len(reqs) != 1 {
			t.Fatalf("%d results and %d requests, want 1 and 1", len(results), len(reqs))
		}
		got, want := reqs[0], policy.Request{
			EntryPoint: policy.EntryPointConnect, Kind: policy.KindObservation, Identification: policy.IdentificationObserved,
			Actor:         policy.Principal{Type: policy.PrincipalVendorAgent, Issuer: copilotIssuer, Subject: "microsoft-365-copilot"},
			OnBehalfOf:    &policy.Principal{Type: policy.PrincipalPerson, Issuer: tenantIssuer, Subject: "nw-oid-new"},
			Action:        policy.ActionRead,
			Resource:      &policy.Resource{Type: policy.ResourceDataSource, Key: applicantFile},
			Labels:        []policy.Label{{Vendor: "microsoft", Account: "nw-record", ID: "nw-label-pi"}},
			Refs:          map[string]string{"thread": "nw-thread-1", "message": "nw-msg-1", "app_class": "word"},
			Findings:      map[string]any{"provisional": true, "items": 3},
			InteractionID: results[0].InteractionID,
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("Decide was asked\n%+v\nwant\n%+v", got, want)
		}
		row, _ := interaction(t, d, "nw-msg-1")
		if r := results[0]; r.Status != "provisional" || row.provisional == nil || *row.provisional != r.DecisionID || r.DecisionID == uuid.Nil {
			t.Errorf("the result is %+v and the row %+v, want provisional with the decision stored", r, row)
		}
		var items []map[string]any
		if err := json.Unmarshal([]byte(row.items), &items); err != nil || len(items) != 2 ||
			items[0]["resource_id"] != "5eed0400-0000-4000-8000-000000000003" || items[0]["label_at_check"] != "nw-label-pi" ||
			items[1]["resource_id"] != nil {
			t.Errorf("the row's items are %s, want the known resource's id and no id for the unknown one", row.items)
		}
		// The new person is observed, and Copilot is the seed's m365-copilot.
		if n := countOf(t, d, `SELECT count(*) FROM registry.principal_identity WHERE subject = 'nw-oid-new' AND source = 'observed'`); n != 1 {
			t.Errorf("%d observed identities for the person, want 1", n)
		}
		if n := countOf(t, d, `SELECT count(*) FROM connect.interaction i JOIN registry.principal p ON p.id = i.agent_id
			WHERE i.message_ref = 'nw-msg-1' AND p.key = 'm365-copilot'`); n != 1 {
			t.Errorf("%d interactions name m365-copilot as the agent, want 1", n)
		}
	})

	t.Run("sent again, it isn't decided again, and new items merge", func(t *testing.T) {
		before := len(fake.Requests())
		in := prompt("nw-msg-1", "nw-oid-new", checked("a1b2", applicantFile, "nw-label-general"), checked("e5f6", applicantFile, "nw-label-pi"))
		results, err := s.Record(ctx, run.ID, []connect.Interaction{in}, decider)
		if err != nil {
			t.Fatal(err)
		}
		row, _ := interaction(t, d, "nw-msg-1")
		if len(fake.Requests()) != before || results[0].DecisionID != *row.provisional {
			t.Errorf("Decide was asked %d more times, and the result is %+v, want none and the stored decision", len(fake.Requests())-before, results[0])
		}
		var items []map[string]any
		if err := json.Unmarshal([]byte(row.items), &items); err != nil || len(items) != 3 || items[0]["label_at_check"] != "nw-label-general" {
			t.Errorf("the row's items are %s, want three, with a1b2's newer label check", row.items)
		}
	})

	t.Run("the audit confirms the export by ids, and sent again changes nothing", func(t *testing.T) {
		audit := mustOpen(t, s, connect.KindAudit, "nw-record")
		provisional := *mustRow(t, d, "nw-msg-1").provisional
		in := prompt("nw-msg-1", "nw-oid-new", connect.Item{Ref: "a1b2", ResourceKey: ptr(applicantFile), LabelAtRead: ptr("nw-label-pi")})
		before := len(fake.Requests())
		results, err := s.Record(ctx, audit.ID, []connect.Interaction{in}, decider)
		if err != nil {
			t.Fatal(err)
		}
		reqs := fake.Requests()
		if len(reqs) != before+1 || reqs[before].SupersedesID != provisional || results[0].Status != "confirmed" {
			t.Fatalf("Decide was asked %d times, superseding %v, with result %+v, want once superseding %s, confirmed",
				len(reqs)-before, reqs[len(reqs)-1].SupersedesID, results[0], provisional)
		}
		// The audit has only a1b2's label read, so the export's label check stays.
		var items []map[string]any
		if err := json.Unmarshal([]byte(mustRow(t, d, "nw-msg-1").items), &items); err != nil || len(items) == 0 ||
			items[0]["label_at_check"] != "nw-label-general" || fmt.Sprint(items[0]["labels_at_read"]) != "[nw-label-pi]" {
			t.Errorf("the row's items are %v, want a1b2 with the export's label check and the audit's label read", items)
		}
		rowBefore := rowJSON(t, d, "nw-msg-1")
		if _, err := s.Record(ctx, audit.ID, []connect.Interaction{in}, decider); err != nil {
			t.Fatal(err)
		}
		if len(fake.Requests()) != before+1 || rowJSON(t, d, "nw-msg-1") != rowBefore {
			t.Error("sending the confirmed interaction again decided it or changed its row")
		}
	})

	t.Run("an audit item's label check reaches Decide beside its label read", func(t *testing.T) {
		export := mustOpen(t, s, connect.KindInteractionExport, "nw-both")
		if _, err := s.Record(ctx, export.ID, []connect.Interaction{prompt("nw-msg-b1", "nw-oid-both", checked("g7h8", applicantFile, "nw-label-pi"))}, decider); err != nil {
			t.Fatal(err)
		}
		audit := mustOpen(t, s, connect.KindAudit, "nw-both")
		both := connect.Item{Ref: "g7h8", ResourceKey: ptr(applicantFile), LabelAtRead: ptr("nw-label-general"), LabelAtCheck: ptr("nw-label-pi")}
		if _, err := s.Record(ctx, audit.ID, []connect.Interaction{prompt("nw-msg-b1", "nw-oid-both", both)}, decider); err != nil {
			t.Fatal(err)
		}
		reqs := fake.Requests()
		want := []policy.Label{{Vendor: "microsoft", Account: "nw-both", ID: "nw-label-general"}, {Vendor: "microsoft", Account: "nw-both", ID: "nw-label-pi"}}
		if got := reqs[len(reqs)-1].Labels; !reflect.DeepEqual(got, want) {
			t.Errorf("the audit's request has labels %v, want %v", got, want)
		}
		var items []map[string]any
		if err := json.Unmarshal([]byte(mustRow(t, d, "nw-msg-b1").items), &items); err != nil || len(items) != 1 ||
			items[0]["label_at_check"] != "nw-label-pi" || fmt.Sprint(items[0]["labels_at_read"]) != "[nw-label-general]" {
			t.Errorf("the row's items are %v, want g7h8 with both labels", items)
		}
	})

	t.Run("the audit matches the export by person and time, in its own account only", func(t *testing.T) {
		at := func(in connect.Interaction, gap time.Duration) connect.Interaction {
			in.OccurredAt = in.OccurredAt.Add(gap)
			return in
		}
		item := checked("b2c3", applicantFile, "nw-label-pi")
		export := mustOpen(t, s, connect.KindInteractionExport, "nw-time")
		decoy := mustOpen(t, s, connect.KindInteractionExport, "nw-time-other")
		if _, err := s.Record(ctx, export.ID, []connect.Interaction{prompt("nw-msg-t8", "nw-oid-time", item)}, decider); err != nil {
			t.Fatal(err)
		}
		// The same person, closer in time, but in another account.
		if _, err := s.Record(ctx, decoy.ID, []connect.Interaction{at(prompt("nw-msg-t7", "nw-oid-time", item), 80*time.Second)}, decider); err != nil {
			t.Fatal(err)
		}
		provisional := *mustRow(t, d, "nw-msg-t8").provisional
		decoyBefore := rowJSON(t, d, "nw-msg-t7")

		audit := mustOpen(t, s, connect.KindAudit, "nw-time")
		read := connect.Item{Ref: "b2c3", ResourceKey: ptr(applicantFile), LabelAtRead: ptr("nw-label-pi")}
		results, err := s.Record(ctx, audit.ID, []connect.Interaction{at(prompt("nw-msg-t9", "nw-oid-time", read), 90*time.Second)}, decider)
		if err != nil {
			t.Fatal(err)
		}
		reqs := fake.Requests()
		if last := reqs[len(reqs)-1]; last.SupersedesID != provisional || last.InteractionID != results[0].InteractionID {
			t.Errorf("Decide superseded %v for %v, want %s for the audit's row", last.SupersedesID, last.InteractionID, provisional)
		}
		for _, message := range []string{"nw-msg-t8", "nw-msg-t9"} {
			var status, method string
			var confirmed *uuid.UUID
			err := d.Pool.QueryRow(ctx, `SELECT status, match_method, confirmed_decision_id FROM connect.interaction
				WHERE account_ref = 'nw-time' AND message_ref = $1`, message).Scan(&status, &method, &confirmed)
			if err != nil || status != "unverified" || method != "user_time" || confirmed == nil || *confirmed != results[0].DecisionID {
				t.Errorf("%s is %s by %s with %v, %v, want unverified by user_time with the audit's decision", message, status, method, confirmed, err)
			}
		}
		if rowJSON(t, d, "nw-msg-t7") != decoyBefore {
			t.Error("the other account's row changed")
		}
	})

	t.Run("the audit matches no row of another person, too far off, already matched, or undecided", func(t *testing.T) {
		at := func(in connect.Interaction, gap time.Duration) connect.Interaction {
			in.OccurredAt = in.OccurredAt.Add(gap)
			return in
		}
		item, read := checked("d4e5", applicantFile, "nw-label-pi"), connect.Item{Ref: "d4e5", LabelAtRead: ptr("nw-label-pi")}
		export := mustOpen(t, s, connect.KindInteractionExport, "nw-rule3")
		rows := []connect.Interaction{
			at(prompt("nw-msg-o1", "nw-oid-other", item), 10*time.Second), // another person
			at(prompt("nw-msg-o2", "nw-oid-r3", item), 3*time.Minute),     // outside the window
			at(prompt("nw-msg-o3", "nw-oid-r3", item), -20*time.Second),   // matched below
		}
		if _, err := s.Record(ctx, export.ID, rows, decider); err != nil {
			t.Fatal(err)
		}
		audit := mustOpen(t, s, connect.KindAudit, "nw-rule3")
		if _, err := s.Record(ctx, audit.ID, []connect.Interaction{at(prompt("nw-msg-o4", "nw-oid-r3", read), -70*time.Second)}, decider); err != nil {
			t.Fatal(err)
		}
		if row := mustRow(t, d, "nw-msg-o3"); row.status != "unverified" {
			t.Fatalf("arranging: nw-msg-o3 is %s, want unverified", row.status)
		}
		// The same person's export row 30 s away, with no decision because its Decide failed.
		fake.Fail = func(policy.Request) error { return errors.New("the Authorizer is down") }
		_, err := s.Record(ctx, export.ID, []connect.Interaction{at(prompt("nw-msg-o6", "nw-oid-r3", item), 30*time.Second)}, decider)
		fake.Fail = nil
		var failed *connect.DecideError
		if !errors.As(err, &failed) {
			t.Fatalf("arranging: nw-msg-o6 answered %v, want a DecideError", err)
		}
		before := map[string]string{}
		for _, m := range []string{"nw-msg-o1", "nw-msg-o2", "nw-msg-o3", "nw-msg-o4", "nw-msg-o6"} {
			before[m] = rowJSON(t, d, m)
		}
		if _, err := s.Record(ctx, audit.ID, []connect.Interaction{prompt("nw-msg-o5", "nw-oid-r3", read)}, decider); err != nil {
			t.Fatal(err)
		}
		reqs := fake.Requests()
		if row := mustRow(t, d, "nw-msg-o5"); row.status != "unmatched" || row.match != "none" || reqs[len(reqs)-1].SupersedesID != uuid.Nil {
			t.Errorf("the audit is %s by %s, superseding %v, want unmatched by none, superseding nothing", row.status, row.match, reqs[len(reqs)-1].SupersedesID)
		}
		for m, j := range before {
			if rowJSON(t, d, m) != j {
				t.Errorf("%s changed", m)
			}
		}
	})

	t.Run("an export of an audit's row that nothing has decided answers the nil UUID", func(t *testing.T) {
		in := prompt("nw-msg-n1", "nw-oid-n", connect.Item{Ref: "f6a7", LabelAtRead: ptr("nw-label-pi")})
		audit := mustOpen(t, s, connect.KindAudit, "nw-nil")
		fake.Fail = func(policy.Request) error { return errors.New("the Authorizer is down") }
		_, err := s.Record(ctx, audit.ID, []connect.Interaction{in}, decider)
		fake.Fail = nil
		var failed *connect.DecideError
		if !errors.As(err, &failed) {
			t.Fatalf("arranging: the audit answered %v, want a DecideError", err)
		}
		export, before := mustOpen(t, s, connect.KindInteractionExport, "nw-nil"), len(fake.Requests())
		results, err := s.Record(ctx, export.ID, []connect.Interaction{in}, decider)
		if err != nil || len(fake.Requests()) != before || results[0].Status != "unmatched" || results[0].DecisionID != uuid.Nil {
			t.Fatalf("the export answered %+v, %v, and asked Decide %d times, want unmatched with the nil UUID and no Decide", results, err, len(fake.Requests())-before)
		}
		if results, err = s.Record(ctx, audit.ID, []connect.Interaction{in}, decider); err != nil || results[0].DecisionID == uuid.Nil {
			t.Errorf("the audit's next run answered %+v, %v, want it decided", results, err)
		}
	})

	t.Run("a decision Connect stops waiting for is still stored", func(t *testing.T) {
		run := mustOpen(t, s, connect.KindInteractionExport, "nw-hangup")
		hung, cancel := context.WithCancel(ctx)
		_, err := s.Record(hung, run.ID, []connect.Interaction{prompt("nw-msg-h1", "nw-oid-h")}, hangUp{decider, cancel})
		if row := mustRow(t, d, "nw-msg-h1"); err != nil || row.provisional == nil {
			t.Errorf("Record answered %v, and the row's decision is %v, want it stored", err, row.provisional)
		}
	})

	t.Run("a batch Decide would refuse writes nothing", func(t *testing.T) {
		run := mustOpen(t, s, connect.KindInteractionExport, "nw-refused")
		before := len(fake.Requests())
		bad := prompt("nw-msg-r2", "nw-oid-r")
		bad.Agent.Type = policy.PrincipalPerson
		_, err := s.Record(ctx, run.ID, []connect.Interaction{prompt("nw-msg-r1", "nw-oid-r"), bad}, decider)
		var invalid *connect.InvalidError
		if !errors.As(err, &invalid) || invalid.Index != 1 || !errors.Is(err, policy.ErrInvalid) {
			t.Fatalf("Record answered %v, want an InvalidError for index 1", err)
		}
		if _, ok := interaction(t, d, "nw-msg-r1"); ok || len(fake.Requests()) != before {
			t.Error("the first interaction was written or decided")
		}
	})

	t.Run("a failed Decide stops the batch, and a later run decides it", func(t *testing.T) {
		run := mustOpen(t, s, connect.KindInteractionExport, "nw-failing")
		down := errors.New("the Authorizer is down")
		fake.Fail = func(r policy.Request) error {
			if r.Refs["message"] == "nw-msg-f2" {
				return down
			}
			return nil
		}
		batch := []connect.Interaction{prompt("nw-msg-f1", "nw-oid-f"), prompt("nw-msg-f2", "nw-oid-f"), prompt("nw-msg-f3", "nw-oid-f")}
		results, err := s.Record(ctx, run.ID, batch, decider)
		var failed *connect.DecideError
		if !errors.As(err, &failed) || failed.Index != 1 || !errors.Is(err, down) || len(results) != 1 {
			t.Fatalf("Record answered %d results and %v, want 1 and a DecideError for index 1", len(results), err)
		}
		if row, ok := interaction(t, d, "nw-msg-f2"); !ok || row.provisional != nil || row.items != "[]" {
			t.Errorf("the failed interaction's row is %+v, %t, want written with [] and no decision", row, ok)
		}
		if _, ok := interaction(t, d, "nw-msg-f3"); ok {
			t.Error("the interaction after the failure was written")
		}

		fake.Fail = nil
		results, err = s.Record(ctx, run.ID, batch[1:], decider)
		if row, _ := interaction(t, d, "nw-msg-f2"); err != nil || row.provisional == nil || *row.provisional != results[0].DecisionID {
			t.Errorf("the retry answered %v, and the row's decision is %v, want it decided", err, row.provisional)
		}
	})

	t.Run("runs that can't take interactions", func(t *testing.T) {
		finished := mustOpen(t, s, connect.KindInteractionExport, "nw-finished")
		if _, err := s.Succeed(ctx, finished.ID, nil, 0); err != nil {
			t.Fatal(err)
		}
		one := []connect.Interaction{prompt("nw-msg-x", "nw-oid-x")}
		for name, c := range map[string]struct {
			id   uuid.UUID
			want error
		}{
			"labels":   {mustOpen(t, s, connect.KindLabels, "nw-kinds").ID, connect.ErrWrongKind},
			"finished": {finished.ID, connect.ErrNotRunning},
			"unknown":  {uuid.Must(uuid.NewV7()), connect.ErrNotFound},
		} {
			if _, err := s.Record(ctx, c.id, one, decider); !errors.Is(err, c.want) {
				t.Errorf("%s: Record answered %v, want %v", name, err, c.want)
			}
		}
		if _, ok := interaction(t, d, "nw-msg-x"); ok {
			t.Error("a refused run wrote an interaction")
		}
	})
}

// hangUp is Connect hanging up as soon as Decide has answered.
type hangUp struct {
	committed
	cancel context.CancelFunc
}

func (h hangUp) Decide(ctx context.Context, r policy.Request) (policy.Decision, error) {
	defer h.cancel()
	return h.committed.Decide(ctx, r)
}

func countOf(t *testing.T, d *dbtest.DB, sql string) int {
	t.Helper()
	var n int
	if err := d.Pool.QueryRow(t.Context(), sql).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func mustRow(t *testing.T, d *dbtest.DB, message string) interactionRow {
	t.Helper()
	row, ok := interaction(t, d, message)
	if !ok {
		t.Fatalf("no row for %s", message)
	}
	return row
}

// rowJSON is the whole row, updated_at included, for "nothing changed".
func rowJSON(t *testing.T, d *dbtest.DB, message string) string {
	t.Helper()
	var j string
	if err := d.Pool.QueryRow(t.Context(), `SELECT to_jsonb(r)::text FROM connect.interaction r WHERE message_ref = $1`, message).Scan(&j); err != nil {
		t.Fatal(err)
	}
	return j
}
