package decisionlog_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
	"github.com/Type-B-Digital/auro/internal/decisionlog"
)

// The seed's agent, and the person it asked for approval.
var (
	agent  = uuid.MustParse("5eed0100-0000-4000-8000-000000000004")
	person = uuid.MustParse("5eed0100-0000-4000-8000-000000000002")
)

// entry is a decision to insert. Zero fields take a plain allowed gateway decision.
type entry struct {
	at           time.Time
	entryPoint   string
	kind         string
	result       string
	approvalID   *uuid.UUID
	supersedesID *uuid.UUID
	resource     *uuid.UUID // the resource the call named
	routedTo     *uuid.UUID // a resource a route rule sent the call to
}

// insert adds a decision by the seed's agent as the database owner.
func insert(t *testing.T, d *dbtest.DB, r entry) uuid.UUID {
	t.Helper()
	if r.entryPoint == "" {
		r.entryPoint = "gateway"
	}
	if r.kind == "" {
		r.kind = "decision"
	}
	if r.result == "" {
		r.result = "allow"
	}
	id := uuid.Must(uuid.NewV7())
	_, err := d.Pool.Exec(t.Context(), `
		INSERT INTO decisions.decision (id, seq, at, entry_point, kind, actor_id, identification, action,
		                                result, reason, approval_id, supersedes_id, resource_id, routed_to_id)
		VALUES ($1, nextval('decisions.decision_seq'), $2, $3::vocab.entry_point, $4, $5, 'signed', 'invoke',
		        $6::vocab.result, 'Northwind unit test decision.', $7, $8, $9, $10)`,
		id, r.at, r.entryPoint, r.kind, agent, r.result, r.approvalID, r.supersedesID, r.resource, r.routedTo)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func ids(summaries []decisionlog.Summary) []uuid.UUID {
	out := make([]uuid.UUID, len(summaries))
	for i, s := range summaries {
		out[i] = s.ID
	}
	return out
}

func TestList(t *testing.T) {
	d := dbtest.New(t)
	d.Seed(t)
	r := decisionlog.NewReader(d.PoolAs(t, "auro_registry"))
	// A window of its own, well in the past, so no row placed by the clock lands
	// in it: neither the seed's, made at now(), nor the 31-day-old one below.
	from := time.Date(2026, 1, 12, 0, 0, 0, 0, time.UTC)
	window := decisionlog.ListFilter{From: from, To: from.Add(24 * time.Hour), Limit: 200}
	list := func(t *testing.T, f decisionlog.ListFilter) []uuid.UUID {
		t.Helper()
		got, _, err := r.List(t.Context(), f)
		if err != nil {
			t.Fatal(err)
		}
		return ids(got)
	}

	observed := insert(t, d, entry{at: from.Add(time.Hour), entryPoint: "connect", kind: "observation", result: "deny"})
	confirmed := insert(t, d, entry{at: from.Add(2 * time.Hour), entryPoint: "connect", kind: "observation", result: "deny", supersedesID: &observed})
	hooked := insert(t, d, entry{at: from.Add(3 * time.Hour), entryPoint: "hook"})
	gateway := insert(t, d, entry{at: from.Add(4 * time.Hour)})
	insert(t, d, entry{at: from.Add(25 * time.Hour)})

	t.Run("the latest row of each chain, newest first", func(t *testing.T) {
		if got, want := list(t, window), []uuid.UUID{gateway, hooked, confirmed}; !slices.Equal(got, want) {
			t.Errorf("the list is %v, want %v", got, want)
		}
	})

	t.Run("filters", func(t *testing.T) {
		hook, deny, observation := "hook", "deny", "observation"
		for _, c := range []struct {
			name string
			f    func(*decisionlog.ListFilter)
			want []uuid.UUID
		}{
			{"entry point", func(f *decisionlog.ListFilter) { f.EntryPoint = &hook }, []uuid.UUID{hooked}},
			{"result", func(f *decisionlog.ListFilter) { f.Result = &deny }, []uuid.UUID{confirmed}},
			{"kind", func(f *decisionlog.ListFilter) { f.Kind = &observation }, []uuid.UUID{confirmed}},
		} {
			f := window
			c.f(&f)
			if got := list(t, f); !slices.Equal(got, c.want) {
				t.Errorf("by %s, the list is %v, want %v", c.name, got, c.want)
			}
		}
	})

	t.Run("the window defaults to the last 30 days", func(t *testing.T) {
		recent := insert(t, d, entry{at: time.Now().Add(-time.Hour)})
		old := insert(t, d, entry{at: time.Now().Add(-31 * 24 * time.Hour)})
		got := list(t, decisionlog.ListFilter{Limit: 200})
		if !slices.Contains(got, recent) || slices.Contains(got, old) {
			t.Errorf("the default window holds the recent row: %t, the 31-day-old row: %t",
				slices.Contains(got, recent), slices.Contains(got, old))
		}
	})

	t.Run("pages", func(t *testing.T) {
		f := window
		f.Limit = 2
		first, next, err := r.List(t.Context(), f)
		if err != nil || !slices.Equal(ids(first), []uuid.UUID{gateway, hooked}) || next == nil {
			t.Fatalf("the first page is %v, next %v, %v", ids(first), next, err)
		}
		f.After = next
		second, last, err := r.List(t.Context(), f)
		if err != nil || !slices.Equal(ids(second), []uuid.UUID{confirmed}) || last != nil {
			t.Fatalf("the second page is %v, next %v, %v", ids(second), last, err)
		}
	})
}

func TestGet(t *testing.T) {
	d := dbtest.New(t)
	d.Seed(t)
	r := decisionlog.NewReader(d.PoolAs(t, "auro_registry"))
	at := time.Now().Add(-time.Hour).UTC()

	t.Run("a decision with no chain", func(t *testing.T) {
		id := insert(t, d, entry{at: at})
		got, err := r.Get(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		if got.ID != id || got.Actor.ID != agent || got.Identification != "signed" || got.Failure || got.RoutedTo != nil {
			t.Errorf("the detail is %+v", got)
		}
		if got.History == nil || len(got.History) != 0 {
			t.Errorf("history is %v, want an empty list", got.History)
		}
	})

	t.Run("a correction chain, capped at 20 rows back", func(t *testing.T) {
		var chain []uuid.UUID
		for i := range 22 {
			var prev *uuid.UUID
			if i > 0 {
				prev = &chain[i-1]
			}
			chain = append(chain, insert(t, d, entry{at: at.Add(time.Duration(i) * time.Second), kind: "observation", supersedesID: prev}))
		}
		got, err := r.Get(t.Context(), chain[21])
		if err != nil {
			t.Fatal(err)
		}
		if want := chain[1:21]; !slices.Equal(ids(got.History), want) {
			t.Errorf("history is %v, want the 20 rows before it, oldest first: %v", ids(got.History), want)
		}
	})

	t.Run("the pending row an approval closed", func(t *testing.T) {
		approval := uuid.Must(uuid.NewV7())
		_, err := d.Pool.Exec(t.Context(), `
			INSERT INTO approvals.approval (id, status, requested_at, expires_at, decided_by_id, decided_at,
			                                actor_id, action, created_at, updated_at)
			VALUES ($1, 'approved', $2, $2::timestamptz + interval '1 day', $3, $2, $4, 'invoke', $2, $2)`,
			approval, at, person, agent)
		if err != nil {
			t.Fatal(err)
		}
		pending := insert(t, d, entry{at: at, result: "pending", approvalID: &approval})
		allowed := insert(t, d, entry{at: at.Add(time.Minute), approvalID: &approval})

		got, err := r.Get(t.Context(), allowed)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(ids(got.History), []uuid.UUID{pending}) || got.ApprovalID == nil || *got.ApprovalID != approval {
			t.Errorf("history is %v with approval %v, want the pending row %s and approval %s", ids(got.History), got.ApprovalID, pending, approval)
		}
		if got, err := r.Get(t.Context(), pending); err != nil || len(got.History) != 0 {
			t.Errorf("the pending row's history is %v, %v, want none: nothing came before it", ids(got.History), err)
		}
	})

	t.Run("the references, by name", func(t *testing.T) {
		// The seed's Scene 1: Copilot reads an applicant file for Maya.
		got, err := r.Get(t.Context(), uuid.MustParse("5eed0e00-0000-4000-8000-000000000001"))
		if err != nil {
			t.Fatal(err)
		}
		name := func(s *string) string {
			if s == nil {
				return ""
			}
			return *s
		}
		if name(got.Actor.DisplayName) != "Microsoft 365 Copilot" {
			t.Errorf("actor is %+v", got.Actor)
		}
		if got.OnBehalfOf == nil || name(got.OnBehalfOf.DisplayName) != "Maya Chen" {
			t.Errorf("on behalf of is %+v", got.OnBehalfOf)
		}
		if got.Resource == nil || got.Resource.Type != "data_source" || name(got.Resource.DisplayName) != "Applicant files" {
			t.Errorf("resource is %+v", got.Resource)
		}
		if got.Rule == nil || got.Rule.Key != "no-pii-reads-by-vendor-agents" {
			t.Errorf("rule is %+v", got.Rule)
		}
		if got.Policy == nil || got.Policy.Key != "privacy-act-starter" || name(got.Policy.Name) != "Privacy Act starter" || name(got.Policy.Version) != "0.2.0" {
			t.Errorf("policy is %+v", got.Policy)
		}
	})

	t.Run("an unknown decision", func(t *testing.T) {
		if _, err := r.Get(t.Context(), uuid.Must(uuid.NewV7())); !errors.Is(err, decisionlog.ErrNotFound) {
			t.Errorf("err = %v, want ErrNotFound", err)
		}
	})
}
