package approvals_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/approvals"
)

// fakeUpdater records each card's update, with the clock's reading at each, and
// fails an approval's first updates as fails says.
type fakeUpdater struct {
	mu      sync.Mutex
	clock   *clock
	took    time.Duration     // moved on the clock per update, as a slow send does
	fails   map[uuid.UUID]int // by approval: how many of its updates fail before one goes through
	panics  int               // how many of the first updates panic
	updates []approvals.CardUpdate
	times   []time.Time
}

func (u *fakeUpdater) Channel() string { return "teams" }

func (u *fakeUpdater) UpdateCard(_ context.Context, c approvals.CardUpdate) (bool, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.updates = append(u.updates, c)
	if u.clock != nil {
		u.times = append(u.times, u.clock.Now())
		u.clock.Add(u.took)
	}
	if u.panics > 0 {
		u.panics--
		panic("northwind test panic")
	}
	if u.fails[c.ApprovalID] > 0 {
		u.fails[c.ApprovalID]--
		return false, &approvals.StatusError{Status: 503}
	}
	return true, nil
}

// tries are when each update of the approval was sent.
func (u *fakeUpdater) tries(approval uuid.UUID) []time.Time {
	u.mu.Lock()
	defer u.mu.Unlock()
	var out []time.Time
	for i, c := range u.updates {
		if c.ApprovalID == approval {
			out = append(out, u.times[i])
		}
	}
	return out
}

// delivered adds a teams card of the approval to Jordan, delivered with refs, as
// Sent records one.
func (f *fixture) delivered(t *testing.T, approval uuid.UUID) uuid.UUID {
	t.Helper()
	id := f.card(t, approval, approver)
	f.exec(t, `UPDATE approvals.notification
		SET delivered_at = sent_at, refs = '{"conversation": "c-193", "activity": "a-193"}' WHERE id = $1`, id)
	return id
}

func TestDueUpdates(t *testing.T) {
	t.Run("a full row", func(t *testing.T) {
		f := newFixture(t)
		id := f.openForMaya(t)
		card := f.delivered(t, id)
		f.approveAsJordan(t, id)
		due, err := f.svc.DueUpdates(t.Context(), "teams")
		if err != nil || len(due) != 1 {
			t.Fatalf("DueUpdates: %d updates, err %v, want one", len(due), err)
		}
		u := due[0]
		if u.NotificationID != card || u.ApprovalID != id || u.Status != "approved" || u.Action != "write" {
			t.Errorf("the update is %+v, want Jordan's card of the approved approval", u)
		}
		if u.Refs["conversation"] != "c-193" || u.Refs["activity"] != "a-193" {
			t.Errorf("refs %v, want the card's", u.Refs)
		}
		if u.DecidedBy == nil || u.DecidedBy.ID != approver || u.DecidedAt == nil || !u.ClosedAt.Equal(*u.DecidedAt) {
			t.Errorf("decided by %+v at %v, closed at %v, want Jordan, closed when he decided", u.DecidedBy, u.DecidedAt, u.ClosedAt)
		}
		if u.Actor.ID != agent || u.OnBehalfOf == nil || u.OnBehalfOf.ID != maya ||
			u.Resource == nil || u.Resource.ID != resource || u.Rule == nil || u.Rule.ID != rule || u.Rule.Key == "" {
			t.Errorf("actor %+v, for %+v, resource %+v, rule %+v, want scene 4's", u.Actor, u.OnBehalfOf, u.Resource, u.Rule)
		}
	})

	t.Run("an expired row has no decider, and closed at its expiry", func(t *testing.T) {
		f := newFixture(t)
		id := f.open(t, 24*time.Hour)
		f.delivered(t, id)
		f.clock.Add(24*time.Hour + time.Minute)
		if _, err := f.svc.Expire(t.Context()); err != nil {
			t.Fatal(err)
		}
		var expires time.Time
		if err := f.d.Pool.QueryRow(t.Context(), `SELECT expires_at FROM approvals.approval WHERE id = $1`, id).Scan(&expires); err != nil {
			t.Fatal(err)
		}
		due, err := f.svc.DueUpdates(t.Context(), "teams")
		if err != nil || len(due) != 1 {
			t.Fatalf("DueUpdates: %d updates, err %v, want one", len(due), err)
		}
		if u := due[0]; u.Status != "expired" || u.DecidedBy != nil || u.DecidedAt != nil || !u.ClosedAt.Equal(expires) {
			t.Errorf("the update is %+v, want expired, with no decider, closed at %v", u, expires)
		}
	})

	t.Run("update sent records a card once", func(t *testing.T) {
		f := newFixture(t)
		id := f.open(t, 24*time.Hour)
		card := f.delivered(t, id)
		f.approveAsJordan(t, id)
		if err := f.svc.UpdateSent(t.Context(), card); err != nil {
			t.Fatalf("UpdateSent: %v", err)
		}
		if c := f.count(t, `SELECT count(*) FROM approvals.notification WHERE id = $1 AND update_sent_at IS NOT NULL`, card); c != 1 {
			t.Error("the card's update isn't recorded")
		}
		if err := f.svc.UpdateSent(t.Context(), card); err == nil {
			t.Error("a second UpdateSent for the same card succeeded, want an error")
		}
		if due, err := f.svc.DueUpdates(t.Context(), "teams"); err != nil || len(due) != 0 {
			t.Errorf("DueUpdates: %d updates, err %v, want none once recorded", len(due), err)
		}
	})

	t.Run("due updates needs a channel", func(t *testing.T) {
		if _, err := newFixture(t).svc.DueUpdates(t.Context(), ""); err == nil {
			t.Error("DueUpdates with no channel succeeded, want an error")
		}
	})
}

