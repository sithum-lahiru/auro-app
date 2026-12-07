package approvals_test

import (
	"testing"
	"time"

	"github.com/Type-B-Digital/auro/internal/approvals"
	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// GetApproval holds its own copy of canDecide's rule, so the detail is checked
// apart from the list: past its expiry, a pool row that isn't a person, and a
// pool member since retired.
func TestGetWorksOutCanDecideAsTheListDoes(t *testing.T) {
	d := dbtest.New(t)
	d.Seed(t)
	r := approvals.NewReader(d.PoolAs(t, "auro_registry"))
	now := time.Now()
	both := func(t *testing.T, v approvals.Viewer) (get, list bool) {
		t.Helper()
		a, err := r.Get(t.Context(), seeded, v)
		if err != nil {
			t.Fatal(err)
		}
		page, _, err := r.List(t.Context(), v, []string{"pending"}, nil, 200)
		if err != nil || len(page) != 1 || page[0].ID != seeded {
			t.Fatalf("the pending list is %v, %v, want only scene 4's approval", page, err)
		}
		return a.CanDecide, page[0].CanDecide
	}
	if get, list := both(t, approvals.Viewer{PrincipalID: approver, At: now}); !get || !list {
		t.Fatalf("setup: canDecide is %t by Get and %t by List for Jordan, want true", get, list)
	}

	t.Run("pending, past its expiry", func(t *testing.T) {
		// Scene 4's approval expires a day after the seed. Two days on, it's
		// still pending, because no sweep has run.
		if get, list := both(t, approvals.Viewer{PrincipalID: approver, At: now.Add(48 * time.Hour)}); get || list {
			t.Errorf("canDecide is %t by Get and %t by List, want false", get, list)
		}
	})

	t.Run("a pool row that isn't a person", func(t *testing.T) {
		if _, err := d.Pool.Exec(t.Context(),
			`INSERT INTO approvals.approver (approval_id, principal_id, added_at) VALUES ($1, $2, now())`, seeded, agent); err != nil {
			t.Fatal(err)
		}
		if get, list := both(t, approvals.Viewer{PrincipalID: agent, At: now}); get || list {
			t.Errorf("canDecide is %t by Get and %t by List for an agent, want false", get, list)
		}
	})

	t.Run("a pool member since retired", func(t *testing.T) {
		if _, err := d.Pool.Exec(t.Context(),
			`UPDATE registry.principal SET status = 'retired' WHERE id = $1`, approver); err != nil {
			t.Fatal(err)
		}
		if get, list := both(t, approvals.Viewer{PrincipalID: approver, At: now}); get || list {
			t.Errorf("canDecide is %t by Get and %t by List, want false", get, list)
		}
	})
}
