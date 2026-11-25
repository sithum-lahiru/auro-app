package approvals

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/approvals/internal/queries"
	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// InsertNotice writes a notice only for an approved or denied approval that
// acted for a person who is still active (AURO-163). Decide is its one caller,
// and it already refuses any other status, so this holds the rule in the query
// too.
func TestInsertNoticeOnlyForADecidedApprovalOfAnActivePerson(t *testing.T) {
	d := dbtest.New(t)
	d.Seed(t)
	q := queries.New(d.PoolAs(t, "auro_registry"))
	var (
		maya   = uuid.MustParse("5eed0100-0000-4000-8000-000000000001")
		jordan = uuid.MustParse("5eed0100-0000-4000-8000-000000000002")
		priya  = uuid.MustParse("5eed0100-0000-4000-8000-000000000003")
		agent  = uuid.MustParse("5eed0100-0000-4000-8000-000000000004")
	)
	now := time.Now().UTC().Truncate(time.Microsecond)
	open := func(status string, person *uuid.UUID) uuid.UUID {
		t.Helper()
		id := uuid.Must(uuid.NewV7())
		if _, err := d.Pool.Exec(t.Context(), `
			INSERT INTO approvals.approval (id, status, requested_at, expires_at, actor_id, on_behalf_of_id,
			                                action, created_at, updated_at)
			VALUES ($1, $2, $3::timestamptz, $3::timestamptz + interval '1 day', $4, $5, 'call', $3, $3)`,
			id, status, now, agent, person); err != nil {
			t.Fatal(err)
		}
		return id
	}
	notices := func(approval uuid.UUID) int {
		t.Helper()
		var n int
		if err := d.Pool.QueryRow(t.Context(),
			`SELECT count(*) FROM approvals.requester_notice WHERE approval_id = $1`, approval).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	// Priya is retired for one case, so the seed's active people stay as they are.
	if _, err := d.Pool.Exec(t.Context(),
		`UPDATE registry.principal SET status = 'retired', retired_at = now() WHERE id = $1`, priya); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name   string
		status string
		person *uuid.UUID
		want   int
	}{
		{"approved, for Maya", "approved", &maya, 1},
		{"denied, for Maya", "denied", &maya, 1},
		{"approved, for nobody", "approved", nil, 0},
		{"approved, for an agent", "approved", &agent, 0},
		{"approved, for a retired person", "approved", &priya, 0},
		{"still pending", "pending", &maya, 0},
		{"expired", "expired", &maya, 0},
		{"cancelled", "cancelled", &jordan, 0},
	} {
		id := open(tc.status, tc.person)
		if err := q.InsertNotice(t.Context(), queries.InsertNoticeParams{ID: uuid.Must(uuid.NewV7()), Now: now, ApprovalID: id}); err != nil {
			t.Fatalf("%s: InsertNotice: %v", tc.name, err)
		}
		if got := notices(id); got != tc.want {
			t.Errorf("%s: %d notices, want %d", tc.name, got, tc.want)
		}
	}
}
