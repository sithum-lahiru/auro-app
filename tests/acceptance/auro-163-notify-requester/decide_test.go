//go:build acceptance

package notifyrequester

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// Requirement: Deciding for a person writes one notice. No notifier runs here, so
// a row is read as Decide left it.
func TestDecidingForAPersonWritesOneNotice(t *testing.T) {
	e := newEnv(t)
	jordan := e.signIn(t, keyJordan, "approver")

	t.Run("approved in the console", func(t *testing.T) {
		id := e.openMaya(t)
		// T is the decision's time, after the approval was requested.
		e.clock.Advance(2 * time.Minute)
		at := e.clock.Now()
		e.approve(t, id, &jordan, "")

		rows := e.noticesOf(t, id)
		if len(rows) != 1 {
			t.Fatalf("%d approvals.requester_notice rows hold the approval's id, want exactly one: %+v", len(rows), rows)
		}
		row := rows[0]
		if !strings.EqualFold(row.approval, id.String()) {
			t.Errorf("the notice's approval_id is %s, want %s", row.approval, id)
		}
		if !strings.EqualFold(row.person, e.ids.maya.String()) {
			t.Errorf("the notice's person_id is %s, want Maya Chen, %s", row.person, e.ids.maya)
		}
		if !row.createdAt.Equal(at) {
			t.Errorf("the notice's created_at is %s, want T, %s", row.createdAt, at)
		}
		if row.channel != nil {
			t.Errorf("the notice's channel is %q, want null", *row.channel)
		}
		if row.sentAt != nil {
			t.Errorf("the notice's sent_at is %s, want null", row.sentAt)
		}
		if row.deliveredAt != nil {
			t.Errorf("the notice's delivered_at is %s, want null", row.deliveredAt)
		}
	})

	t.Run("denied on a card", func(t *testing.T) {
		id := e.openMaya(t)
		notification := e.addNotification(t, id, e.ids.jordan)
		resp := e.bot(t, "deny", notification, cardResponse(issuerURL, e.subjectOf(t, keyJordan), "act-163", "conv-163"))
		wantSummary(t, resp, id, "denied", e.ids.jordan, keyJordan)

		rows := e.noticesOf(t, id)
		if len(rows) != 1 {
			t.Fatalf("%d approvals.requester_notice rows hold the approval's id, want exactly one: %+v", len(rows), rows)
		}
		if !strings.EqualFold(rows[0].approval, id.String()) {
			t.Errorf("the notice's approval_id is %s, want %s", rows[0].approval, id)
		}
		if !strings.EqualFold(rows[0].person, e.ids.maya.String()) {
			t.Errorf("the notice's person_id is %s, want Maya Chen, %s", rows[0].person, e.ids.maya)
		}
	})

	t.Run("nobody acted for", func(t *testing.T) {
		id := e.open(t, e.sceneFour(e.clock.Now()))
		e.approve(t, id, &jordan, "")
		wantNoNotice(t, e, id)
	})

	t.Run("a refused decision", func(t *testing.T) {
		// Priya Nair signs in with the approver role, so the pool check is what
		// refuses her, not her role.
		priya := e.signIn(t, keyPriya, "approver")
		// Requested 25 hours ago, so it expired an hour ago; nothing has ticked.
		id := e.open(t, e.mayasOpening(e.clock.Now().Add(-25*time.Hour)))

		wantProblem(t, "Priya Nair's approve", e.decide(t, "approve", id, &priya, map[string]any{}),
			http.StatusForbidden, "not-an-approver")
		wantProblem(t, "Jordan Blake's approve, after it has expired", e.decide(t, "approve", id, &jordan, map[string]any{}),
			http.StatusConflict, "expired")
		wantNoNotice(t, e, id)
	})
}

// wantNoNotice wants no approvals.requester_notice row to hold the approval's id.
func wantNoNotice(t *testing.T, e *env, approval uuid.UUID) {
	t.Helper()
	if rows := e.noticesOf(t, approval); len(rows) != 0 {
		t.Errorf("%d approvals.requester_notice rows hold approval %s, want none: %+v", len(rows), approval, rows)
	}
}
