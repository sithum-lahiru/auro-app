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
	mu       sync.Mutex
	cards    []approvals.Card
	answers  []sendAnswer
	panicFor uuid.UUID // every send of this approval's card panics, whatever the script says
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
	if a.panics || c.ApprovalID == s.panicFor {
		panic("northwind test panic")
	}
	return a.delivered, a.refs, a.err
}

// panickingChannelSender panics when asked its channel, as a fault outside any
// one send would.
type panickingChannelSender struct{ fakeSender }

func (*panickingChannelSender) Channel() string { panic("northwind test panic") }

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

	// A send that panics is a failed send: it backs off, and the tick goes on
	// (AURO-184, decision 3). It was a failed tick, retried on the very next.
	t.Run("a send that panics backs off as a failed one does", func(t *testing.T) {
		f := newFixture(t)
		l := &logs{}
		s := &fakeSender{answers: []sendAnswer{{panics: true}, sendDelivered}}
		n := f.notifier(t, s, l)
		id := f.open(t, 24*time.Hour)
		mustOnce(t, n)
		lines := l.events(t, "approvals.notify_failed")
		if len(lines) != 1 || lines[0]["error_kind"] != "panic" || lines[0]["retry_in"] != "3s" {
			t.Errorf("approvals.notify_failed lines: %v, want one, a panic, retried in 3s", lines)
		}
		if lines := l.events(t, "approvals.tick_failed"); len(lines) != 0 {
			t.Errorf("approvals.tick_failed lines: %v, want none: the tick went on", lines)
		}
		mustOnce(t, n)
		if got := len(s.sentFor(id)); got != 1 {
			t.Errorf("sent %d times before the clock moved, want 1: the card is backing off", got)
		}
		f.clock.Add(firstRetry)
		mustOnce(t, n)
		if got := len(s.sentFor(id)); got != 2 {
			t.Errorf("sent %d times, want the card again once its 3 seconds are up", got)
		}
		if strings.Contains(l.String(), "northwind test panic") {
			t.Error("a log line holds the panic's value")
		}
	})
}

// firstRetry is the notifier's first wait after a failed send.
const firstRetry = 3 * time.Second

// The approvals spec's "A panic stops only its own send or its own pass"
// (AURO-184, decisions 3 and 4).
func TestNotifierPanics(t *testing.T) {
	t.Run("a card that always panics", func(t *testing.T) {
		f := newFixture(t)
		l, tl := &logs{}, &fakeTeller{}
		first, second := f.open(t, 24*time.Hour), f.open(t, 24*time.Hour)
		forMaya := f.openForMaya(t)
		f.approveAsJordan(t, forMaya)
		s := &fakeSender{panicFor: first}
		n := f.notifier(t, s, l)
		n.Teller = tl

		held, err := n.Once(t.Context())
		if !held || err != nil {
			t.Fatalf("Once: held %v, err %v; want the lock and no error", held, err)
		}
		if got := len(s.sentFor(second)); got != 1 {
			t.Errorf("the second approval's card was sent %d times, want 1", got)
		}
		if got := tl.count(); got != 1 {
			t.Errorf("the teller got %d notices, want Maya's", got)
		}
		tried := s.sentFor(first)
		if len(tried) != 1 {
			t.Fatalf("the first approval's card was tried %d times, want 1", len(tried))
		}
		lines := l.events(t, "approvals.notify_failed")
		if len(lines) != 1 || lines[0]["notification_id"] != tried[0].NotificationID.String() || lines[0]["error_kind"] != "panic" {
			t.Errorf("approvals.notify_failed lines: %v, want one for %s, a panic", lines, tried[0].NotificationID)
		}

		f.clock.Add(firstRetry)
		mustOnce(t, n)
		if got := len(s.sentFor(first)); got != 2 {
			t.Errorf("the first approval's card was tried %d times, want it tried again after 3 seconds", got)
		}
	})

	t.Run("a pass that panics", func(t *testing.T) {
		f := newFixture(t)
		l, tl, up := &logs{}, &fakeTeller{}, &fakeUpdater{}
		closed := f.open(t, 24*time.Hour)
		f.delivered(t, closed)
		f.approveAsJordan(t, closed)
		forMaya := f.openForMaya(t)
		f.approveAsJordan(t, forMaya)
		n := f.notifier(t, &panickingChannelSender{}, l)
		n.Teller, n.Updater = tl, up

		held, err := n.Once(t.Context())
		if !held || err == nil {
			t.Fatalf("Once: held %v, err %v; want the lock and the card pass's error", held, err)
		}
		if got := tl.count(); got != 1 {
			t.Errorf("the teller got %d notices after the card pass panicked, want Maya's", got)
		}
		if got := len(up.updates); got != 1 {
			t.Errorf("the updater got %d updates after the card pass panicked, want 1", got)
		}
		lines := l.events(t, "approvals.tick_failed")
		if len(lines) != 1 || lines[0]["error_kind"] != "panic" || lines[0]["pass"] != "cards" {
			t.Errorf("approvals.tick_failed lines: %v, want one, a panic in the cards pass", lines)
		}
		if strings.Contains(l.String(), "northwind test panic") {
			t.Error("a log line holds the panic's value")
		}
	})

	t.Run("a notice or an update that panics backs off too", func(t *testing.T) {
		f := newFixture(t)
		l := &logs{}
		tl := &fakeTeller{answers: []sendAnswer{{panics: true}, sendDelivered}}
		up := &fakeUpdater{panics: 1}
		closed := f.open(t, 24*time.Hour)
		f.delivered(t, closed)
		f.approveAsJordan(t, closed)
		forMaya := f.openForMaya(t)
		f.approveAsJordan(t, forMaya)
		n := f.notifier(t, nil, l)
		n.Teller, n.Updater = tl, up

		mustOnce(t, n)
		for _, msg := range []string{"approvals.tell_failed", "approvals.update_failed"} {
			if lines := l.events(t, msg); len(lines) != 1 || lines[0]["error_kind"] != "panic" {
				t.Errorf("%s lines: %v, want one, a panic", msg, lines)
			}
		}
		f.clock.Add(firstRetry)
		mustOnce(t, n)
		if tl.count() != 2 || len(up.updates) != 2 {
			t.Errorf("after 3 seconds: %d notices and %d updates sent, want each tried again", tl.count(), len(up.updates))
		}
		if lines := l.events(t, "approvals.told"); len(lines) != 1 {
			t.Errorf("approvals.told lines: %v, want Maya's notice sent on its second try", lines)
		}
	})
}
