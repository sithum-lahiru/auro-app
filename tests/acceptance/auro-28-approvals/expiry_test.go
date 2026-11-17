//go:build acceptance

package approvalsservice

import (
	"testing"
	"time"
)

// Requirement: Due approvals expire.
func TestDueApprovalsExpire(t *testing.T) {
	t.Run("expiry", func(t *testing.T) {
		e := newEnv(t)
		jordan := e.signIn(t, keyJordan, "approver")
		now := e.clock.Now()

		due := e.sceneFour(now.Add(-25 * time.Hour)) // expired an hour ago
		notDue := e.sceneFour(now)                   // expires tomorrow
		approvedPast := e.sceneFour(now.Add(-2 * time.Hour))
		approvedPast.Expires = time.Hour // also expired an hour ago
		e.mustOpen(t, due)
		e.mustOpen(t, notDue)
		e.mustOpen(t, approvedPast)

		// Jordan approves the third while it is still open, half an hour before its
		// expiry, then the clock comes back to now.
		e.clock.Set(now.Add(-90 * time.Minute))
		wantSummary(t, e.decide(t, "approve", approvedPast.ID, &jordan, map[string]any{}),
			approvedPast.ID, "approved", e.ids.jordan, keyJordan)
		e.clock.Set(now)

		notDueBefore := rowJSON(t, e.db, "approvals.approval", notDue.ID.String())
		approvedBefore := rowJSON(t, e.db, "approvals.approval", approvedPast.ID.String())

		e.mustTick(t, e.notifier(t, e.service, nil))

		row := e.approval(t, due.ID)
		if row.status != "expired" {
			t.Errorf("the pending approval past its expiry is %s, want expired", row.status)
		}
		if !row.updatedAt.Equal(now) {
			t.Errorf("its updated_at is %s, want the tick's time, %s", row.updatedAt, now)
		}
		wantRowUnchanged(t, e.db, "approvals.approval", notDue.ID.String(), notDueBefore)
		wantRowUnchanged(t, e.db, "approvals.approval", approvedPast.ID.String(), approvedBefore)
	})
}
