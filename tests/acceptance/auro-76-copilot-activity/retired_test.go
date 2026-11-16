//go:build acceptance

package copilotactivity

import (
	"net/http"
	"testing"
)

// Requirement: Only Connect's token reaches Connect's operations.
//
// The scenario the amendment added. TestOnlyConnectsTokenReachesConnectsOperations
// is locked, so it lives in a Test of its own, on a database of its own, since
// retiring the connect principal would refuse every later Connect call on a
// shared one.
func TestOnlyConnectsTokenReachesConnectsOperationsWhileServing(t *testing.T) {
	t.Run("Connect retired while the registry runs", func(t *testing.T) {
		e := newEnv(t, nil)
		s := e.serve(t)
		const account = "northwind-retired"

		// The token works while the principal is active, so a 401 after it's
		// retired comes from retiring it, not from the token.
		s.open(t, kindExport, "northwind-tenant-before-retiring")
		if n := countRows(t, e.db, `SELECT count(*) FROM connect.source WHERE account_ref = $1`, account); n != 0 {
			t.Fatalf("connect.source already holds %d rows for %s, so this proves nothing", n, account)
		}
		runsBefore := countRows(t, e.db, `SELECT count(*) FROM connect.sync_run`)

		// Retire the principal behind the registry's back, as an operator would,
		// with no restart.
		tag, err := e.db.Pool.Exec(t.Context(), `
			UPDATE registry.principal
			SET status = 'retired', updated_at = now()
			WHERE key = 'connect' AND type = 'app' AND status = 'active'`)
		if err != nil {
			t.Fatalf("retire the connect principal: %v", err)
		}
		if tag.RowsAffected() != 1 {
			t.Fatalf("retired %d active connect app principals, want 1", tag.RowsAffected())
		}

		resp := s.tryOpen(t, kindExport, account)
		wantProblem(t, resp, http.StatusUnauthorized, "no-session")

		if runsAfter := countRows(t, e.db, `SELECT count(*) FROM connect.sync_run`); runsAfter != runsBefore {
			t.Errorf("connect.sync_run holds %d rows, want still %d", runsAfter, runsBefore)
		}
		if n := countRows(t, e.db, `SELECT count(*) FROM connect.source WHERE account_ref = $1`, account); n != 0 {
			t.Errorf("connect.source holds %d rows for %s, want none", n, account)
		}
	})
}
