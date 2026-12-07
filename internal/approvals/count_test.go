package approvals_test

import (
	"testing"
	"time"

	"github.com/Type-B-Digital/auro/internal/approvals"
	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// The summary's approvals waiting (AURO-162): the Pending tab's rows, by the same
// predicate.
func TestCountPending(t *testing.T) {
	d := dbtest.New(t)
	d.Seed(t)
	r := approvals.NewReader(d.PoolAs(t, "auro_registry"))
	count := func() int32 {
		t.Helper()
		n, err := r.CountPending(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := count()
	if before == 0 {
		t.Fatal("the seed's pending approval isn't counted")
	}

	at := time.Date(2026, 1, 12, 9, 30, 0, 0, time.UTC)
	insert(t, d, "pending", at, nil)
	for _, status := range []string{"approved", "denied"} {
		insert(t, d, status, at, &approver)
	}
	for _, status := range []string{"expired", "cancelled"} {
		insert(t, d, status, at, nil)
	}
	if got := count(); got != before+1 {
		t.Errorf("counted %d, want %d: the new pending one, and none of the four decided ones", got, before+1)
	}

	// The same rows as the Pending tab.
	pending, _, err := r.List(t.Context(), approvals.Viewer{PrincipalID: approver, At: time.Now()}, []string{"pending"}, nil, 200)
	if err != nil {
		t.Fatal(err)
	}
	if got := count(); int(got) != len(pending) {
		t.Errorf("counted %d, and the Pending tab lists %d", got, len(pending))
	}
}
