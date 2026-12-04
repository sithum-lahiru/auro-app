package approvals_test

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/approvals"
)

// fakeTeller records each notice and answers from a script, as fakeSender does
// for cards: the nth notice gets the nth answer, and every one past the script
// gets the last.
type fakeTeller struct {
	mu      sync.Mutex
	at      []time.Time // the clock's reading at each Tell
	notices []approvals.Notice
	answers []sendAnswer
	clock   *clock
	took    time.Duration // moved on the clock per Tell, as a slow send does
}

func (t *fakeTeller) Channel() string { return "teams" }

func (t *fakeTeller) Tell(_ context.Context, n approvals.Notice) (bool, map[string]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.notices = append(t.notices, n)
	if t.clock != nil {
		t.at = append(t.at, t.clock.Now())
		t.clock.Add(t.took)
	}
	a := sendDelivered
	if len(t.answers) > 0 {
		a = t.answers[min(len(t.notices), len(t.answers))-1]
	}
	if a.panics {
		panic("northwind test panic")
	}
	return a.delivered, a.refs, a.err
}

func (t *fakeTeller) count() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.notices)
}

// openForMaya opens scene 4's approval acting for Maya Chen, at the clock's
// now, and commits it. Jordan Blake is its pool.
func (f *fixture) openForMaya(t *testing.T) uuid.UUID {
	t.Helper()
	r, person := resource, maya
	o := approvals.Opening{
		ID: uuid.Must(uuid.NewV7()), PendingDecisionID: uuid.Must(uuid.NewV7()), RequestedAt: f.clock.Now(),
		Approvers: "finance-leads", Expires: 24 * time.Hour, ActorID: agent, OnBehalfOfID: &person, Action: "write",
		ResourceID: &r, RuleID: rule, PolicyID: policy, ApplyID: apply, Reason: reason,
	}
	tx, err := f.authorizer.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := approvals.Open(t.Context(), tx, o); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	return o.ID
}

func (f *fixture) approveAsJordan(t *testing.T, approval uuid.UUID) {
	t.Helper()
	if _, err := f.svc.Decide(t.Context(), approvals.Decision{ApprovalID: approval, Approve: true, By: approver}); err != nil {
		t.Fatalf("Decide: %v", err)
	}
}

// noChannelSender makes Claim fail: Claim refuses an empty channel.
type noChannelSender struct{ fakeSender }

func (*noChannelSender) Channel() string { return "" }

// noChannelTeller is a Teller with no channel, as a misconfigured one would be.
type noChannelTeller struct{ fakeTeller }

func (*noChannelTeller) Channel() string { return "" }