func TestNotifierUpdates(t *testing.T) {
	t.Run("an updater with no sender", func(t *testing.T) {
		f := newFixture(t)
		l, up := &logs{}, &fakeUpdater{}
		n := f.notifier(t, nil, l)
		n.Updater = up
		id := f.open(t, 24*time.Hour)
		card := f.delivered(t, id)
		f.approveAsJordan(t, id)
		pending := f.open(t, 24*time.Hour)
		mustOnce(t, n)

		if len(up.updates) != 1 || up.updates[0].NotificationID != card {
			t.Fatalf("updates: %+v, want one, for Jordan's card", up.updates)
		}
		if c := f.count(t, `SELECT count(*) FROM approvals.notification WHERE approval_id = $1`, pending); c != 0 {
			t.Errorf("%d card rows for a pending approval, want none without a Sender", c)
		}
		if lines := l.events(t, "approvals.card_updated"); len(lines) != 1 || lines[0]["delivered"] != true {
			t.Errorf("approvals.card_updated lines: %v, want one, delivered", lines)
		}
	})

	t.Run("the updates' backoff", func(t *testing.T) {
		f := newFixture(t)
		l := &logs{}
		failing, fine := f.open(t, 24*time.Hour), f.open(t, 24*time.Hour)
		for _, id := range []uuid.UUID{failing, fine} {
			f.delivered(t, id)
			f.approveAsJordan(t, id)
		}
		up := &fakeUpdater{clock: f.clock, fails: map[uuid.UUID]int{failing: 3}}
		n := f.notifier(t, nil, l)
		n.Updater = up
		start := f.clock.Now()
		for range 30 {
			mustOnce(t, n)
			f.clock.Add(time.Second)
		}

		if got := up.tries(fine); len(got) != 1 || !got[0].Equal(start) {
			t.Errorf("the other card's update went at %v, want once, on the first tick", got)
		}
		got := up.tries(failing)
		want := []time.Duration{0, 3, 9, 21} // after 3, 6 and 12 seconds
		if len(got) != len(want) {
			t.Fatalf("the failing card's update was sent %d times, want %d", len(got), len(want))
		}
		for i, w := range want {
			if d := got[i].Sub(start); d != w*time.Second {
				t.Errorf("try %d went at +%s, want +%s", i+1, d, w*time.Second)
			}
		}
		failed := l.events(t, "approvals.update_failed")
		if len(failed) != 3 {
			t.Fatalf("%d approvals.update_failed lines, want 3", len(failed))
		}
		for i, line := range failed {
			if wait := (want[i+1] - want[i]) * time.Second; line["status"] != float64(503) || line["retry_in"] != wait.String() {
				t.Errorf("line %d is %v, want status 503 and retry_in %s", i, line, wait)
			}
		}
	})

	t.Run("an update past its window in the same pass stays unsent", func(t *testing.T) {
		f := newFixture(t)
		first, second := f.open(t, 24*time.Hour), f.open(t, 24*time.Hour)
		for _, id := range []uuid.UUID{first, second} {
			f.delivered(t, id)
			f.approveAsJordan(t, id)
		}
		// Each update takes 10 s, so the second card's turn comes after its hour.
		up := &fakeUpdater{clock: f.clock, took: 10 * time.Second}
		n := f.notifier(t, nil, &logs{})
		n.Updater = up
		f.clock.Add(approvals.UpdateWithin - 5*time.Second)
		mustOnce(t, n)

		if got := len(up.updates); got != 1 {
			t.Fatalf("the updater got %d updates, want only the one still in its window", got)
		}
		both := []uuid.UUID{first, second}
		if c := f.count(t, `SELECT count(*) FROM approvals.notification WHERE approval_id = ANY($1) AND update_sent_at IS NULL`, both); c != 1 {
			t.Errorf("%d cards' updates unrecorded, want the late one", c)
		}
	})

	// The approvals spec's "The update pass stops at its deadline" (AURO-218,
	// AURO-184 decision 6).
	for _, tc := range []struct {
		name     string
		took     time.Duration // per update
		perTick  int
		deferred bool
	}{
		{"Teams is slow", 8 * time.Second, 1, true},
		{"Teams is quick", 0, 10, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			l, up := &logs{}, &fakeUpdater{took: tc.took}
			up.clock = f.clock
			n := f.notifier(t, nil, l)
			n.Updater = up
			var closed []uuid.UUID // in closed_at order
			for range 10 {
				id := f.open(t, 24*time.Hour)
				f.delivered(t, id)
				f.approveAsJordan(t, id)
				closed = append(closed, id)
				f.clock.Add(time.Second)
			}

			for tick := range 2 {
				start := f.clock.Now()
				mustOnce(t, n)
				// The deadline, then one update in flight: 3 s plus 8 s at most.
				if took := f.clock.Now().Sub(start); took > 11*time.Second {
					t.Errorf("tick %d's update pass took %s, want 11s at most", tick+1, took)
				}
			}
			want := min(2*tc.perTick, len(closed))
			if len(up.updates) != want {
				t.Fatalf("%d updates sent over two ticks, want %d", len(up.updates), want)
			}
			for i, u := range up.updates {
				if u.ApprovalID != closed[i] {
					t.Errorf("update %d is for approval %s, want %s: closed_at order", i+1, u.ApprovalID, closed[i])
				}
			}
			deferred := l.events(t, "approvals.updates_deferred")
			if tc.deferred && (len(deferred) != 2 || deferred[0]["count"] != float64(9) || deferred[1]["count"] != float64(8)) {
				t.Errorf("approvals.updates_deferred lines: %v, want counts 9 then 8", deferred)
			}
			if !tc.deferred && len(deferred) != 0 {
				t.Errorf("approvals.updates_deferred lines: %v, want none when every update is quick", deferred)
			}
			if lines := l.events(t, "approvals.update_failed"); len(lines) != 0 {
				t.Errorf("approvals.update_failed lines: %v, want none: a deferred update isn't a failure", lines)
			}
		})
	}

	t.Run("a failed notice pass before the updates", func(t *testing.T) {
		f := newFixture(t)
		up := &fakeUpdater{}
		n := f.notifier(t, nil, &logs{})
		n.Teller, n.Updater = &noChannelTeller{}, up
		id := f.open(t, 24*time.Hour)
		f.delivered(t, id)
		f.approveAsJordan(t, id)

		held, err := n.Once(t.Context())
		if !held || err == nil {
			t.Fatalf("Once: held %v, err %v, want the lock and the notice pass's error", held, err)
		}
		if got := len(up.updates); got != 1 {
			t.Errorf("the updater got %d updates after the notice pass failed, want 1", got)
		}
	})
}
