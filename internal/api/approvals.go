package api

import (
	"context"
	"net/http"

	"github.com/Type-B-Digital/auro/internal/api/generated"
	"github.com/Type-B-Digital/auro/internal/approvals"
)

// ApprovalsList is the inbox, pending unless the request names another status.
func (s *Server) ApprovalsList(ctx context.Context, req generated.ApprovalsListRequestObject) (generated.ApprovalsListResponseObject, error) {
	after, limit, ok := pageArgs(req.Params.Cursor, req.Params.Limit)
	if !ok {
		return generated.ApprovalsListdefaultApplicationProblemPlusJSONResponse{Body: badCursor, StatusCode: http.StatusBadRequest}, nil
	}
	status := generated.ApprovalStatusPending
	if req.Params.Status != nil {
		status = *req.Params.Status
	}
	list, next, err := s.Approvals.List(ctx, string(status), after, limit)
	if err != nil {
		return nil, err
	}
	items := make([]generated.ApprovalSummary, len(list))
	for i, a := range list {
		items[i] = approvalSummary(a)
	}
	return generated.ApprovalsList200JSONResponse{Items: items, NextCursor: nextCursor(next)}, nil
}

func approvalSummary(a approvals.Summary) generated.ApprovalSummary {
	return generated.ApprovalSummary{
		Id:                a.ID,
		Status:            generated.ApprovalStatus(a.Status),
		RequestedAt:       a.RequestedAt,
		ExpiresAt:         a.ExpiresAt,
		DecidedAt:         a.DecidedAt,
		DecidedBy:         optionalPrincipal(a.DecidedBy),
		Actor:             principalRef(a.Actor),
		OnBehalfOf:        optionalPrincipal(a.OnBehalfOf),
		Action:            generated.Action(a.Action),
		Resource:          resourceRef(a.Resource),
		Rule:              ruleRef(a.Rule),
		Policy:            policyRef(a.Policy),
		PendingDecisionId: a.PendingDecisionID,
	}
}
