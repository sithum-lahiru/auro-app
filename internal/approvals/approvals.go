// Package approvals reads the approvals inbox, and opens an approval and its
// pool for the Authorizer (ADR-032). AURO-28 adds approve and deny.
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
	"github.com/Type-B-Digital/auro/internal/page"
	"github.com/Type-B-Digital/auro/internal/registry"
)

// ErrNotFound is an approval id with no row.
var ErrNotFound = errors.New("approvals: no such approval")

// Summary is one approval, as the inbox and a decision's detail show it.
type Summary struct {
	ID                uuid.UUID
	Status            string
	RequestedAt       time.Time
	ExpiresAt         time.Time
	DecidedAt         *time.Time
	DecidedBy         *registry.PrincipalRef
	Actor             registry.PrincipalRef
	OnBehalfOf        *registry.PrincipalRef
	Action            string
	Resource          *registry.ResourceRef
	Rule              *registry.RuleRef
	Policy            *registry.PolicyRef
	PendingDecisionID *uuid.UUID
	ApproverGroup     *registry.GroupRef // nil on an approval opened before AURO-238
	CanDecide         bool               // pending, unexpired at Viewer.At, and Viewer in the pool
}

// Viewer is who an approval is read for, and when, so a Summary can say
// whether they can decide it (AURO-238).
type Viewer struct {
	PrincipalID uuid.UUID
	At          time.Time
}

// Reader reads approvals and the registry columns their references need.
type Reader struct {
	q *queries.Queries
}

func NewReader(pool *pgxpool.Pool) *Reader {
	return &Reader{q: queries.New(pool)}
}

// List is up to limit approvals with any of statuses, older than after, newest
// first by requestedAt, and the cursor for the next page, which is nil on the
// last one, each read for v. statuses and limit are already checked by the
// API, which never sends an empty list.
func (r *Reader) List(ctx context.Context, v Viewer, statuses []string, after *page.Cursor, limit int) ([]Summary, *page.Cursor, error) {
	// One more than limit, to know whether there's a next page.
	params := queries.ListApprovalsParams{
		At: v.At, ViewerID: v.PrincipalID, Statuses: statuses, RowLimit: int32(limit + 1),
	}
	if after != nil {
		params.Paged, params.AfterAt, params.AfterID = true, after.At, after.ID
	}
	rows, err := r.q.ListApprovals(ctx, params)
	if err != nil {
		return nil, nil, fmt.Errorf("approvals: list the approvals: %w", err)
	}
	var next *page.Cursor
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[limit-1]
		next = &page.Cursor{At: last.RequestedAt, ID: last.ID}
	}
	approvals := make([]Summary, len(rows))
	for i, row := range rows {
		approvals[i] = summaryFrom(row)
	}
	return approvals, next, nil
}

// CountPending is how many approvals are pending now, by the Pending tab's own
// predicate.
func (r *Reader) CountPending(ctx context.Context) (int32, error) {
	n, err := r.q.CountPending(ctx)
	if err != nil {
		return 0, fmt.Errorf("approvals: count the pending approvals: %w", err)
	}
	return n, nil
}

// Get is one approval, read for v, or ErrNotFound.
func (r *Reader) Get(ctx context.Context, id uuid.UUID, v Viewer) (Summary, error) {
	row, err := r.q.GetApproval(ctx, queries.GetApprovalParams{At: v.At, ViewerID: v.PrincipalID, ID: id})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Summary{}, ErrNotFound
	case err != nil:
		return Summary{}, fmt.Errorf("approvals: get the approval: %w", err)
	}
	return summaryFrom(queries.ListApprovalsRow(row)), nil
}

func summaryFrom(row queries.ListApprovalsRow) Summary {
	return Summary{
		ID:                row.ID,
		Status:            row.Status,
		RequestedAt:       row.RequestedAt,
		ExpiresAt:         row.ExpiresAt,
		DecidedAt:         row.DecidedAt,
		DecidedBy:         registry.NewPrincipalRef(row.DecidedByID, row.DecidedByType, row.DecidedByName),
		Actor:             registry.PrincipalRef{ID: row.ActorID, Type: row.ActorType, DisplayName: row.ActorName},
		OnBehalfOf:        registry.NewPrincipalRef(row.OnBehalfOfID, row.OnBehalfOfType, row.OnBehalfOfName),
		Action:            row.Action,
		Resource:          registry.NewResourceRef(row.ResourceID, row.ResourceType, row.ResourceName),
		Rule:              registry.NewRuleRef(row.RuleID, row.RuleKey, row.RuleDescription),
		Policy:            registry.NewPolicyRef(row.PolicyID, row.PolicyKey, row.PolicyName, row.PolicyVersion),
		PendingDecisionID: row.PendingDecisionID,
		ApproverGroup:     registry.NewGroupRef(row.ApproverGroupID, row.ApproverGroupKey, row.ApproverGroupName),
		CanDecide:         row.CanDecide,
	}
}
