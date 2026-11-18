//go:build acceptance

package authorizerapprovals

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/authorizer"
	"github.com/Type-B-Digital/auro/internal/decisionlog"
	"github.com/Type-B-Digital/auro/internal/policy"
)

// raceRounds is how many times over both race scenarios run, each with a fresh
// approval.
const raceRounds = 10

// Requirement: A token is used once, even by two retries at once.
func TestATokenIsUsedOnceEvenByTwoRetriesAtOnce(t *testing.T) {
	t.Run("two named retries at once", func(t *testing.T) {
		e := newEnv(t)
		rules := e.gated(e.updates)
		for round := 1; round <= raceRounds; round++ {
			what := fmt.Sprintf("round %d", round)
			approval := e.approved(t, e.scene4Binding())
			held := newHoldingLog(decisionlog.NewWriter(e.pool))
			out := &lockedBuffer{}
			s := e.build(rules, held, nil, out)

			answers := decideTogether(t, s, func() policy.Request {
				r := e.scene4()
				r.ApprovalToken = policy.Token(approval.String())
				return r
			})
			held.wantMet(t, what)
			allow, lost, ok := splitAllow(t, what, answers)
			if !ok {
				continue
			}
			if e.wantAllow(t, what+": the retry that won", allow.d, allow.err, approval) {
				e.wantUsedBy(t, what, approval, allow.d.ID)
			}
			e.wantInvalid(t, what+": the retry that lost", lost.d, lost.err)
			wantRaced(t, what, out, true)
		}
	})

	t.Run("two retries with no header at once", func(t *testing.T) {
		e := newEnv(t)
		rules := e.gated(e.updates)
		for round := 1; round <= raceRounds; round++ {
			what := fmt.Sprintf("round %d", round)
			approval := e.approved(t, e.scene4Binding())
			before := e.approvalIDs(t)
			held := newHoldingLog(decisionlog.NewWriter(e.pool))
			out := &lockedBuffer{}
			s := e.build(rules, held, nil, out)

			answers := decideTogether(t, s, e.scene4)
			held.wantMet(t, what)
			allow, lost, ok := splitAllow(t, what, answers)
			if !ok {
				continue
			}
			if e.wantAllow(t, what+": the retry that won", allow.d, allow.err, approval) {
				e.wantUsedBy(t, what, approval, allow.d.ID)
			}
			if opened := e.wantPending(t, what+": the retry that lost", lost.d, lost.err); opened != uuid.Nil {
				e.wantNewApproval(t, what+": the retry that lost", opened, before)
				e.wantOpenedUnderGate(t, what+": the retry that lost", opened)
			}
			wantRaced(t, what, out, false)
		}
	})
}

// holdingLog is design.md's holding log: the real writer, with the first two
// before calls it sees held until both have arrived. By then both retries have
// passed Check or Find, so each goes on to the real Consume, and one of them
// waits on the token's row lock and then matches nothing. Any later before call,
// such as the loser's second write, passes straight through. A Service gets a
// new one each round.
type holdingLog struct {
	w *decisionlog.Writer

	mu      sync.Mutex
	arrived int
	both    chan struct{}
	missed  bool // a held call stopped waiting before the other arrived
}

func newHoldingLog(w *decisionlog.Writer) *holdingLog {
	return &holdingLog{w: w, both: make(chan struct{})}
}

// Append is authorizer.Log's.
func (h *holdingLog) Append(ctx context.Context, rec decisionlog.Record, before func(pgx.Tx, decisionlog.Resolved) error) error {
	if before == nil {
		return h.w.Append(ctx, rec, nil)
	}
	return h.w.Append(ctx, rec, func(tx pgx.Tx, ids decisionlog.Resolved) error {
		h.hold(ctx)
		return before(tx, ids)
	})
}

func (h *holdingLog) hold(ctx context.Context) {
	h.mu.Lock()
	h.arrived++
	n := h.arrived
	if n == 2 {
		close(h.both)
	}
	h.mu.Unlock()
	if n > 2 {
		return
	}
	timer := time.NewTimer(holdWait)
	defer timer.Stop()
	select {
	case <-h.both:
		return
	case <-ctx.Done():
	case <-timer.C:
	}
	h.mu.Lock()
	h.missed = true
	h.mu.Unlock()
}

// wantMet wants the round's first two before calls to have met in the log, so
// the round raced as the scenario says.
func (h *holdingLog) wantMet(t *testing.T, what string) {
	t.Helper()
	h.mu.Lock()
	arrived, missed := h.arrived, h.missed
	h.mu.Unlock()
	if arrived < 2 || missed {
		t.Errorf("%s: %d before calls reached the holding log, and the first two met: %v; want both retries held in their before until both had passed the check",
			what, arrived, arrived >= 2 && !missed)
	}
}

// answer is one Decide's outcome.
type answer struct {
	d   policy.Decision
	err error
}

// decideTogether decides two requests from request on s at once, and returns
// both outcomes.
func decideTogether(t *testing.T, s *authorizer.Service, request func() policy.Request) []answer {
	t.Helper()
	out := make([]answer, 2)
	var wg sync.WaitGroup
	for i := range out {
		r := request()
		wg.Go(func() {
			ctx, cancel := context.WithTimeout(t.Context(), callWait)
			defer cancel()
			out[i].d, out[i].err = s.Decide(ctx, r)
		})
	}
	wg.Wait()
	return out
}

// splitAllow wants exactly one of the two outcomes to be an allow, and returns
// it and the other.
func splitAllow(t *testing.T, what string, answers []answer) (allow, other answer, ok bool) {
	t.Helper()
	var allows, others []answer
	for _, a := range answers {
		if a.err == nil && a.d.Result == policy.ResultAllow {
			allows = append(allows, a)
		} else {
			others = append(others, a)
		}
	}
	if len(allows) != 1 {
		t.Errorf("%s: %d of the two retries were allowed, want exactly one: %s", what, len(allows), describe(answers))
		return answer{}, answer{}, false
	}
	return allows[0], others[0], true
}

func describe(answers []answer) string {
	parts := make([]string, 0, len(answers))
	for _, a := range answers {
		part := fmt.Sprintf("%q with reason code %q", a.d.Result, a.d.ReasonCode)
		if a.err != nil {
			part += fmt.Sprintf(" and the error %v", a.err)
		}
		parts = append(parts, part)
	}
	return strings.Join(parts, "; ")
}

// wantRaced wants authorizer.approval_raced logged once in out, with named.
func wantRaced(t *testing.T, what string, out *lockedBuffer, named bool) {
	t.Helper()
	lines := out.events("authorizer.approval_raced")
	if len(lines) != 1 {
		t.Errorf("%s: authorizer.approval_raced was logged %d times, want once: %v", what, len(lines), lines)
		return
	}
	if got := lines[0]["named"]; got != named {
		t.Errorf("%s: authorizer.approval_raced has named %v, want %v", what, got, named)
	}
}
