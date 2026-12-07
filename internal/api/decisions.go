package api

import (
	"context"
	"encoding/hex"
	"errors"
	"net/http"
	"time"

	"github.com/Type-B-Digital/auro/internal/api/generated"
	"github.com/Type-B-Digital/auro/internal/decisionlog"
)

// DecisionsList is the latest row of each correction chain, newest first.
func (s *Server) DecisionsList(ctx context.Context, req generated.DecisionsListRequestObject) (generated.DecisionsListResponseObject, error) {
	p := req.Params
	after, limit, ok := pageArgs(p.Cursor, p.Limit)
	if !ok {
		return generated.DecisionsListdefaultApplicationProblemPlusJSONResponse{Body: badCursor, StatusCode: http.StatusBadRequest}, nil
	}
	list, next, err := s.Decisions.List(ctx, decisionlog.ListFilter{
		EntryPoint: (*string)(p.EntryPoint),
		Result:     (*string)(p.Result),
		Kind:       (*string)(p.Kind),
		From:       zeroIfNil(p.From),
		To:         zeroIfNil(p.To),
		After:      after,
		Limit:      limit,
	})
	if err != nil {
		return nil, err
	}
	return generated.DecisionsList200JSONResponse{Items: decisionSummaries(list), NextCursor: nextCursor(next)}, nil
}

// DecisionsGet is one decision in detail, with its approval read from the
// approvals area, so neither area reads the other's tables.
func (s *Server) DecisionsGet(ctx context.Context, req generated.DecisionsGetRequestObject) (generated.DecisionsGetResponseObject, error) {
	d, err := s.Decisions.Get(ctx, req.Id)
	switch {
	case errors.Is(err, decisionlog.ErrNotFound):
		return generated.DecisionsGetdefaultApplicationProblemPlusJSONResponse{
			Body:       problem(http.StatusNotFound, typeNotFound, "Auro has no decision with this id."),
			StatusCode: http.StatusNotFound,
		}, nil
	case err != nil:
		return nil, err
	}
	detail := generated.DecisionDetail{
		Id: d.ID, At: d.At, EntryPoint: generated.EntryPoint(d.EntryPoint), Kind: generated.DecisionKind(d.Kind),
		Actor: principalRef(d.Actor), OnBehalfOf: optionalPrincipal(d.OnBehalfOf), Action: generated.Action(d.Action),
		Resource: resourceRef(d.Resource), DataClasses: dataClasses(d.DataClasses), Result: generated.Result(d.Result),
		Reason: d.Reason, Rule: ruleRef(d.Rule), Policy: policyRef(d.Policy), ApprovalId: d.ApprovalID,
		Identification: generated.Identification(d.Identification),
		RoutedTo:       resourceRef(d.RoutedTo),
		ApplyId:        d.ApplyID,
		LatencyMs:      d.LatencyMs,
		Failure:        d.Failure,
		Hash:           hexIfAny(d.Hash),
		PrevHash:       hexIfAny(d.PrevHash),
		History:        decisionSummaries(d.History),
	}
	if d.ApprovalID != nil {
		v, err := s.viewer(ctx)
		if err != nil {
			return nil, err
		}
		a, err := s.Approvals.Get(ctx, *d.ApprovalID, v)
		if err != nil {
			return nil, err
		}
		summary := approvalSummary(a)
		detail.Approval = &summary
	}
	return generated.DecisionsGet200JSONResponse(detail), nil
}

// decisionSummaries is never nil, so an empty list or history is [] on the wire.
func decisionSummaries(list []decisionlog.Summary) []generated.DecisionSummary {
	items := make([]generated.DecisionSummary, len(list))
	for i, d := range list {
		items[i] = generated.DecisionSummary{
			Id: d.ID, At: d.At, EntryPoint: generated.EntryPoint(d.EntryPoint), Kind: generated.DecisionKind(d.Kind),
			Actor: principalRef(d.Actor), OnBehalfOf: optionalPrincipal(d.OnBehalfOf), Action: generated.Action(d.Action),
			Resource: resourceRef(d.Resource), DataClasses: dataClasses(d.DataClasses), Result: generated.Result(d.Result),
			Reason: d.Reason, Rule: ruleRef(d.Rule), Policy: policyRef(d.Policy), ApprovalId: d.ApprovalID,
		}
	}
	return items
}

func dataClasses(classes []string) []generated.DataClass {
	out := make([]generated.DataClass, len(classes))
	for i, c := range classes {
		out[i] = generated.DataClass(c)
	}
	return out
}

// hexIfAny is lower-case hex, or absent for no bytes.
func hexIfAny(b []byte) *string {
	if len(b) == 0 {
		return nil
	}
	s := hex.EncodeToString(b)
	return &s
}

func zeroIfNil(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}
