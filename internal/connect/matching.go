package connect

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/connect/internal/queries"
	"github.com/Type-B-Digital/auro/internal/policy"
)

// matchWindow is how far apart an audit and an export row of one person may be
// and still match by person and time.
const matchWindow = 2 * time.Minute

// outcome is what design.md's tables decide for one interaction, under the lock.
type outcome struct {
	decide      bool
	supersedes  uuid.UUID // the decision the new one amends, when there is one
	provisional bool      // store it as provisional_decision_id, not confirmed
	status      string    // the rows' status after a confirmed decision
	method      string    // and their match_method
	rows        []uuid.UUID
	found       uuid.UUID // the decision already there, when none is made
}

// row is an interaction as the second transaction locked it.
type row = queries.LockForMatchingRow

func decisionOf(r row) uuid.UUID {
	switch {
	case r.ConfirmedDecisionID != nil:
		return *r.ConfirmedDecisionID
	case r.ProvisionalDecisionID != nil:
		return *r.ProvisionalDecisionID
	}
	return uuid.Nil
}

// decideFor applies the export table or the audit's four ordered rules to own,
// with candidates the rows of the same person that the person-and-time rule
// could match.
func decideFor(kind string, own row, candidates []row, at time.Time) outcome {
	if kind == KindInteractionExport {
		// An export decides only a provisional row with neither decision.
		if own.Status == "provisional" && own.ProvisionalDecisionID == nil && own.ConfirmedDecisionID == nil {
			return outcome{decide: true, provisional: true}
		}
		return outcome{found: decisionOf(own)}
	}
	switch {
	case own.ConfirmedDecisionID != nil: // rule 1
		return outcome{found: *own.ConfirmedDecisionID}
	case own.Status == "provisional": // rule 2: the export's row, by ids
		var prev uuid.UUID
		if own.ProvisionalDecisionID != nil {
			prev = *own.ProvisionalDecisionID
		}
		return outcome{decide: true, supersedes: prev, status: "confirmed", method: "ids", rows: []uuid.UUID{own.ID}}
	}
	if c, ok := closest(candidates, at); ok { // rule 3
		return outcome{
			decide: true, supersedes: *c.ProvisionalDecisionID, status: "unverified", method: "user_time",
			rows: []uuid.UUID{own.ID, c.ID},
		}
	}
	return outcome{decide: true, status: "unmatched", method: "none", rows: []uuid.UUID{own.ID}} // rule 4
}

// closest is the candidate nearest at in time, and false when there's none or
// two are equally near, since a tie is no evidence for either.
func closest(candidates []row, at time.Time) (row, bool) {
	var best row
	var bestGap time.Duration = -1
	tie := false
	for _, c := range candidates {
		if c.OccurredAt == nil {
			continue
		}
		gap := c.OccurredAt.Sub(at).Abs()
		switch {
		case bestGap < 0 || gap < bestGap:
			best, bestGap, tie = c, gap, false
		case gap == bestGap:
			tie = true
		}
	}
	return best, bestGap >= 0 && !tie
}

// match is the second transaction. It locks the interaction, and for an audit
// with a person every row the person-and-time rule could match, in id order,
// applies the tables to the rows as they are under the lock, and calls Decide
// only if they still say so. The lock is NO KEY UPDATE, so the decision's
// foreign key, which the Authorizer takes as KEY SHARE, doesn't wait on it.
func (s *Store) match(ctx context.Context, run queries.LockRunRow, id uuid.UUID, person *uuid.UUID, in Interaction, req policy.Request, d Decider) (Result, error) {
	res := Result{ThreadRef: in.ThreadRef, MessageRef: in.MessageRef, InteractionID: id}
	// Up to Decide, this stops when Connect does. Once Decide has answered, the
	// Authorizer has logged the decision, so its id is stored even if Connect has hung up.
	keep := context.WithoutCancel(ctx)
	err := pgx.BeginFunc(keep, s.pool, func(tx pgx.Tx) error {
		q := queries.New(tx)
		from, to := in.OccurredAt.Add(-matchWindow), in.OccurredAt.Add(matchWindow)
		rows, err := q.LockForMatching(ctx, queries.LockForMatchingParams{
			ID: id, MatchPerson: run.Kind == KindAudit && person != nil, Vendor: run.Vendor, AccountRef: run.AccountRef,
			PersonID: person, FromAt: &from, ToAt: &to,
		})
		if err != nil {
			return fmt.Errorf("connect: lock the interaction: %w", err)
		}
		var own row
		var candidates []row
		for _, r := range rows {
			if r.ID == id {
				own = r
			} else {
				candidates = append(candidates, r)
			}
		}
		if own.ID != id {
			return fmt.Errorf("connect: the interaction %s is gone", id)
		}
		o := decideFor(run.Kind, own, candidates, in.OccurredAt)
		res.Status, res.DecisionID = own.Status, o.found
		if !o.decide {
			return nil
		}

		r := req
		r.InteractionID, r.SupersedesID = id, o.supersedes
		dec, err := d.Decide(ctx, r)
		if err != nil {
			return &DecideError{Err: err}
		}
		if o.provisional {
			err = q.SetProvisionalDecision(keep, queries.SetProvisionalDecisionParams{ID: id, DecisionID: &dec.ID})
		} else {
			err = q.SetConfirmedDecision(keep, queries.SetConfirmedDecisionParams{
				Status: o.status, MatchMethod: &o.method, DecisionID: &dec.ID, Ids: o.rows,
			})
			res.Status = o.status
		}
		if err != nil {
			return fmt.Errorf("connect: store the decision: %w", err)
		}
		res.DecisionID = dec.ID
		return nil
	})
	return res, err
}
