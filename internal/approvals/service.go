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
)

var (
	ErrNotAnApprover  = errors.New("approvals: not in the pool")
	ErrAlreadyDecided = errors.New("approvals: already decided")
	ErrExpired        = errors.New("approvals: expired")
)

// Service decides, expires and notifies, as auro_registry.
type Service struct {
	pool   *pgxpool.Pool
	now    func() time.Time
	reader *Reader
}

// NewService takes the clock that every recorded time, every expiry and
// retry-window check, and the notifier's backoff are read from. nil means
// time.Now.
func NewService(pool *pgxpool.Pool, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{pool: pool, now: now, reader: NewReader(pool)}
}

// ApproverFor resolves the principal behind an identity a channel verified,
// and the approval its card belongs to. ErrNotFound for an unknown card.
// ErrNotAnApprover for an identity no principal holds, or not the card's approver.
func (s *Service) ApproverFor(ctx context.Context, notification uuid.UUID, issuer, subject string) (approver, approval uuid.UUID, err error) {
	q := queries.New(s.pool)
	card, err := q.GetCard(ctx, notification)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return uuid.Nil, uuid.Nil, ErrNotFound
	case err != nil:
		return uuid.Nil, uuid.Nil, fmt.Errorf("approvals: the card %s: %w", notification, err)
	}
	principal, err := q.PrincipalForIdentity(ctx, queries.PrincipalForIdentityParams{Issuer: issuer, Subject: subject})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return uuid.Nil, uuid.Nil, ErrNotAnApprover
	case err != nil:
		return uuid.Nil, uuid.Nil, fmt.Errorf("approvals: the card %s: the identity: %w", notification, err)
	}
	if principal != card.ApproverID {
		return uuid.Nil, uuid.Nil, ErrNotAnApprover
	}
	return principal, card.ApprovalID, nil
}

// Expire sets every pending approval past its expiry to expired, and returns
// how many it changed.
func (s *Service) Expire(ctx context.Context) (int, error) {
	n, err := queries.New(s.pool).ExpireDue(ctx, s.now())
	if err != nil {
		return 0, fmt.Errorf("approvals: expire: %w", err)
	}
	return int(n), nil
}
