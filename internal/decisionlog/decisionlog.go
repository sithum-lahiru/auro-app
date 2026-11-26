package decisionlog

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Type-B-Digital/auro/internal/decisionlog/internal/queries"
	"github.com/Type-B-Digital/auro/internal/page"
	"github.com/Type-B-Digital/auro/internal/registry"
)

// window is how far back a list looks when it's given no From.
const window = 30 * 24 * time.Hour

// ErrNotFound is a decision id with no row.
var ErrNotFound = errors.New("decisionlog: no such decision")

// ListFilter narrows a list. A nil filter matches every row.
type ListFilter struct {
	EntryPoint *string
	Result     *string
	Kind       *string
	From, To   time.Time    // zero From is now minus 30 days, zero To is now
	After      *page.Cursor // keyset: (at, id) strictly older
	Limit      int          // 1..200, already checked by validate
}

// Summary is one row of the log, as a list shows it.
type Summary struct {
	ID          uuid.UUID
	At          time.Time
	EntryPoint  string
	Kind        string
	Actor       registry.PrincipalRef
	OnBehalfOf  *registry.PrincipalRef
	Action      string
	Resource    *registry.ResourceRef
	DataClasses []string
	Result      string
	Reason      string
	Rule        *registry.RuleRef
	Policy      *registry.PolicyRef
	ApprovalID  *uuid.UUID
}

// Detail is one row with what only its detail shows. History is the earlier rows
// of its chain, oldest first.
type Detail struct {
	Summary
	Identification string
	RoutedTo       *registry.ResourceRef
	ApplyID        *uuid.UUID
	LatencyMs      *int32
	Failure        bool
	Hash           []byte
	PrevHash       []byte
	History        []Summary
}

// Reader reads the log and the registry columns its references need.
type Reader struct {
	q *queries.Queries
}

func NewReader(pool *pgxpool.Pool) *Reader {
	return &Reader{q: queries.New(pool)}
}

// List is up to f.Limit rows, the latest of each correction chain, newest first,
// and the cursor for the next page, which is nil on the last one.
func (r *Reader) List(ctx context.Context, f ListFilter) ([]Summary, *page.Cursor, error) {
	now := time.Now()
	if f.To.IsZero() {
		f.To = now
	}
	if f.From.IsZero() {
		f.From = now.Add(-window)
	}
	// One more than the limit, to know whether there's a next page.
	params := queries.ListDecisionsParams{
		FromAt: f.From, ToAt: f.To,
		EntryPoint: f.EntryPoint, Result: f.Result, Kind: f.Kind,
		RowLimit: int32(f.Limit + 1),
	}
	if f.After != nil {
		params.Paged, params.AfterAt, params.AfterID = true, f.After.At, f.After.ID
	}
	rows, err := r.q.ListDecisions(ctx, params)
	if err != nil {
		return nil, nil, fmt.Errorf("decisionlog: list the decisions: %w", err)
	}
	var next *page.Cursor
	if len(rows) > f.Limit {
		rows = rows[:f.Limit]
		last := rows[f.Limit-1]
		next = &page.Cursor{At: last.At, ID: last.ID}
	}
	return summariesFrom(rows), next, nil
}

// Counts is the latest row of each correction chain in a range: every row,
// decisions denied (blocked), decisions routed elsewhere (rerouted), observations
// denied (flagged), and decisions sent for approval (pending).
type Counts struct {
	All      int32
	Blocked  int32
	Rerouted int32
	Flagged  int32
	Pending  int32
}

// Counts counts [from, to), which the API has already checked.
func (r *Reader) Counts(ctx context.Context, from, to time.Time) (Counts, error) {
	row, err := r.q.CountDecisions(ctx, queries.CountDecisionsParams{FromAt: from, ToAt: to})
	if err != nil {
		return Counts{}, fmt.Errorf("decisionlog: count the decisions: %w", err)
	}
	return Counts{All: row.AllRows, Blocked: row.Blocked, Rerouted: row.Rerouted, Flagged: row.Flagged, Pending: row.Pending}, nil
}

// Get is one decision in detail, or ErrNotFound.
func (r *Reader) Get(ctx context.Context, id uuid.UUID) (Detail, error) {
	row, err := r.q.GetDecision(ctx, id)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Detail{}, ErrNotFound
	case err != nil:
		return Detail{}, fmt.Errorf("decisionlog: get the decision: %w", err)
	}
	s := summaryFrom(queries.ListDecisionsRow(row))
	more, err := r.q.GetDecisionDetail(ctx, queries.GetDecisionDetailParams{At: s.At, ID: s.ID})
	if err != nil {
		return Detail{}, fmt.Errorf("decisionlog: get the decision's detail: %w", err)
	}
	history, err := r.q.DecisionHistory(ctx, queries.DecisionHistoryParams{
		SupersedesID: more.SupersedesID, ApprovalID: s.ApprovalID, At: s.At, ID: s.ID,
	})
	if err != nil {
		return Detail{}, fmt.Errorf("decisionlog: get the decision's history: %w", err)
	}
	earlier := make([]queries.ListDecisionsRow, len(history))
	for i, h := range history {
		earlier[i] = queries.ListDecisionsRow(h)
	}
	return Detail{
		Summary:        s,
		Identification: more.Identification,
		RoutedTo:       registry.NewResourceRef(more.RoutedToID, more.RoutedToType, more.RoutedToName),
		ApplyID:        more.ApplyID,
		LatencyMs:      more.LatencyMs,
		Failure:        more.Failure,
		Hash:           more.Hash,
		PrevHash:       more.PrevHash,
		History:        summariesFrom(earlier),
	}, nil
}

func summariesFrom(rows []queries.ListDecisionsRow) []Summary {
	summaries := make([]Summary, len(rows))
	for i, row := range rows {
		summaries[i] = summaryFrom(row)
	}
	return summaries
}

func summaryFrom(row queries.ListDecisionsRow) Summary {
	return Summary{
		ID:          row.ID,
		At:          row.At,
		EntryPoint:  row.EntryPoint,
		Kind:        row.Kind,
		Actor:       registry.PrincipalRef{ID: row.ActorID, Type: row.ActorType, DisplayName: row.ActorName},
		OnBehalfOf:  registry.NewPrincipalRef(row.OnBehalfOfID, row.OnBehalfOfType, row.OnBehalfOfName),
		Action:      row.Action,
		Resource:    registry.NewResourceRef(row.ResourceID, row.ResourceType, row.ResourceName),
		DataClasses: row.DataClasses,
		Result:      row.Result,
		Reason:      row.Reason,
		Rule:        registry.NewRuleRef(row.RuleID, row.RuleKey, row.RuleDescription),
		Policy:      registry.NewPolicyRef(row.PolicyID, row.PolicyKey, row.PolicyName, row.PolicyVersion),
		ApprovalID:  row.ApprovalID,
	}
}
