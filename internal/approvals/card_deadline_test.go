package approvals_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/approvals"
)

// timedSender is a fakeSender that moves the clock: read when the card pass
// asks its channel, which it does after noting its start and before Claim
// reads, as a slow Claim would, and took for each send, as a slow bot would.
// It fails an approval's first sends as fails says.
type timedSender struct {
	*fakeSender
	clock      *clock
	read, took time.Duration
	fails      map[uuid.UUID]int // by approval: how many of its sends fail before one goes through
}

func (s *timedSender) Channel() string {
	s.clock.Add(s.read)
	return "teams"
}

func (s *timedSender) Send(ctx context.Context, c approvals.Card) (bool, map[string]string, error) {
	delivered, refs, err := s.fakeSender.Send(ctx, c)
	s.clock.Add(s.took)
	if s.fails[c.ApprovalID] > 0 {
		s.fails[c.ApprovalID]--
		return false, nil, &approvals.StatusError{Status: 503}
	}
	return delivered, refs, err
}

// The approvals spec's "The card pass stops at its deadline" (AURO-254).
func TestCardDeadline(t *testing.T) {
	for _, tc := range []struct {
		name     string
		took     time.Duration // per send
		perTick  int
		deferred []float64 // each tick's approvals.cards_deferred count
	}{
		{"Teams is slow for cards", 8 * time.Second, 3, []float64{7, 4}},
		{"Teams is quick for cards", 0, 10, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			l := &logs{}
			s := &timedSender{fakeSender: &fakeSender{}, clock: f.clock, took: tc.took}
			n := f.notifier(t, s, l)
			var requested []uuid.UUID // in requested_at order
			for range 10 {
				requested = append(requested, f.open(t, 24*time.Hour))
				f.clock.Add(time.Second)
			}

			for tick := range 2 {
				start := f.clock.Now()
				mustOnce(t, n)
				// The deadline, then one send in flight: 20 s plus 8 s at most.
				if took := f.clock.Now().Sub(start); took > 28*time.Second {
					t.Errorf("tick %d's card pass took %s, want 28s at most", tick+1, took)
				}
				if want := min((tick+1)*tc.perTick, len(requested)); len(s.cards) != want {
					t.Fatalf("%d cards sent by the end of tick %d, want %d", len(s.cards), tick+1, want)
				}
			}
			for i, c := range s.cards {
				if c.ApprovalID != requested[i] {
					t.Errorf("card %d is for approval %s, want %s: requested_at order", i+1, c.ApprovalID, requested[i])
				}
			}
			var counts []float64
			for _, line := range l.events(t, "approvals.cards_deferred") {
				count, _ := line["count"].(float64)
				counts = append(counts, count)
			}
			if !slices.Equal(counts, tc.deferred) {
				t.Errorf("approvals.cards_deferred counts %v, want %v", counts, tc.deferred)
			}
			if lines := l.events(t, "approvals.notify_failed"); len(lines) != 0 {
				t.Errorf("approvals.notify_failed lines: %v, want none: a deferred card isn't a failure", lines)
			}
		})
	}
}

// The guards in design.md, decision 3, that keep the card pass from stalling:
// its first Send call always starts, and a card skipped for its backoff makes
// no call, so a slow Claim can't defer every card (AURO-254).
func TestCardDeadlineGuards(t *testing.T) {
	t.Run("a slow claim still sends the first card", func(t *testing.T) {
		f := newFixture(t)
		l := &logs{}
		s := &timedSender{fakeSender: &fakeSender{}, clock: f.clock, read: 21 * time.Second}
		n := f.notifier(t, s, l)
		f.open(t, 24*time.Hour)
		f.clock.Add(time.Second)
		f.open(t, 24*time.Hour)

		mustOnce(t, n)
		if got := len(s.cards); got != 1 {
			t.Errorf("%d cards sent after a 21-second claim, want 1: the first always starts", got)
		}
		if d := l.events(t, "approvals.cards_deferred"); len(d) != 1 || d[0]["count"] != float64(1) {
			t.Errorf("approvals.cards_deferred lines: %v, want one with count 1", d)
		}
	})

	t.Run("a card skipped for its backoff isn't the first call", func(t *testing.T) {
		f := newFixture(t)
		l := &logs{}
		head := f.open(t, 24*time.Hour)
		s := &timedSender{fakeSender: &fakeSender{}, clock: f.clock, fails: map[uuid.UUID]int{head: 4}}
		n := f.notifier(t, s, l)

		// The head's send fails four times, waiting 3, 6 and 12 seconds between,
		// so it's due 24 seconds after the fourth.
		for _, wait := range []time.Duration{3, 6, 12} {
			mustOnce(t, n)
			f.clock.Add(wait * time.Second)
		}
		mustOnce(t, n)

		next := f.open(t, 24*time.Hour)
		s.read = 21 * time.Second
		mustOnce(t, n) // the head is skipped for its backoff, and makes no call

		if got := len(s.sentFor(head)); got != 4 {
			t.Errorf("the head's card was tried %d times, want 4: the fifth tick skips it", got)
		}
		if got := len(s.sentFor(next)); got != 1 {
			t.Errorf("the next card was sent %d times on the fifth tick, want 1", got)
		}
	})
}
