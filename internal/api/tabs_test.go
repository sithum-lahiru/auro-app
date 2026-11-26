package api_test

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/api"
	"github.com/Type-B-Digital/auro/internal/approvals"
	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// The approval tabs over HTTP (AURO-162): status, statuses, both and neither.
// The database isn't seeded, so every approval in it is the test's own and a
// tab's list can be checked exactly.

type tabsPage struct {
	Items []struct {
		ID     uuid.UUID `json:"id"`
		Status string    `json:"status"`
	} `json:"items"`
	NextCursor *string `json:"nextCursor"`
}

func (p tabsPage) statuses() []string {
	var out []string
	for _, it := range p.Items {
		out = append(out, it.Status)
	}
	return out
}

func (p tabsPage) ids() []uuid.UUID {
	var out []uuid.UUID
	for _, it := range p.Items {
		out = append(out, it.ID)
	}
	return out
}

func TestApprovalTabs(t *testing.T) {
	d := dbtest.New(t)
	agent := uuid.New()
	if _, err := d.Pool.Exec(t.Context(), `INSERT INTO registry.principal (id, type, key, source, status, created_at, updated_at)
		VALUES ($1, 'agent', 'intake-agent', 'seeded', 'active', now(), now())`, agent); err != nil {
		t.Fatal(err)
	}
	f := newServingFixture(t, publicURL, nil, &api.Server{Approvals: approvals.NewReader(d.PoolAs(t, "auro_registry"))})
	approver := f.browser()
	approver.signIn(t, "approver")

	// One approval of each status, an hour apart, newest last, then a second
	// pending one.
	ids := map[string]uuid.UUID{}
	start := time.Date(2026, 1, 12, 9, 0, 0, 0, time.UTC)
	for i, st := range []string{"pending", "approved", "denied", "expired", "cancelled", "pending"} {
		id := uuid.New()
		at := start.Add(time.Duration(i) * time.Hour)
		if _, err := d.Pool.Exec(t.Context(), `INSERT INTO approvals.approval (id, status, requested_at, expires_at, actor_id, action, created_at, updated_at)
			VALUES ($1, $2, $3, $3::timestamptz + interval '1 day', $4, 'write', $3, $3)`, id, st, at, agent); err != nil {
			t.Fatal(err)
		}
		if _, ok := ids[st]; !ok {
			ids[st] = id
		}
	}
	list := func(t *testing.T, target string) tabsPage {
		t.Helper()
		var p tabsPage
		decode(t, approver.get(target), &p)
		return p
	}
	const all = "statuses=pending&statuses=approved&statuses=denied&statuses=expired&statuses=cancelled"

	t.Run("the Decided tab", func(t *testing.T) {
		p := list(t, "/api/v1/approvals?statuses=approved&statuses=denied&statuses=expired&statuses=cancelled")
		if got, want := p.statuses(), []string{"cancelled", "expired", "denied", "approved"}; !slices.Equal(got, want) {
			t.Errorf("got %v, want the four decided ones, newest first: %v", got, want)
		}
	})

	t.Run("the All tab pages across statuses", func(t *testing.T) {
		var got []string
		seen := map[uuid.UUID]bool{}
		target := "/api/v1/approvals?" + all + "&limit=2"
		for range 5 {
			p := list(t, target)
			for _, it := range p.Items {
				if seen[it.ID] {
					t.Errorf("%s is listed twice", it.ID)
				}
				seen[it.ID] = true
			}
			got = append(got, p.statuses()...)
			if p.NextCursor == nil {
				break
			}
			target = "/api/v1/approvals?" + all + "&limit=2&cursor=" + *p.NextCursor
		}
		if want := []string{"pending", "cancelled", "expired", "denied", "approved", "pending"}; !slices.Equal(got, want) {
			t.Errorf("got %v, want all six, newest first: %v", got, want)
		}
	})

	t.Run("both filters", func(t *testing.T) {
		for _, q := range []string{"status=pending&statuses=pending", "status=approved&statuses=denied"} {
			status, typ := problemType(t, approver.get("/api/v1/approvals?"+q))
			if status != http.StatusBadRequest || typ != "invalid-request" {
				t.Errorf("%s: answered %d %q, want 400 invalid-request", q, status, typ)
			}
		}
	})

	t.Run("neither filter", func(t *testing.T) {
		neither, pending := list(t, "/api/v1/approvals"), list(t, "/api/v1/approvals?status=pending")
		if got := neither.statuses(); !slices.Equal(got, []string{"pending", "pending"}) {
			t.Errorf("with neither: got %v, want the two pending ones", got)
		}
		if got, want := neither.ids(), pending.ids(); !slices.Equal(got, want) {
			t.Errorf("with neither and with status=pending: got %v and %v, want the same ones", got, want)
		}
	})

	t.Run("one status", func(t *testing.T) {
		p := list(t, "/api/v1/approvals?status=denied")
		if len(p.Items) != 1 || p.Items[0].ID != ids["denied"] {
			t.Errorf("got %v, want only the denied one", p.statuses())
		}
	})

	t.Run("a repeated status", func(t *testing.T) {
		p := list(t, "/api/v1/approvals?statuses=approved&statuses=approved")
		if len(p.Items) != 1 || p.Items[0].ID != ids["approved"] {
			t.Errorf("got %v, want the approved one once", p.statuses())
		}
	})

	t.Run("an unknown status", func(t *testing.T) {
		status, typ := problemType(t, approver.get("/api/v1/approvals?statuses=approved&statuses=forgotten"))
		if status != http.StatusBadRequest || typ != "invalid-request" {
			t.Errorf("answered %d %q, want 400 invalid-request", status, typ)
		}
	})
}
