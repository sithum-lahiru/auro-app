package approvals

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Type-B-Digital/auro/internal/approvals/internal/queries"
	"github.com/Type-B-Digital/auro/internal/authorizer"
	"github.com/Type-B-Digital/auro/internal/decisionlog"
	"github.com/Type-B-Digital/auro/internal/policy"
)

// Retries is the Authorizer's side of ADR-032, as authorizer.Approvals: it
// checks a retry against an approval, finds the one that fits a retry with no
// header, uses a token up once, and opens an approval in the pending row's
// transaction. Its pool's login holds auro_authorizer.
type Retries struct{ pool *pgxpool.Pool }

var _ authorizer.Approvals = (*Retries)(nil)

// NewRetries takes a pool whose login holds auro_authorizer.
func NewRetries(pool *pgxpool.Pool) *Retries { return &Retries{pool: pool} }

// approvalIn is the approval a token names: 36 characters that uuid.Parse
// accepts, in either case. The urn:uuid: and braced forms are refused.
func approvalIn(token policy.Token) (uuid.UUID, bool) {
	if len(token) != 36 {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(string(token))
	return id, err == nil
}

// binding is who and what an approval must match.
type binding struct {
	actor    uuid.UUID
	person   *uuid.UUID
	action   string
	resource uuid.UUID
}

// bind reads r's binding without writing anything. ok is false when r can bind
// no approval: an actor or resource the registry doesn't hold, or a person it
// hasn't seen, which binds to nothing rather than to "no person".
func (rt *Retries) bind(ctx context.Context, r policy.Request) (b binding, ok bool, err error) {
	found, err := decisionlog.Lookup(ctx, rt.pool, r)
	if err != nil {
		return binding{}, false, err
	}
	if found.Actor == nil || found.Resource == nil || (r.OnBehalfOf != nil && found.OnBehalfOf == nil) {
		return binding{}, false, nil
	}
	return binding{actor: *found.Actor, person: found.OnBehalfOf, action: string(r.Action), resource: *found.Resource}, true, nil
}

// Check is authorizer.Approvals' Check.
func (rt *Retries) Check(ctx context.Context, token policy.Token, r policy.Request, at time.Time) (uuid.UUID, error) {
	id, ok := approvalIn(token)
	if !ok {
		return uuid.Nil, authorizer.ErrTokenInvalid
	}
	b, ok, err := rt.bind(ctx, r)
	if err != nil {
		return uuid.Nil, fmt.Errorf("approvals: check a retry: %w", err)
	}
	if !ok {
		return uuid.Nil, authorizer.ErrTokenInvalid
	}
	got, err := queries.New(rt.pool).LiveApproval(ctx, queries.LiveApprovalParams{
		TokenHash: TokenHash(id), At: at,
		ActorID: b.actor, OnBehalfOfID: b.person, Action: b.action, ResourceID: &b.resource,
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return uuid.Nil, authorizer.ErrTokenInvalid
	case err != nil:
		return uuid.Nil, fmt.Errorf("approvals: check a retry: %w", err)
	}
	return got, nil
}

// Find is authorizer.Approvals' Find. It looks for a waiting approval only when
// no single approved one fits.
func (rt *Retries) Find(ctx context.Context, r policy.Request, at time.Time) (authorizer.Fit, error) {
	b, ok, err := rt.bind(ctx, r)
	if err != nil {
		return authorizer.Fit{}, fmt.Errorf("approvals: find a fit: %w", err)
	}
	if !ok {
		return authorizer.Fit{}, nil
	}
	q := queries.New(rt.pool)
	ids, err := q.FittingApprovals(ctx, queries.FittingApprovalsParams{
		At: at, ActorID: b.actor, OnBehalfOfID: b.person, Action: b.action, ResourceID: &b.resource,
	})
	if err != nil {
		return authorizer.Fit{}, fmt.Errorf("approvals: find a fit: %w", err)
	}
	fit := authorizer.Fit{Approved: len(ids)}
	if len(ids) == 1 {
		fit.Approval = ids[0]
		return fit, nil
	}
	waiting, err := q.WaitingApproval(ctx, queries.WaitingApprovalParams{
		At: at, ActorID: b.actor, OnBehalfOfID: b.person, Action: b.action, ResourceID: &b.resource,
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return authorizer.Fit{}, fmt.Errorf("approvals: find a waiting approval: %w", err)
	default:
		fit.Waiting = waiting
	}
	return fit, nil
}

// Consume is authorizer.Approvals' Consume. It runs as one conditional update,
// so of two retries racing for one token, exactly one matches.
func (rt *Retries) Consume(ctx context.Context, tx pgx.Tx, ids decisionlog.Resolved, a policy.Action, approval, decision uuid.UUID, at time.Time) error {
	if ids.Resource == nil {
		return authorizer.ErrTokenInvalid
	}
	n, err := queries.New(tx).UseToken(ctx, queries.UseTokenParams{
		At: &at, DecisionID: &decision, ApprovalID: approval,
		ActorID: ids.Actor, OnBehalfOfID: ids.OnBehalfOf, Action: string(a), ResourceID: ids.Resource,
	})
	if err != nil {
		return fmt.Errorf("approvals: use the token of %s: %w", approval, err)
	}
	if n == 0 {
		return authorizer.ErrTokenInvalid
	}
	return nil
}

// Open is authorizer.Approvals' Open. An approval with no resource could never
// match a retry, so a nil resource, rule or policy is an error.
func (rt *Retries) Open(ctx context.Context, tx pgx.Tx, ids decisionlog.Resolved, o authorizer.Opening) error {
	if ids.WinningRule == nil || ids.WinningPolicy == nil || ids.Resource == nil {
		return fmt.Errorf("approvals: open %s: the row names no rule, policy or resource to bind it to", o.ID)
	}
	err := Open(ctx, tx, Opening{
		ID: o.ID, PendingDecisionID: o.Decision.ID, RequestedAt: o.At,
		Approvers: o.Approvers, Expires: o.Expires,
		ActorID: ids.Actor, OnBehalfOfID: ids.OnBehalfOf, Action: string(o.Action), ResourceID: ids.Resource,
		RuleID: *ids.WinningRule, PolicyID: *ids.WinningPolicy, ApplyID: o.Decision.ApplyID,
		Reason: o.Decision.Reason,
	})
	if errors.Is(err, ErrNoApprovers) {
		return fmt.Errorf("%w: %w", authorizer.ErrNoApprovers, err)
	}
	return err
}
