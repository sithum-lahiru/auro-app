package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/api/generated"
	"github.com/Type-B-Digital/auro/internal/approvals"
)

// Deciding's own Problem types (console.tsp and approvals.tsp).
const (
	typeNotAnApprover  = "not-an-approver"
	typeAlreadyDecided = "already-decided"
	typeExpired        = "expired"
)

// errNoApprovalService is what a Server built without an approvals service
// answers to a decision, as a 500.
var errNoApprovalService = errors.New("api: no approvals service")

// ApprovalsList is the inbox: one status, several through statuses for the
// Decided and All tabs, or pending when the request names neither (AURO-162).
// The contract gives status no default, so a request that sends only statuses
// reaches here without one, and both together are refused.
func (s *Server) ApprovalsList(ctx context.Context, req generated.ApprovalsListRequestObject) (generated.ApprovalsListResponseObject, error) {
	if req.Params.Status != nil && req.Params.Statuses != nil {
		return generated.ApprovalsListdefaultApplicationProblemPlusJSONResponse{
			Body:       problem(http.StatusBadRequest, typeInvalidRequest, "Send status or statuses, not both."),
			StatusCode: http.StatusBadRequest,
		}, nil
	}
	after, limit, ok := pageArgs(req.Params.Cursor, req.Params.Limit)
	if !ok {
		return generated.ApprovalsListdefaultApplicationProblemPlusJSONResponse{Body: badCursor, StatusCode: http.StatusBadRequest}, nil
	}
	statuses := []string{string(generated.ApprovalStatusPending)}
	switch {
	case req.Params.Status != nil:
		statuses = []string{string(*req.Params.Status)}
	case req.Params.Statuses != nil:
		statuses = make([]string, 0, len(*req.Params.Statuses))
		for _, st := range *req.Params.Statuses {
			statuses = append(statuses, string(st))
		}
	}
	v, err := s.viewer(ctx)
	if err != nil {
		return nil, err
	}
	list, next, err := s.Approvals.List(ctx, v, statuses, after, limit)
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
		ApproverGroup:     groupRef(a.ApproverGroup),
		CanDecide:         a.CanDecide,
	}
}

// viewer is the session's principal at the server's time, whom an approval is
// read for, so its canDecide is theirs (AURO-238).
func (s *Server) viewer(ctx context.Context) (approvals.Viewer, error) {
	session, ok := sessionFrom(ctx)
	if !ok {
		// requireSession comes first on every console route, so this is a wiring
		// mistake, not a caller's: it fails closed.
		return approvals.Viewer{}, errors.New("api: an approval was read with no session")
	}
	return approvals.Viewer{PrincipalID: session.PrincipalID, At: s.clock()}, nil
}

// ApprovalsApprove approves for the signed-in person, and issues the token the
// retry uses. They must be an active person in the approval's pool.
func (s *Server) ApprovalsApprove(ctx context.Context, req generated.ApprovalsApproveRequestObject) (generated.ApprovalsApproveResponseObject, error) {
	sum, p, err := s.decideInConsole(ctx, req.Id, true, req.Body)
	switch {
	case err != nil:
		return nil, err
	case p != nil:
		return generated.ApprovalsApprovedefaultApplicationProblemPlusJSONResponse{Body: *p, StatusCode: int(p.Status)}, nil
	}
	return generated.ApprovalsApprove200JSONResponse(approvalSummary(sum)), nil
}

// ApprovalsDeny denies for the signed-in person, with the same rules as
// approve, and issues no token.
func (s *Server) ApprovalsDeny(ctx context.Context, req generated.ApprovalsDenyRequestObject) (generated.ApprovalsDenyResponseObject, error) {
	sum, p, err := s.decideInConsole(ctx, req.Id, false, req.Body)
	switch {
	case err != nil:
		return nil, err
	case p != nil:
		return generated.ApprovalsDenydefaultApplicationProblemPlusJSONResponse{Body: *p, StatusCode: int(p.Status)}, nil
	}
	return generated.ApprovalsDeny200JSONResponse(approvalSummary(sum)), nil
}

// decideInConsole decides as the session's principal. The role table has
// already let only admin and approver through; the pool is Decide's to check.
func (s *Server) decideInConsole(ctx context.Context, id uuid.UUID, approve bool, body *generated.ApprovalDecision) (approvals.Summary, *generated.Problem, error) {
	session, ok := sessionFrom(ctx)
	if !ok {
		// requireSession comes first on every console route, so this is a wiring
		// mistake, not a caller's: it fails closed.
		return approvals.Summary{}, nil, errors.New("api: a decision reached its handler with no session")
	}
	d := approvals.Decision{ApprovalID: id, Approve: approve, By: session.PrincipalID}
	if body != nil && body.Note != nil {
		d.Note = *body.Note
	}
	return s.decide(ctx, d, "console")
}

// decide runs a decision and logs it, or turns a refusal into its Problem.
// channel is console or teams, for the approvals.decided line.
func (s *Server) decide(ctx context.Context, d approvals.Decision, channel string) (approvals.Summary, *generated.Problem, error) {
	if s.ApprovalService == nil {
		return approvals.Summary{}, nil, errNoApprovalService
	}
	sum, err := s.ApprovalService.Decide(ctx, d)
	if p := decisionProblem(err); p != nil {
		return approvals.Summary{}, p, nil
	}
	if err != nil {
		return approvals.Summary{}, nil, err
	}
	// Ids and the status only: never the note, an identity or a token (ADR-022).
	if info := requestInfoFrom(ctx); info != nil {
		info.log.Info("approvals.decided", "request_id", info.id, "approval_id", sum.ID,
			"status", sum.Status, "decided_by", d.By, "channel", channel)
	}
	return sum, nil, nil
}

// decisionProblem is the Problem for each refusal Decide names, in the order
// it checks them, and nil for success or any other error.
func decisionProblem(err error) *generated.Problem {
	var p generated.Problem
	switch {
	case errors.Is(err, approvals.ErrNotFound):
		p = problem(http.StatusNotFound, typeNotFound, "Auro has no such approval.")
	case errors.Is(err, approvals.ErrNotAnApprover):
		p = problem(http.StatusForbidden, typeNotAnApprover, "Only someone this approval asked can decide it.")
	case errors.Is(err, approvals.ErrAlreadyDecided):
		p = problem(http.StatusConflict, typeAlreadyDecided, "This approval has already been decided.")
	case errors.Is(err, approvals.ErrExpired):
		p = problem(http.StatusConflict, typeExpired, "This approval has expired, so it can't be decided.")
	default:
		return nil
	}
	return &p
}
