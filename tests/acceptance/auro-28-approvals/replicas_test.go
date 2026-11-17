//go:build acceptance

package approvalsservice

import (
	"testing"

	"github.com/Type-B-Digital/auro/internal/approvals"
)

// Requirement: One notifier ticks at a time.
func TestOneNotifierTicksAtATime(t *testing.T) {
	t.Run("one replica sends", func(t *testing.T) {
		e := newEnv(t)
		stub := newBotStub(t)
		// Two replicas: each its own Service, pools and Notifier, on one database
		// and one bot.
		replicas := []struct {
			name string
			n    *approvals.Notifier
		}{
			{"the first notifier", e.notifier(t, approvals.NewService(e.newPool(t), e.clock.Now), stub)},
			{"the second notifier", e.notifier(t, approvals.NewService(e.newPool(t), e.clock.Now), stub)},
		}
		id := e.openScene4(t)

		held := map[string]bool{}
		for round := 1; round <= 2; round++ {
			for _, r := range replicas {
				ok, err := r.n.Once(t.Context())
				if err != nil {
					t.Fatalf("%s's tick %d failed: %v\nlog:\n%s", r.name, round, err, e.log.tail())
				}
				if ok {
					held[r.name] = true
				}
			}
		}

		if len(held) != 1 {
			t.Errorf("these held the lock: %v; want exactly one of the two notifiers", held)
		}
		if got := len(stub.requestsFor(id)); got != 1 {
			t.Errorf("the stub received %d requests for the approval's notification, want exactly 1:\n%s", got, stub.describe())
		}
	})
}
