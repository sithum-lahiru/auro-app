package approvals_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/approvals"
	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// The seed's pending approval, its agent, the person it asked, and the ids the
// approval refers to.
var (
	seeded   = uuid.MustParse("5eed0c00-0000-4000-8000-000000000001")
	agent    = uuid.MustParse("5eed0100-0000-4000-8000-000000000004")
	approver = uuid.MustParse("5eed0100-0000-4000-8000-000000000002")
	resource = uuid.MustParse("5eed0400-0000-4000-8000-000000000004")
	rule     = uuid.MustParse("5eed0700-0000-4000-8000-000000000005")
	policy   = uuid.MustParse("5eed0800-0000-4000-8000-000000000003")

	financeLeads = uuid.MustParse("5eed0300-0000-4000-8000-000000000002")
)

// insert adds an approval by the seed's agent as the database owner. decidedBy
// also sets decided_at and on_behalf_of_id, as a decided approval for a person.
func insert(t *testing.T, d *dbtest.DB, status string, requestedAt time.Time, decidedBy *uuid.UUID) uuid.UUID {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	var decidedAt *time.Time
	if decidedBy != nil {
		decidedAt = &requestedAt
	}
	_, err := d.Pool.Exec(t.Context(), `
		INSERT INTO approvals.approval (id, status, requested_at, expires_at, decided_at, decided_by_id,
		                                actor_id, on_behalf_of_id, action, created_at, updated_at)
		VALUES ($1, $2, $3::timestamptz, $3::timestamptz + interval '1 day', $4, $5, $6, $5, 'write', $3, $3)`,
		id, status, requestedAt, decidedAt, decidedBy, agent)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestReader(t *testing.T) {
	d := dbtest.New(t)
	d.Seed(t)
	r := approvals.NewReader(d.PoolAs(t, "auro_registry"))
	jordan := approvals.Viewer{PrincipalID: approver, At: time.Now()}

	t.Run("an approval's references", func(t *testing.T) {
		a, err := r.Get(t.Context(), seeded, jordan)
		if err != nil {
			t.Fatal(err)
		}
		if a.Status != "pending" || a.Action != "write" || a.Actor.ID != agent || a.Actor.Type != "agent" || a.Actor.DisplayName == nil {
			t.Errorf("the approval is %+v", a)
		}
		if a.Resource == nil || a.Resource.ID != resource || a.Resource.Type == "" {
			t.Errorf("resource is %+v, want %s", a.Resource, resource)
		}
		if a.Rule == nil || a.Rule.ID != rule || a.Rule.Key == "" {
			t.Errorf("rule is %+v, want %s", a.Rule, rule)
		}
		if a.Policy == nil || a.Policy.ID != policy || a.Policy.Key == "" {
			t.Errorf("policy is %+v, want %s", a.Policy, policy)
		}
		if a.OnBehalfOf != nil || a.DecidedBy != nil || a.DecidedAt != nil {
			t.Errorf("an undecided approval for no one has onBehalfOf %+v, decidedBy %+v, decidedAt %v", a.OnBehalfOf, a.DecidedBy, a.DecidedAt)
		}
		if a.ApproverGroup == nil || a.ApproverGroup.ID != financeLeads || a.ApproverGroup.Key != "finance-leads" ||
			a.ApproverGroup.DisplayName == nil || *a.ApproverGroup.DisplayName != "Finance leads" {
			t.Errorf("approverGroup is %+v, want finance-leads", a.ApproverGroup)
		}
		if !a.CanDecide {
			t.Error("canDecide is false for Jordan, who is in its pool")
		}
	})

	t.Run("a decided approval", func(t *testing.T) {
		id := insert(t, d, "approved", time.Now().UTC(), &approver)
		a, err := r.Get(t.Context(), id, jordan)
		if err != nil {
			t.Fatal(err)
		}
		if a.DecidedBy == nil || a.DecidedBy.ID != approver || a.DecidedBy.Type != "person" || a.DecidedAt == nil {
			t.Errorf("decidedBy is %+v at %v, want %s", a.DecidedBy, a.DecidedAt, approver)
		}
		if a.OnBehalfOf == nil || a.OnBehalfOf.ID != approver {
			t.Errorf("onBehalfOf is %+v, want %s", a.OnBehalfOf, approver)
		}
		if a.Resource != nil || a.Rule != nil || a.Policy != nil || a.ApproverGroup != nil {
			t.Errorf("an approval with none has resource %+v, rule %+v, policy %+v, approverGroup %+v",
				a.Resource, a.Rule, a.Policy, a.ApproverGroup)
		}
		if a.CanDecide {
			t.Error("canDecide is true on a decided approval")
		}
	})

	t.Run("an unknown approval", func(t *testing.T) {
		if _, err := r.Get(t.Context(), uuid.Must(uuid.NewV7()), jordan); !errors.Is(err, approvals.ErrNotFound) {
			t.Errorf("err = %v, want ErrNotFound", err)
		}
	})

	t.Run("a list pages by status, newest first", func(t *testing.T) {
		// Two cancelled approvals share an instant, so the id breaks the tie. The
		// seed's week holds approved and denied ones, and none cancelled.
		at := time.Date(2026, 11, 9, 9, 0, 0, 0, time.UTC)
		ids := []uuid.UUID{
			insert(t, d, "cancelled", at.Add(time.Hour), &approver),
			insert(t, d, "cancelled", at, &approver),
			insert(t, d, "cancelled", at, &approver),
		}
		if ids[1].String() < ids[2].String() {
			ids[1], ids[2] = ids[2], ids[1]
		}
		insert(t, d, "expired", at.Add(2*time.Hour), nil)

		first, next, err := r.List(t.Context(), jordan, []string{"cancelled"}, nil, 2)
		if err != nil || len(first) != 2 || first[0].ID != ids[0] || first[1].ID != ids[1] || next == nil {
			t.Fatalf("the first page is %v, next %v, %v", first, next, err)
		}
		second, last, err := r.List(t.Context(), jordan, []string{"cancelled"}, next, 2)
		if err != nil || len(second) != 1 || second[0].ID != ids[2] || last != nil {
			t.Fatalf("the second page is %v, next %v, %v", second, last, err)
		}
		pending, _, err := r.List(t.Context(), jordan, []string{"pending"}, nil, 200)
		if err != nil || len(pending) != 1 || pending[0].ID != seeded {
			t.Errorf("the pending list is %v, %v, want only the seeded approval", pending, err)
		}
	})
}

// The pool is frozen when an approval opens, but canDecide reads who in it is
// still an active person, and the group's name as it is now (AURO-238).
func TestReaderReadsThePoolAndGroupAsTheyAreNow(t *testing.T) {
	d := dbtest.New(t)
	d.Seed(t)
	r := approvals.NewReader(d.PoolAs(t, "auro_registry"))
	jordan := approvals.Viewer{PrincipalID: approver, At: time.Now()}
	scene4 := func(t *testing.T) approvals.Summary {
		t.Helper()
		list, _, err := r.List(t.Context(), jordan, []string{"pending"}, nil, 200)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range list {
			if a.ID == seeded {
				return a
			}
		}
		t.Fatalf("scene 4's approval isn't in the pending list %v", list)
		return approvals.Summary{}
	}

	t.Run("a renamed group", func(t *testing.T) {
		if _, err := d.Pool.Exec(t.Context(),
			`UPDATE registry."group" SET display_name = 'Finance team' WHERE id = $1`, financeLeads); err != nil {
			t.Fatal(err)
		}
		if g := scene4(t).ApproverGroup; g == nil || g.DisplayName == nil || *g.DisplayName != "Finance team" {
			t.Errorf("approverGroup is %+v, want the display name Finance team", g)
		}
	})

	t.Run("a pool member since retired", func(t *testing.T) {
		if !scene4(t).CanDecide {
			t.Fatal("setup: canDecide is false for Jordan before retiring him")
		}
		if _, err := d.Pool.Exec(t.Context(),
			`UPDATE registry.principal SET status = 'retired' WHERE id = $1`, approver); err != nil {
			t.Fatal(err)
		}
		if scene4(t).CanDecide {
			t.Error("canDecide is true for a retired pool member")
		}
	})
}
