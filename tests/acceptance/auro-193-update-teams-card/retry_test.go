//go:build acceptance

package updatecard

import (
	"strings"
	"testing"
	"time"
)

// Requirement: A card's update is retried for an hour and recorded once. Each
// scenario has a database of its own, because a notifier keeps the lock for as
// long as it runs. "The updates' backoff" is marked "(unit test)", so it isn't
// here.
func TestACardsUpdateIsRetriedForAnHourAndRecordedOnce(t *testing.T) {
	t.Run("a failed update is retried", func(t *testing.T) {
		e := newEnv(t)
		stub := newBotStub(t, e.clock)
		n := e.notifier(t, stub)
		jordan := e.signIn(t, keyJordan, "approver")
		approval, notification := e.jordansCard(t, n, stub)
		stub.script(pathUpdate, approval, failedAnswer, deliveredAnswer)

		e.approve(t, approval, &jordan, "")
		_ = e.tick(t, n) // the stub answers 500, which Once may or may not report
		if got := len(stub.updatesFor(approval)); got != 1 {
			t.Fatalf("after the first tick the stub has %d update requests for the approval, want 1:\n%s\nlog:\n%s",
				got, stub.describe(), e.log.tail())
		}
		e.clock.Advance(3 * time.Second)
		e.mustTick(t, n)

		got := stub.updatesFor(approval)
		if len(got) != 2 {
			t.Fatalf("the stub received %d update requests for the approval, want 2:\n%s\nlog:\n%s",
				len(got), stub.describe(), e.log.tail())
		}
		first, second := str(got[0].json["notificationId"]), str(got[1].json["notificationId"])
		if !strings.EqualFold(first, notification.String()) || !strings.EqualFold(second, notification.String()) {
			t.Errorf("the two requests carry notificationId %q and %q, want Jordan's notification's, %s, in both",
				first, second, notification)
		}
		if row := e.notificationOf(t, approval, e.ids.jordan); row.updateSentAt == nil {
			t.Error("Jordan's notification row has update_sent_at null, want it set")
		}
	})

	t.Run("too late to update", func(t *testing.T) {
		e := newEnv(t)
		stub := newBotStub(t, e.clock)
		n := e.notifier(t, stub)
		jordan := e.signIn(t, keyJordan, "approver")
		approval, _ := e.jordansCard(t, n, stub)
		stub.script(pathUpdate, approval, failedAnswer)

		at := e.clock.Now()
		e.approve(t, approval, &jordan, "")
		window := at.Add(updateWithin)

		// 60 ticks 61 seconds apart take the clock to T plus 61 minutes, and none
		// lands on T plus one hour exactly.
		_ = e.tick(t, n)
		for range 60 {
			e.clock.Advance(61 * time.Second)
			_ = e.tick(t, n)
		}
		if got := len(stub.updatesFor(approval)); got == 0 {
			t.Fatalf("setup: the stub received no update request for the approval while the clock moved 61 minutes, "+
				"so none was answered 500:\n%s\nlog:\n%s", stub.describe(), e.log.tail())
		}
		stub.script(pathUpdate, approval, deliveredAnswer)
		_ = e.tick(t, n)

		for _, req := range stub.updatesFor(approval) {
			if req.at.After(window) {
				t.Errorf("an update request reached the stub at %s, after T plus one hour, %s:\n%s",
					req.at.Format(time.RFC3339), window.Format(time.RFC3339), stub.describe())
			}
		}
		if row := e.notificationOf(t, approval, e.ids.jordan); row.updateSentAt != nil {
			t.Errorf("Jordan's notification row has update_sent_at %s, want null", row.updateSentAt)
		}
	})

	t.Run("a card the channel can't change", func(t *testing.T) {
		e := newEnv(t)
		stub := newBotStub(t, e.clock)
		n := e.notifier(t, stub)
		jordan := e.signIn(t, keyJordan, "approver")
		approval, _ := e.jordansCard(t, n, stub)
		stub.script(pathUpdate, approval, unreachableAnswer)

		e.approve(t, approval, &jordan, "")
		e.mustTick(t, n)
		for range 5 {
			e.clock.Advance(time.Minute)
			e.mustTick(t, n)
		}

		if got := len(stub.updatesFor(approval)); got != 1 {
			t.Errorf("the stub received %d update requests for the approval, want only the one:\n%s", got, stub.describe())
		}
		if row := e.notificationOf(t, approval, e.ids.jordan); row.updateSentAt == nil {
			t.Error("Jordan's notification row has update_sent_at null, want it set: the channel took the update")
		}
	})
}
