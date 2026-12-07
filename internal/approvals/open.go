package approvals

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/approvals/internal/queries"
)

// Opening is one approval as the Authorizer opens it. The caller mints ID as a
// UUIDv7, and resolves every id in its own transaction first.
type Opening struct {
	ID                uuid.UUID
	PendingDecisionID uuid.UUID
	RequestedAt       time.Time
	Approvers         string        // the gate's @approvers group key
	Expires           time.Duration // the gate's @expires
	ActorID           uuid.UUID
	OnBehalfOfID      *uuid.UUID
	Action            string
	ResourceID        *uuid.UUID
	RuleID, PolicyID  uuid.UUID
	ApplyID           uuid.UUID
	Reason            string // the decision's reason, kept in context for the card
}

// ErrNoApprovers is a group with nobody left to decide: no active person, or
// only the actor and the person acted for. Open writes nothing.
var ErrNoApprovers = errors.New("approvals: nobody can decide this approval")

// RetryWindow is how long an approved call has to retry (ADR-032).
const RetryWindow = 15 * time.Minute

// Open writes the approval and its pool in tx, the pending decision's
// transaction (ADR-032), as auro_authorizer. The pool is every active person in
// the group, less the actor and the person acted for.
func Open(ctx context.Context, tx pgx.Tx, o Opening) error {
	if o.Expires <= 0 {
		return fmt.Errorf("approvals: open %s: the expiry must be after the request, not %s", o.ID, o.Expires)
	}
	// A savepoint, so that a group with nobody left takes the approval row back
	// out, which auro_authorizer can't delete, and tx carries on as it was.
	sp, err := tx.Begin(ctx)
	if err != nil {
		return fmt.Errorf("approvals: open %s: %w", o.ID, err)
	}
	defer func() { _ = sp.Rollback(ctx) }() // a no-op once committed

	q := queries.New(sp)
	err = q.InsertApproval(ctx, queries.InsertApprovalParams{
		ID:                o.ID,
		RequestedAt:       o.RequestedAt,
		ExpiresAt:         o.RequestedAt.Add(o.Expires),
		ActorID:           o.ActorID,
		OnBehalfOfID:      o.OnBehalfOfID,
		Action:            o.Action,
		ResourceID:        o.ResourceID,
		RuleID:            &o.RuleID,
		PolicyID:          &o.PolicyID,
		ApplyID:           &o.ApplyID,
		Reason:            o.Reason,
		PendingDecisionID: &o.PendingDecisionID,
		GroupKey:          o.Approvers,
	})
	if err != nil {
		return fmt.Errorf("approvals: open %s: %w", o.ID, err)
	}
	n, err := q.InsertPool(ctx, queries.InsertPoolParams{
		ApprovalID:   o.ID,
		AddedAt:      o.RequestedAt,
		GroupKey:     o.Approvers,
		ActorID:      o.ActorID,
		OnBehalfOfID: o.OnBehalfOfID,
	})
	if err != nil {
		return fmt.Errorf("approvals: open %s: the pool: %w", o.ID, err)
	}
	if n == 0 {
		if err := sp.Rollback(ctx); err != nil {
			return fmt.Errorf("approvals: open %s: take the approval back: %w", o.ID, err)
		}
		return ErrNoApprovers
	}
	if err := sp.Commit(ctx); err != nil {
		return fmt.Errorf("approvals: open %s: %w", o.ID, err)
	}
	return nil
}

// TokenHash is what approvals.token.token_hash holds: the SHA-256 of the
// approval id in its canonical text, which is what a retry presents.
func TokenHash(approval uuid.UUID) []byte {
	sum := sha256.Sum256([]byte(approval.String()))
	return sum[:]
}
