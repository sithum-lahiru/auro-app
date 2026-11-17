package approvals_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/approvals"
)

// fakeSender records each card and answers from a script: the nth send gets
// the nth answer, and every send past the script gets the last.
type fakeSender struct {
	mu      sync.Mutex
	cards   []approvals.Card
	answers []sendAnswer
}

type sendAnswer struct {
	delivered bool
	refs      map[string]string
	err       error
	panics    bool
}

var sendDelivered = sendAnswer{delivered: true, refs: map[string]string{"conversation": "c-1"}}

func (s *fakeSender) Channel() string { return "teams" }

func (s *fakeSender) Send(_ context.Context, c approvals.Card) (bool, map[string]string, error) {
	s.mu.Lock()
	s.cards = append(s.cards, c)
	a := sendDelivered
	if len(s.answers) > 0 {
		a = s.answers[min(len(s.cards), len(s.answers))-1]
	}
	s.mu.Unlock()
	if a.panics {
		panic("northwind test panic")
	}
	return a.delivered, a.refs, a.err
}

// sentFor is how many sends named the approval.
func (s *fakeSender) sentFor(approval uuid.UUID) []approvals.Card {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []approvals.Card
	for _, c := range s.cards {
		if c.ApprovalID == approval {
			out = append(out, c)
		}
	}
	return out
}

