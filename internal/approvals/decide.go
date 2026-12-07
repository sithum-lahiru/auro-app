package approvals

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/approvals/internal/queries"
)

// Decision is one approve or deny.
type Decision struct {
	ApprovalID uuid.UUID
	Approve    bool
	By         uuid.UUID // the principal deciding
	Note       string
	// Set when the answer came through a channel: the card it answers, and
	// the facts the channel signed. By must be that card's approver.
	Notification *uuid.UUID
	Response     *ChannelResponse
}

type ChannelResponse struct {
	AnswerRef, ConversationRef string
}

// Decide approves or denies, writes the requester's notice when the approval
// acted for an active person, and on approve issues the token, all in one
// transaction. ErrNotFound, ErrNotAnApprover, ErrAlreadyDecided or ErrExpired.
func (s *Service) Decide(ctx context.Context, d Decision) (Summary, error) {
	if (d.Notification == nil) != (d.Response == nil) {
		return Summary{}, fmt.Errorf("approvals: decide %s: a card's answer needs both the card and its response", d.ApprovalID)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Summary{}, fmt.Errorf("approvals: decide %s: %w", d.ApprovalID, err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // a no-op once committed
	q := queries.New(tx)

	// 1. Lock the row, so a second decision waits and then sees this one.
	row, err := q.LockApproval(ctx, d.ApprovalID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Summary{}, ErrNotFound
	case err != nil:
		return Summary{}, fmt.Errorf("approvals: decide %s: lock the approval: %w", d.ApprovalID, err)
	}

	// 2. Only an active person in the pool decides, and through a card, only
	// the approver it went to. This comes before the state, so someone outside
	// the pool learns nothing about the approval.
	ok, err := q.IsApprover(ctx, queries.IsApproverParams{ApprovalID: d.ApprovalID, PrincipalID: d.By})
	if err != nil {
		return Summary{}, fmt.Errorf("approvals: decide %s: the pool: %w", d.ApprovalID, err)
	}
	if ok && d.Notification != nil {
		ok, err = q.IsCardFor(ctx, queries.IsCardForParams{ID: *d.Notification, ApprovalID: d.ApprovalID, ApproverID: d.By})
		if err != nil {
			return Summary{}, fmt.Errorf("approvals: decide %s: the card: %w", d.ApprovalID, err)
		}
	}
	if !ok {
		return Summary{}, ErrNotAnApprover
	}

	// 3 and 4. Decided once, and never once expired, whether a tick has marked
	// it yet or not.
	now := s.now()
	switch {
	case row.Status == "expired":
		return Summary{}, ErrExpired
	case row.Status != "pending":
		return Summary{}, ErrAlreadyDecided
	case !row.ExpiresAt.After(now):
		return Summary{}, ErrExpired
	}

	// 5. The decision, the requester's notice, the token on approve, and the
	// card's answer.
	status, verb := "denied", "deny"
	if d.Approve {
		status, verb = "approved", "approve"
	}
	var note *string
	if d.Note != "" {
		note = &d.Note
	}
	err = q.SetDecision(ctx, queries.SetDecisionParams{
		ID: d.ApprovalID, Status: status, DecidedAt: &now, DecidedByID: &d.By, Note: note,
	})
	if err != nil {
		return Summary{}, fmt.Errorf("approvals: decide %s: %w", d.ApprovalID, err)
	}
	// The notice to the person acted for, if the approval names one, in this
	// transaction, so only a decision made through Auro gets one (AURO-163).
	err = q.InsertNotice(ctx, queries.InsertNoticeParams{ID: uuid.Must(uuid.NewV7()), Now: now, ApprovalID: d.ApprovalID})
	if err != nil {
		return Summary{}, fmt.Errorf("approvals: decide %s: the requester's notice: %w", d.ApprovalID, err)
	}
	if d.Approve {
		err = q.InsertToken(ctx, queries.InsertTokenParams{
			ID: uuid.Must(uuid.NewV7()), ApprovalID: d.ApprovalID, TokenHash: TokenHash(d.ApprovalID),
			IssuedAt: now, ExpiresAt: now.Add(RetryWindow),
		})
		if err != nil {
			return Summary{}, fmt.Errorf("approvals: decide %s: issue the token: %w", d.ApprovalID, err)
		}
	}
	if d.Notification != nil {
		err = q.SetResponse(ctx, queries.SetResponseParams{
			ID: *d.Notification, RespondedAt: &now, Verb: verb,
			AnswerRef: d.Response.AnswerRef, ConversationRef: d.Response.ConversationRef,
		})
		if err != nil {
			return Summary{}, fmt.Errorf("approvals: decide %s: record the card's answer: %w", d.ApprovalID, err)
		}
	}
	// From the commit on, the decision is made, so a caller hanging up can't
	// turn it into an error: the commit and the read-back run on a context of
	// their own, bounded so a stuck database still answers.
	done, cancel := context.WithTimeout(context.WithoutCancel(ctx), finishWithin)
	defer cancel()
	if err := tx.Commit(done); err != nil {
		return Summary{}, fmt.Errorf("approvals: decide %s: %w", d.ApprovalID, err)
	}

	// 6. The approval as it now stands, for the person who decided it, so
	// CanDecide is false: it's no longer pending.
	return s.reader.Get(done, d.ApprovalID, Viewer{PrincipalID: d.By, At: now})
}

// finishWithin is how long Decide's commit and read-back have, once the
// caller can no longer cancel them.
const finishWithin = 10 * time.Second