func TestNotifierTells(t *testing.T) {
	t.Run("a teller without a sender", func(t *testing.T) {
		f := newFixture(t)
		l, tl := &logs{}, &fakeTeller{}
		n := f.notifier(t, nil, l)
		n.Teller = tl
		id := f.openForMaya(t)
		f.approveAsJordan(t, id)
		mustOnce(t, n)

		if got := tl.count(); got != 1 {
			t.Fatalf("the teller got %d notices, want 1", got)
		}
		if got := tl.notices[0]; got.ApprovalID != id || got.Status != "approved" || got.RetryExpiresAt == nil {
			t.Errorf("the notice is %+v, want the approved approval with its retry window", got)
		}
		if c := f.count(t, `SELECT count(*) FROM approvals.notification WHERE approval_id = $1`, id); c != 0 {
			t.Errorf("%d card rows for the approval, want none without a Sender", c)
		}
		if c := f.count(t, `SELECT count(*) FROM approvals.requester_notice WHERE approval_id = $1 AND sent_at IS NOT NULL`, id); c != 1 {
			t.Errorf("%d sent notices for the approval, want 1", c)
		}
	})

	t.Run("the backoff, while cards are sent on the same ticks", func(t *testing.T) {
		f := newFixture(t)
		l := &logs{}
		fail := sendAnswer{err: &approvals.StatusError{Status: 503}}
		tl := &fakeTeller{clock: f.clock, answers: []sendAnswer{fail, fail, fail, fail, fail, sendDelivered}}
		// Each tick opens a fresh approval for nobody, so the card pass has a
		// card to send, and rebuilds its own map, on every tick.
		s := &fakeSender{}
		n := f.notifier(t, s, l)
		n.Teller = tl
		id := f.openForMaya(t)
		f.approveAsJordan(t, id)
		start := f.clock.Now()
		for range 100 {
			f.open(t, 24*time.Hour)
			mustOnce(t, n)
			f.clock.Add(time.Second)
		}
		s.mu.Lock()
		cards := len(s.cards)
		s.mu.Unlock()
		if cards != 100 {
			t.Errorf("%d cards went out over the 100 ticks, want one a tick", cards)
		}
		tl.mu.Lock()
		at := append([]time.Time(nil), tl.at...)
		tl.mu.Unlock()
		if len(at) != 6 {
			t.Fatalf("the teller was called %d times in 100 seconds, want 6", len(at))
		}
		want := []time.Duration{0, 3, 9, 21, 45, 93} // after 3, 6, 12, 24 and 48 seconds
		for i, w := range want {
			if got := at[i].Sub(start); got != w*time.Second {
				t.Errorf("try %d went at +%s, want +%s", i+1, got, w*time.Second)
			}
		}
		failed := l.events(t, "approvals.tell_failed")
		if len(failed) != 5 {
			t.Fatalf("%d approvals.tell_failed lines, want 5", len(failed))
		}
		for i, line := range failed {
			if line["status"] != float64(503) || line["retry_in"] != ((want[i+1]-want[i])*time.Second).String() {
				t.Errorf("line %d is %v, want status 503 and retry_in %s", i, line, (want[i+1]-want[i])*time.Second)
			}
		}
	})

	// The approvals spec's "A notice's last try falls inside its window"
	// (AURO-184, decision 5). Answers are scripted by try, so "down until
	// T+11:22" is the first nine tries failing: the ninth goes at +681 s.
	fail := sendAnswer{err: &approvals.StatusError{Status: 503}}
	for _, tc := range []struct {
		name    string
		answers []sendAnswer
		sent    bool
	}{
		{"the bot comes back late", append(slices.Repeat([]sendAnswer{fail}, 9), sendDelivered), true},
		{"the last try fails too", []sendAnswer{fail}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			l := &logs{}
			tl := &fakeTeller{clock: f.clock, answers: tc.answers}
			n := f.notifier(t, nil, l)
			n.Teller = tl
			id := f.openForMaya(t)
			f.approveAsJordan(t, id)
			start := f.clock.Now()
			for f.clock.Now().Before(start.Add(approvals.RetryWindow)) {
				mustOnce(t, n)
				f.clock.Add(3 * time.Second)
			}

			tl.mu.Lock()
			at := append([]time.Time(nil), tl.at...)
			tl.mu.Unlock()
			// After 3 s doubling to 5 minutes, then held at T+14:00, one minute
			// before the window closes, where the backoff would say +981 s.
			want := []time.Duration{0, 3, 9, 21, 45, 93, 189, 381, 681, 840}
			if len(at) != len(want) {
				t.Fatalf("the teller was called %d times, want %d", len(at), len(want))
			}
			for i, w := range want {
				if got := at[i].Sub(start); got != w*time.Second {
					t.Errorf("try %d went at +%s, want +%s", i+1, got, w*time.Second)
				}
			}
			failed := l.events(t, "approvals.tell_failed")
			if len(failed) < 9 || failed[8]["retry_in"] != "2m39s" {
				t.Errorf("the ninth approvals.tell_failed line is %v, want retry_in 2m39s, the wait to T+14:00", failed)
			}
			sent := f.count(t, `SELECT count(*) FROM approvals.requester_notice WHERE approval_id = $1 AND sent_at IS NOT NULL`, id) == 1
			if sent != tc.sent {
				t.Errorf("the notice is sent: %v, want %v", sent, tc.sent)
			}
		})
	}

	t.Run("a failed card pass", func(t *testing.T) {
		f := newFixture(t)
		l, tl := &logs{}, &fakeTeller{}
		n := f.notifier(t, &noChannelSender{}, l)
		n.Teller = tl
		id := f.openForMaya(t)
		f.approveAsJordan(t, id)

		held, err := n.Once(t.Context())
		if !held || err == nil {
			t.Fatalf("Once: held %v, err %v, want the lock and Claim's error", held, err)
		}
		if got := tl.count(); got != 1 {
			t.Errorf("the teller got %d notices after the card pass failed, want 1", got)
		}
		lines := l.events(t, "approvals.tick_failed")
		if len(lines) != 1 || lines[0]["error_kind"] != "claim" {
			t.Errorf("approvals.tick_failed lines: %v, want one with error_kind claim", lines)
		}
	})

	t.Run("a deny carries no retry window", func(t *testing.T) {
		f := newFixture(t)
		tl := &fakeTeller{}
		n := f.notifier(t, nil, &logs{})
		n.Teller = tl
		id := f.openForMaya(t)
		if _, err := f.svc.Decide(t.Context(), approvals.Decision{ApprovalID: id, By: approver}); err != nil {
			t.Fatalf("Decide: %v", err)
		}
		// A deny never gets a token. One is added by hand, so only the guard in
		// DueNotices keeps its expiry off the notice.
		f.exec(t, `INSERT INTO approvals.token (id, approval_id, token_hash, issued_at, expires_at)
			VALUES ($1, $2, sha256(convert_to($3, 'UTF8')), now(), now() + interval '15 minutes')`,
			uuid.Must(uuid.NewV7()), id, id.String())
		mustOnce(t, n)
		if tl.count() != 1 || tl.notices[0].Status != "denied" || tl.notices[0].RetryExpiresAt != nil {
			t.Errorf("notices: %+v, want one denied notice with no retry window", tl.notices)
		}
	})

	t.Run("told needs a channel", func(t *testing.T) {
		f := newFixture(t)
		if err := f.svc.Told(t.Context(), uuid.Must(uuid.NewV7()), "", true, nil); err == nil {
			t.Error("Told with no channel succeeded, want an error")
		}
	})
	t.Run("a notice past its window in the same pass stays unsent", func(t *testing.T) {
		f := newFixture(t)
		// Each send takes 10 s, so the second notice's turn comes after its window.
		tl := &fakeTeller{clock: f.clock, took: 10 * time.Second}
		n := f.notifier(t, nil, &logs{})
		n.Teller = tl
		first, second := f.openForMaya(t), f.openForMaya(t)
		f.approveAsJordan(t, first)
		f.approveAsJordan(t, second)
		f.clock.Add(approvals.RetryWindow - 5*time.Second)
		mustOnce(t, n)

		if got := tl.count(); got != 1 {
			t.Fatalf("the teller got %d notices, want only the one still in its window", got)
		}
		both := []uuid.UUID{first, second}
		if c := f.count(t, `SELECT count(*) FROM approvals.requester_notice WHERE approval_id = ANY($1) AND sent_at IS NULL`, both); c != 1 {
			t.Errorf("%d notices unsent, want the late one", c)
		}
	})

	t.Run("a card's backoff survives the notice pass", func(t *testing.T) {
		f := newFixture(t)
		fail := sendAnswer{err: &approvals.StatusError{Status: 503}}
		s := &fakeSender{answers: []sendAnswer{fail, fail, sendDelivered}}
		n := f.notifier(t, s, &logs{})
		n.Teller = &fakeTeller{}
		id := f.open(t, 24*time.Hour)
		var sentAt []int
		for sec := range 12 {
			before := len(s.sentFor(id))
			mustOnce(t, n)
			if len(s.sentFor(id)) > before {
				sentAt = append(sentAt, sec)
			}
			f.clock.Add(time.Second)
		}
		if want := []int{0, 3, 9}; !slices.Equal(sentAt, want) {
			t.Errorf("the card went at +%vs, want +%vs: 3 s, then 6 s", sentAt, want)
		}
	})

	t.Run("a teller with no channel sends nothing", func(t *testing.T) {
		f := newFixture(t)
		l, tl := &logs{}, &noChannelTeller{}
		n := f.notifier(t, nil, l)
		n.Teller = tl
		id := f.openForMaya(t)
		f.approveAsJordan(t, id)

		held, err := n.Once(t.Context())
		if !held || err == nil {
			t.Fatalf("Once: held %v, err %v, want the lock and an error", held, err)
		}
		if got := tl.count(); got != 0 {
			t.Errorf("the teller got %d notices, want none without a channel", got)
		}
		if lines := l.events(t, "approvals.tick_failed"); len(lines) != 1 || lines[0]["error_kind"] != "channel" {
			t.Errorf("approvals.tick_failed lines: %v, want one with error_kind channel", lines)
		}
	})

	t.Run("told records a notice once, with empty refs for none", func(t *testing.T) {
		f := newFixture(t)
		id := f.openForMaya(t)
		f.approveAsJordan(t, id)
		due, err := f.svc.DueNotices(t.Context())
		if err != nil || len(due) != 1 {
			t.Fatalf("DueNotices: %d notices, err %v, want one", len(due), err)
		}
		if err := f.svc.Told(t.Context(), due[0].NoticeID, "teams", true, nil); err != nil {
			t.Fatalf("Told: %v", err)
		}
		if c := f.count(t, `SELECT count(*) FROM approvals.requester_notice
			WHERE id = $1 AND channel = 'teams' AND refs = '{}'::jsonb AND sent_at IS NOT NULL AND delivered_at IS NOT NULL`,
			due[0].NoticeID); c != 1 {
			t.Error("the notice isn't recorded sent and delivered on teams, with empty refs")
		}
		if err := f.svc.Told(t.Context(), due[0].NoticeID, "teams", false, nil); err == nil {
			t.Error("a second Told for the same notice succeeded, want an error")
		}
	})
}
