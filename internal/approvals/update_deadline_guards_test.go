package approvals_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

// slowReadUpdater moves the clock when the update pass asks its channel, which
// the pass does after noting its start and before DueUpdates reads: a slow read.
type slowReadUpdater struct {
	*fakeUpdater
	read time.Duration
}

func (u *slowReadUpdater) Channel() string {
	u.clock.Add(u.read)
	return "teams"
}

// The guards in decision 6 that keep the update pass from stalling: its first
// UpdateCard call always starts, and a card skipped for its backoff makes no
// call, so a slow read can't defer every update (AURO-184, Thahsan's S1 on #548).
func TestUpdateDeadlineGuards(t *testing.T) {
	t.Run("a slow read still starts the first update", func(t *testing.T) {
		f := newFixture(t)
		l := &logs{}
		up := &slowReadUpdater{fakeUpdater: &fakeUpdater{clock: f.clock}, read: 4 * time.Second}
		n := f.notifier(t, nil, l)
		n.Updater = up
		for range 2 {
			id := f.open(t, 24*time.Hour)
			f.delivered(t, id)
			f.approveAsJordan(t, id)
			f.clock.Add(time.Second)
		}

		mustOnce(t, n)
		if got := len(up.updates); got != 1 {
			t.Errorf("%d updates sent after a 4-second read, want 1: the first always starts", got)
		}
		if d := l.events(t, "approvals.updates_deferred"); len(d) != 1 || d[0]["count"] != float64(1) {
			t.Errorf("approvals.updates_deferred lines: %v, want one with count 1", d)
		}
	})

	t.Run("a card skipped for its backoff isn't the first call", func(t *testing.T) {
		f := newFixture(t)
		l := &logs{}
		head := f.open(t, 24*time.Hour)
		f.delivered(t, head)
		f.approveAsJordan(t, head)
		up := &slowReadUpdater{fakeUpdater: &fakeUpdater{clock: f.clock, fails: map[uuid.UUID]int{head: 2}}}
		n := f.notifier(t, nil, l)
		n.Updater = up

		mustOnce(t, n) // the head's update fails: 3 s
		f.clock.Add(3 * time.Second)
		mustOnce(t, n) // and again: 6 s, so it's due 6 s from now

		next := f.open(t, 24*time.Hour)
		f.delivered(t, next)
		f.approveAsJordan(t, next)
		up.read = 3 * time.Second
		mustOnce(t, n) // the head is skipped for its backoff, and makes no call

		if got := len(up.tries(head)); got != 2 {
			t.Errorf("the head's update was tried %d times, want 2: the third tick skips it", got)
		}
		if got := len(up.tries(next)); got != 1 {
			t.Errorf("the next card's update was sent %d times on the third tick, want 1", got)
		}
	})
}
