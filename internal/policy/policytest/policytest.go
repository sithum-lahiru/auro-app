// Package policytest holds a fake Authorizer for callers' tests. Nothing else
// imports it: the Authorizer that ships is D-002's evaluator.
package policytest

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sync"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/policy"
)

// Fake answers as the Authorizer's contract does, without rules. It refuses a
// request that fails Validate, as the Authorizer would, then returns Answer's
// decision with an ID minted if it has none. A nil Answer denies everything
// with ReasonNoPermit. Set Answer and Fail before the first call; after that,
// its methods are safe for concurrent use, as long as Answer and Fail are,
// because the fake calls them outside its lock.
type Fake struct {
	Answer func(policy.Request) policy.Decision
	// Fail, when set, is asked after the request is checked. An error makes
	// Decide or Preview fail as an Authorizer that can't answer would: the fake
	// returns it with a deny it builds itself, unavailable unless the error
	// wraps ErrInvalid, and records nothing.
	Fail func(policy.Request) error

	mu       sync.Mutex
	requests []policy.Request
	previews []policy.Request
}

// Decide has the signature every caller's one-method interface declares. On an
// error, the decision is still a deny, as the package policy doc says.
func (f *Fake) Decide(ctx context.Context, r policy.Request) (policy.Decision, error) {
	if err := f.check(ctx, r, r.Validate); err != nil {
		return failed(err)
	}

	f.mu.Lock()
	f.requests = append(f.requests, clone(r))
	f.mu.Unlock()

	d := f.answer(r)
	if d.ID == uuid.Nil {
		d.ID = uuid.Must(uuid.NewV7())
	}
	return d, nil
}

// Preview refuses what ValidatePreview refuses, answers through Answer, then
// zeroes ID and ApprovalID. It mints no ID, and records into Previews, never
// Requests, so a test can check that listing never decided.
func (f *Fake) Preview(ctx context.Context, r policy.Request) (policy.Decision, error) {
	if err := f.check(ctx, r, r.ValidatePreview); err != nil {
		return failed(err)
	}

	f.mu.Lock()
	f.previews = append(f.previews, clone(r))
	f.mu.Unlock()

	d := f.answer(r)
	d.ID, d.ApprovalID = uuid.Nil, uuid.Nil
	return d, nil
}

// Requests returns a copy of every request Decide answered, in order.
func (f *Fake) Requests() []policy.Request { return f.copies(&f.requests) }

// Previews returns a copy of every request Preview answered, in order.
func (f *Fake) Previews() []policy.Request { return f.copies(&f.previews) }

// check is what both methods ask before answering: the contract's rules for
// the method, the context, then Fail.
func (f *Fake) check(ctx context.Context, r policy.Request, valid func() error) error {
	if err := valid(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if f.Fail != nil {
		return f.Fail(r)
	}
	return nil
}

// answer is Answer's decision, or a deny with ReasonNoPermit when there's no
// Answer.
func (f *Fake) answer(r policy.Request) policy.Decision {
	if f.Answer == nil {
		return policy.Decision{Result: policy.ResultDeny, Reason: "No rule allows this", ReasonCode: policy.ReasonNoPermit}
	}
	return f.Answer(r)
}

func (f *Fake) copies(recorded *[]policy.Request) []policy.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]policy.Request, len(*recorded))
	for i, r := range *recorded {
		out[i] = clone(r)
	}
	return out
}

// failed is the decision that goes with err: nothing was decided, so it's a
// deny with no ID, and its reason code says why.
func failed(err error) (policy.Decision, error) {
	code := policy.ReasonUnavailable
	if errors.Is(err, policy.ErrInvalid) {
		code = policy.ReasonInvalidRequest
	}
	return policy.Decision{Result: policy.ResultDeny, ReasonCode: code}, err
}

// clone copies r's pointers, slices and maps, so a caller that changes its
// request after Decide or Preview doesn't change what was recorded, as a
// request sent over gRPC can't be changed. Values nested inside Findings are
// still shared.
func clone(r policy.Request) policy.Request {
	r.Actor.GroupClaims = slices.Clone(r.Actor.GroupClaims)
	if r.OnBehalfOf != nil {
		p := *r.OnBehalfOf
		p.GroupClaims = slices.Clone(p.GroupClaims)
		r.OnBehalfOf = &p
	}
	if r.Resource != nil {
		res := *r.Resource
		r.Resource = &res
	}
	r.DataClasses = slices.Clone(r.DataClasses)
	r.Labels = slices.Clone(r.Labels)
	r.Refs = maps.Clone(r.Refs)
	r.Findings = maps.Clone(r.Findings)
	return r
}
