//go:build acceptance

package approvalsservice

import (
	"bytes"
	"crypto/sha256"
	"strings"
	"testing"
	"time"
)

// Requirement: Approving issues one token for 15 minutes.
func TestApprovingIssuesOneTokenFor15Minutes(t *testing.T) {
	t.Run("the token row", func(t *testing.T) {
		e := newEnv(t)
		jordan := e.signIn(t, keyJordan, "approver")
		id := e.openScene4(t)

		// T is the decision's time, after the approval was requested.
		e.clock.Advance(5 * time.Minute)
		at := e.clock.Now()
		wantSummary(t, e.decide(t, "approve", id, &jordan, map[string]any{}), id, "approved", e.ids.jordan, keyJordan)

		if n := e.tokens(t, id); n != 1 {
			t.Fatalf("%d approvals.token rows hold its id, want exactly one", n)
		}
		var (
			hash            []byte
			issued, expires time.Time
			unused          bool
		)
		err := e.db.Pool.QueryRow(t.Context(), `
			SELECT token_hash, issued_at, expires_at, used_at IS NULL
			FROM approvals.token WHERE approval_id = $1`, id.String()).Scan(&hash, &issued, &expires, &unused)
		if err != nil {
			t.Fatalf("read the token row: %v", err)
		}
		want := sha256.Sum256([]byte(strings.ToLower(id.String())))
		if !bytes.Equal(hash, want[:]) {
			t.Errorf("token_hash is %x, want sha256(%q), %x", hash, strings.ToLower(id.String()), want)
		}
		if !issued.Equal(at) {
			t.Errorf("issued_at is %s, want T, %s", issued, at)
		}
		if limit := at.Add(15 * time.Minute); !expires.Equal(limit) {
			t.Errorf("expires_at is %s, want T plus 15 minutes, %s", expires, limit)
		}
		if !unused {
			t.Error("used_at is set, want null")
		}
	})
}
