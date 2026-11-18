package policy

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// ErrNoSnapshot is Preview's error when the holder has no current snapshot.
var ErrNoSnapshot = errors.New("policy: no current snapshot")

// Previewer is AURO-89 decision 8's Preview, built on the pieces Decide uses.
type Previewer struct {
	Holder *Holder
	Now    func() time.Time // nil means time.Now
}

// Preview runs r.ValidatePreview, Holder.Current, Resolve, then Evaluate with
// Approved false, and zeroes the answer's ID and ApprovalID. It writes nothing
// and logs nothing. Its errors follow Decide's: a deny with
// ReasonInvalidRequest and an error wrapping ErrInvalid when ValidatePreview
// refuses, and a deny with ReasonUnavailable and ErrNoSnapshot when there's no
// current snapshot. A nil Holder holds none.
func (p *Previewer) Preview(_ context.Context, r Request) (Decision, error) {
	if err := r.ValidatePreview(); err != nil {
		return Decision{Result: ResultDeny, ReasonCode: ReasonInvalidRequest}, err
	}
	now := time.Now
	if p.Now != nil {
		now = p.Now
	}
	var s *Snapshot
	if p.Holder != nil {
		s = p.Holder.Current(now())
	}
	if s == nil {
		return Decision{Result: ResultDeny, ReasonCode: ReasonUnavailable}, ErrNoSnapshot
	}

	var d Decision
	if c, denied := s.Resolve(r); denied != nil {
		d = *denied
	} else {
		c.Approved = false
		d = s.Evaluate(c)
	}
	// Nothing was decided, so there's no decision row or approval to name.
	d.ID, d.ApprovalID = uuid.Nil, uuid.Nil
	return d, nil
}
