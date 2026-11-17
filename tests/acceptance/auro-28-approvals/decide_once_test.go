//go:build acceptance

package approvalsservice

import (
	"net/http"
	"sync"
	"testing"
	"time"
)

// Requirement: An approval is decided once, and never after it expires.
func TestAnApprovalIsDecidedOnceAndNeverAfterItExpires(t *testing.T) {
	e := newEnv(t)
	jordan := e.signIn(t, keyJordan, "approver")
	maya := e.signIn(t, keyMaya, "admin")
	empty := map[string]any{}

	t.Run("twice", func(t *testing.T) {
		id := e.openScene4(t)
		wantSummary(t, e.decide(t, "approve", id, &jordan, empty), id, "approved", e.ids.jordan, keyJordan)
		first := e.approval(t, id).decidedAt
		if first == nil {
			t.Fatal("decided_at is null after the first approve")
		}

		// The clock moves between the attempts, so a second decision would show
		// in decided_at.
		e.clock.Advance(time.Minute)
		wantProblem(t, "the second approve", e.decide(t, "approve", id, &jordan, empty), http.StatusConflict, "already-decided")
		e.clock.Advance(time.Minute)
		wantProblem(t, "the deny after it", e.decide(t, "deny", id, &jordan, empty), http.StatusConflict, "already-decided")

		if last := e.approval(t, id).decidedAt; last == nil || !last.Equal(*first) {
			t.Errorf("decided_at went from %s to %v, want it unchanged", first, last)
		}
	})

	t.Run("at once", func(t *testing.T) {
		id := e.openScene4(t)
		ctx := t.Context()
		start := make(chan struct{})
		answers := make([]response, 10)
		var wg sync.WaitGroup
		for i := range answers {
			verb := "approve"
			if i%2 == 1 {
				verb = "deny"
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				answers[i] = serve(ctx, e.public, publicURL+approvalPath(id, verb), consoleHeader(&jordan), []byte(`{}`))
			}()
		}
		close(start)
		wg.Wait()

		decided, conflicts := 0, 0
		for i, resp := range answers {
			switch {
			case resp.status == http.StatusOK:
				decided++
			case resp.status == http.StatusConflict && problemType(resp) == "already-decided":
				conflicts++
			default:
				t.Errorf("request %d answered %d, want 200 or 409 already-decided:\n%s", i+1, resp.status, resp.body)
			}
		}
		if decided != 1 || conflicts != 9 {
			t.Errorf("%d answered 200 and %d answered 409 already-decided, want exactly 1 and 9", decided, conflicts)
		}
		if n := e.tokens(t, id); n > 1 {
			t.Errorf("%d approvals.token rows hold its id, want at most one", n)
		}
	})

	t.Run("past its expiry", func(t *testing.T) {
		// Requested 25 hours ago, so it expired an hour ago, and nothing has ticked.
		id := e.mustOpen(t, e.sceneFour(e.clock.Now().Add(-25*time.Hour)))
		e.wantStatusOf(t, id, "pending")

		wantProblem(t, "approve", e.decide(t, "approve", id, &jordan, empty), http.StatusConflict, "expired")
		if n := e.tokens(t, id); n != 0 {
			t.Errorf("%d approvals.token rows hold its id, want none", n)
		}
	})

	t.Run("past its expiry, after a tick", func(t *testing.T) {
		id := e.mustOpen(t, e.sceneFour(e.clock.Now().Add(-25*time.Hour)))
		e.mustTick(t, e.notifier(t, e.service, nil))
		if got := e.approval(t, id).status; got != "expired" {
			t.Fatalf("setup: after a tick the approval is %s, want expired", got)
		}

		wantProblem(t, "approve", e.decide(t, "approve", id, &jordan, empty), http.StatusConflict, "expired")
		wantProblem(t, "deny", e.decide(t, "deny", id, &jordan, empty), http.StatusConflict, "expired")
		if n := e.tokens(t, id); n != 0 {
			t.Errorf("%d approvals.token rows hold its id, want none", n)
		}
	})

	t.Run("outside the pool, on a decided approval", func(t *testing.T) {
		id := e.openScene4(t)
		wantSummary(t, e.decide(t, "deny", id, &jordan, empty), id, "denied", e.ids.jordan, keyJordan)
		wantProblem(t, "maya.chen's approve", e.decide(t, "approve", id, &maya, empty), http.StatusForbidden, "not-an-approver")
	})
}
