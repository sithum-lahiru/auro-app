package decisionlog

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/decisionlog/internal/queries"
)

// ModelResponse is what the gateway reported about one allowed call. Either
// model is "" when the report didn't name it.
type ModelResponse struct {
	DecisionID uuid.UUID
	Requested  string // the model id the gateway asked the provider for
	Resolved   string // the model id the provider's response names
}

// AppendModelResponses writes, in one transaction, each response whose decision
// the gateway's entry point allowed in the last day, once per decision. It
// returns how many rows it wrote.
func (w *Writer) AppendModelResponses(ctx context.Context, rs []ModelResponse) (int, error) {
	if len(rs) == 0 {
		return 0, nil
	}
	var n int64
	err := pgx.BeginFunc(ctx, w.pool, func(tx pgx.Tx) error {
		q := queries.New(tx)
		for _, r := range rs {
			// The query checks the decision, so a report for any other writes nothing.
			wrote, err := q.InsertModelResponse(ctx, queries.InsertModelResponseParams{
				DecisionID:     r.DecisionID,
				RequestedModel: nullable(r.Requested),
				ResolvedModel:  nullable(r.Resolved),
			})
			if err != nil {
				return err
			}
			n += wrote
		}
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("decisionlog: write the model responses: %w", err)
	}
	return int(n), nil
}

// LatestModel is the resolved model id reported for one model key's latest
// decision that has one.
type LatestModel struct {
	ModelKey   string // a registry key, such as model-x
	Resolved   string
	Requested  string
	DecisionID uuid.UUID
	DecidedAt  time.Time // when the call was decided, not when its report arrived
}

// LatestResolved gives, for each model key that has one, the resolved model of
// its latest decision, ordered by key.
func (r *Reader) LatestResolved(ctx context.Context) ([]LatestModel, error) {
	rows, err := r.q.LatestResolvedModels(ctx)
	if err != nil {
		return nil, fmt.Errorf("decisionlog: read the latest resolved models: %w", err)
	}
	out := make([]LatestModel, len(rows))
	for i, row := range rows {
		out[i] = LatestModel{
			ModelKey:   row.ModelKey,
			Resolved:   row.ResolvedModel,
			DecisionID: row.DecisionID,
			DecidedAt:  row.DecisionAt,
		}
		if row.RequestedModel != nil {
			out[i].Requested = *row.RequestedModel
		}
	}
	return out, nil
}
