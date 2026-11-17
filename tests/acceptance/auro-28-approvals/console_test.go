//go:build acceptance

package approvalsservice

import (
	"net/http"
	"strings"
	"testing"
)

// Requirement: Only someone in the pool decides in the console.
func TestOnlySomeoneInThePoolDecidesInTheConsole(t *testing.T) {
	e := newEnv(t)
	jordan := e.signIn(t, keyJordan, "approver")
	empty := map[string]any{}

	t.Run("Jordan approves", func(t *testing.T) {
		id := e.openScene4(t)
		resp := e.decide(t, "approve", id, &jordan, empty)
		decidedAt := wantSummary(t, resp, id, "approved", e.ids.jordan, keyJordan)

		row := e.approval(t, id)
		if row.status != "approved" {
			t.Errorf("the row's status is %s, want approved", row.status)
		}
		if row.decidedBy == nil || !strings.EqualFold(*row.decidedBy, e.ids.jordan.String()) {
			t.Errorf("the row's decided_by_id is %v, want Jordan Blake, %s", row.decidedBy, e.ids.jordan)
		}
		switch {
		case row.decidedAt == nil:
			t.Error("the row's decided_at is null, want it set")
		case !row.decidedAt.Equal(decidedAt):
			t.Errorf("the row's decided_at is %s, and the answer's decidedAt %s", row.decidedAt, decidedAt)
		}
	})

	t.Run("Jordan denies, with a note", func(t *testing.T) {
		const note = "Add the case number first."
		id := e.openScene4(t)
		resp := e.decide(t, "deny", id, &jordan, map[string]any{"note": note})
		wantSummary(t, resp, id, "denied", e.ids.jordan, keyJordan)

		if row := e.approval(t, id); row.note == nil || *row.note != note {
			t.Errorf("the row's note is %v, want %q", row.note, note)
		}
		if n := e.tokens(t, id); n != 0 {
			t.Errorf("%d approvals.token rows hold its id, want none", n)
		}
	})

	t.Run("an admin outside the pool", func(t *testing.T) {
		maya := e.signIn(t, keyMaya, "admin")
		id := e.openScene4(t)
		wantProblem(t, "maya.chen's approve", e.decide(t, "approve", id, &maya, empty), http.StatusForbidden, "not-an-approver")
		e.wantStatusOf(t, id, "pending")
	})

	t.Run("an auditor", func(t *testing.T) {
		priya := e.signIn(t, keyPriya, "auditor")
		id := e.openScene4(t)
		wantProblem(t, "priya.nair's approve", e.decide(t, "approve", id, &priya, empty), http.StatusForbidden, "no-role")
	})

	t.Run("no session, or a bearer token", func(t *testing.T) {
		id := e.openScene4(t)
		wantProblem(t, "approve with no session", e.decide(t, "approve", id, nil, empty), http.StatusUnauthorized, "no-session")

		resp := serve(t.Context(), e.public, publicURL+approvalPath(id, "approve"), botHeader(e.botToken), []byte(`{}`))
		wantProblem(t, "approve with the bot's token and no session", resp, http.StatusUnauthorized, "no-session")
	})

	t.Run("no such approval, and a note too long", func(t *testing.T) {
		missing := newID()
		wantProblem(t, "approve for an id with no row", e.decide(t, "approve", missing, &jordan, empty),
			http.StatusNotFound, "not-found")
		if n := e.tokens(t, missing); n != 0 {
			t.Errorf("%d approvals.token rows hold the missing id, want none", n)
		}

		id := e.openScene4(t)
		before := rowJSON(t, e.db, "approvals.approval", id.String())
		resp := e.decide(t, "approve", id, &jordan, map[string]any{"note": strings.Repeat("n", 501)})
		wantProblem(t, "approve with a 501-character note", resp, http.StatusBadRequest, "invalid-request")
		wantRowUnchanged(t, e.db, "approvals.approval", id.String(), before)
		if n := e.tokens(t, id); n != 0 {
			t.Errorf("%d approvals.token rows hold its id, want none", n)
		}
	})
}
