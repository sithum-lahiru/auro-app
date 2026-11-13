package policy

import (
	"sync/atomic"
	"time"
)

// maxAge is how old a snapshot may be before Holder stops returning it
// (ADR-031).
const maxAge = 24 * time.Hour

// Holder holds the current snapshot behind one atomic pointer. Its zero value
// holds none. It is safe for concurrent use.
type Holder struct {
	current atomic.Pointer[Snapshot]
}

// Swap puts s in force. The caller swaps only a snapshot Build returned, so a
// refused ruleset never replaces a good one.
func (h *Holder) Swap(s *Snapshot) { h.current.Store(s) }

// Current returns nil before the first good build, and nil once the snapshot is
// over 24 hours old (ADR-031): Decide then answers unavailable.
func (h *Holder) Current(now time.Time) *Snapshot {
	s := h.current.Load()
	if s == nil || now.Sub(s.builtAt) > maxAge {
		return nil
	}
	return s
}

// Approval returns a gate's @approvers group and @expires, for D-001 to open the
// approval with. ok is false for a rule that isn't a gate in this snapshot.
func (s *Snapshot) Approval(rule string) (approvers string, expires time.Duration, ok bool) {
	r := s.rules[rule]
	if r.approvers == "" {
		return "", 0, false
	}
	return r.approvers, r.expires, true
}