func TestNotifierSends(t *testing.T) {
	t.Run("one card", func(t *testing.T) {
		f := newFixture(t)
		l, s := &logs{}, &fakeSender{}
		n := f.notifier(t, s, l)
		id := f.open(t, 24*time.Hour)
		mustOnce(t, n)
		got := s.sentFor(id)
		if len(got) != 1 || got[0].InboxURL != "https://auro.northwind.test/approvals" {
			t.Fatalf("sent %d cards (%+v), want one with the inbox link", len(got), got)
		}
		if n := f.count(t, `SELECT count(*) FROM approvals.notification WHERE id = $1 AND sent_at IS NOT NULL AND delivered_at IS NOT NULL`, got[0].NotificationID); n != 1 {
			t.Error("the card isn't recorded sent and delivered")
		}
		if lines := l.events(t, "approvals.notified"); len(lines) != 1 || lines[0]["delivered"] != true {
			t.Errorf("approvals.notified lines: %v, want one, delivered", lines)
		}
		mustOnce(t, n)
		if len(s.sentFor(id)) != 1 {
			t.Error("a sent card went again on the next tick")
		}
	})

	t.Run("a failed send waits 3 seconds, then twice as long each time, to 5 minutes", func(t *testing.T) {
		f := newFixture(t)
		l := &logs{}
		fail := sendAnswer{err: &approvals.StatusError{Status: 503}}
		s := &fakeSender{answers: []sendAnswer{fail, fail, fail, fail, fail, fail, fail, fail, fail, sendDelivered}}
		n := f.notifier(t, s, l)
		id := f.open(t, 24*time.Hour)
		mustOnce(t, n)
		waits := []time.Duration{3, 6, 12, 24, 48, 96, 192, 300, 300}
		for i, w := range waits {
			wait := w * time.Second
			f.clock.Add(wait - time.Second)
			mustOnce(t, n)
			if got := len(s.sentFor(id)); got != i+1 {
				t.Fatalf("send %d went %s early", i+2, time.Second)
			}
			f.clock.Add(time.Second)
			mustOnce(t, n)
			if got := len(s.sentFor(id)); got != i+2 {
				t.Fatalf("send %d didn't go after %s", i+2, wait)
			}
		}
		got := s.sentFor(id)
		for _, c := range got[1:] {
			if c.NotificationID != got[0].NotificationID {
				t.Fatal("a retry went with another notification")
			}
		}
		if n := f.count(t, `SELECT count(*) FROM approvals.notification WHERE approval_id = $1 AND sent_at IS NOT NULL`, id); n != 1 {
			t.Errorf("%d sent rows for the approval, want 1", n)
		}
		failed := l.events(t, "approvals.notify_failed")
		if len(failed) != len(waits) {
			t.Fatalf("%d approvals.notify_failed lines, want %d", len(failed), len(waits))
		}
		for i, line := range failed {
			if line["status"] != float64(503) || line["retry_in"] != (waits[i]*time.Second).String() {
				t.Errorf("line %d is %v, want status 503 and retry_in %s", i, line, waits[i]*time.Second)
			}
		}
	})

	t.Run("each kind of failure is logged by kind, never by its text", func(t *testing.T) {
		f := newFixture(t)
		l := &logs{}
		const secret = "northwind-error-text-41"
		s := &fakeSender{answers: []sendAnswer{
			{err: errors.Join(approvals.ErrBadAnswer, errors.New(secret))},
			{err: errors.New(secret)},
		}}
		n := f.notifier(t, s, l)
		f.open(t, 24*time.Hour)
		mustOnce(t, n)
		f.clock.Add(3 * time.Second)
		mustOnce(t, n)
		var kinds []any
		for _, line := range l.events(t, "approvals.notify_failed") {
			kinds = append(kinds, line["error_kind"])
		}
		if len(kinds) != 2 || kinds[0] != "bad_answer" || kinds[1] != "unreachable" {
			t.Errorf("error kinds %v, want bad_answer then unreachable", kinds)
		}
		if strings.Contains(l.String(), secret) {
			t.Error("the log holds an error's text")
		}
	})

	t.Run("an approver the channel can't reach gets one try", func(t *testing.T) {
		f := newFixture(t)
		s := &fakeSender{answers: []sendAnswer{{delivered: false, refs: map[string]string{}}}}
		n := f.notifier(t, s, &logs{})
		id := f.open(t, 24*time.Hour)
		for range 5 {
			mustOnce(t, n)
			f.clock.Add(time.Minute)
		}
		if got := len(s.sentFor(id)); got != 1 {
			t.Errorf("sent %d times, want once", got)
		}
		if n := f.count(t, `SELECT count(*) FROM approvals.notification WHERE approval_id = $1 AND sent_at IS NOT NULL AND delivered_at IS NULL`, id); n != 1 {
			t.Error("the card should be sent, and not delivered")
		}
	})

	t.Run("a card isn't retried once its approval closes", func(t *testing.T) {
		f := newFixture(t)
		s := &fakeSender{answers: []sendAnswer{{err: errors.New("down")}}}
		n := f.notifier(t, s, &logs{})
		id := f.open(t, 24*time.Hour)
		mustOnce(t, n)
		if _, err := f.svc.Decide(t.Context(), approvals.Decision{ApprovalID: id, Approve: true, By: approver}); err != nil {
			t.Fatal(err)
		}
		for range 5 {
			f.clock.Add(time.Minute)
			mustOnce(t, n)
		}
		if got := len(s.sentFor(id)); got != 1 {
			t.Errorf("sent %d times, want no retry after the decision", got)
		}
	})

	t.Run("a tick recovers from a panic", func(t *testing.T) {
		f := newFixture(t)
		l := &logs{}
		s := &fakeSender{answers: []sendAnswer{{panics: true}, sendDelivered}}
		n := f.notifier(t, s, l)
		id := f.open(t, 24*time.Hour)
		if _, err := n.Once(t.Context()); err == nil {
			t.Error("a panicking tick returned no error")
		}
		if lines := l.events(t, "approvals.tick_failed"); len(lines) != 1 || lines[0]["error_kind"] != "panic" {
			t.Errorf("approvals.tick_failed lines: %v, want one, a panic", lines)
		}
		mustOnce(t, n)
		if got := len(s.sentFor(id)); got != 2 {
			t.Errorf("sent %d times, want the card again on the next tick", got)
		}
	})
}
