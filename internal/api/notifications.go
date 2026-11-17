package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/api/generated"
	"github.com/Type-B-Digital/auro/internal/approvals"
)

// ApprovalNotificationsApprove approves the approval a card was sent for, as
// the approver it was sent to, whose identity the bot verified.
func (s *Server) ApprovalNotificationsApprove(ctx context.Context, req generated.ApprovalNotificationsApproveRequestObject) (generated.ApprovalNotificationsApproveResponseObject, error) {
	sum, p, err := s.decideByCard(ctx, req.Id, true, req.Body)
	switch {
	case err != nil:
		return nil, err
	case p != nil:
		return generated.ApprovalNotificationsApprovedefaultApplicationProblemPlusJSONResponse{Body: *p, StatusCode: int(p.Status)}, nil
	}
	return generated.ApprovalNotificationsApprove200JSONResponse(approvalSummary(sum)), nil
}

// ApprovalNotificationsDeny denies, with the same rules.
func (s *Server) ApprovalNotificationsDeny(ctx context.Context, req generated.ApprovalNotificationsDenyRequestObject) (generated.ApprovalNotificationsDenyResponseObject, error) {
	sum, p, err := s.decideByCard(ctx, req.Id, false, req.Body)
	switch {
	case err != nil:
		return nil, err
	case p != nil:
		return generated.ApprovalNotificationsDenydefaultApplicationProblemPlusJSONResponse{Body: *p, StatusCode: int(p.Status)}, nil
	}
	return generated.ApprovalNotificationsDeny200JSONResponse(approvalSummary(sum)), nil
}

// decideByCard resolves the identity the bot verified to the card's approver,
// then decides as them, recording the channel's refs on the card. Only the
// bot's token reaches it: requireBot and the role table see to that.
func (s *Server) decideByCard(ctx context.Context, notification uuid.UUID, approve bool, body *generated.CardResponse) (approvals.Summary, *generated.Problem, error) {
	if body == nil {
		// validate refuses a request with no body, so this is a wiring mistake.
		return approvals.Summary{}, nil, errors.New("api: a card's answer reached its handler with no body")
	}
	if s.ApprovalService == nil {
		return approvals.Summary{}, nil, errNoApprovalService
	}
	approver, approval, err := s.ApprovalService.ApproverFor(ctx, notification, body.Approver.Issuer, body.Approver.Subject)
	if errors.Is(err, approvals.ErrNotFound) {
		p := problem(http.StatusNotFound, typeNotFound, "Auro has no such card.")
		return approvals.Summary{}, &p, nil
	}
	if p := decisionProblem(err); p != nil {
		return approvals.Summary{}, p, nil
	}
	if err != nil {
		return approvals.Summary{}, nil, err
	}
	d := approvals.Decision{
		ApprovalID: approval, Approve: approve, By: approver, Notification: &notification,
		Response: &approvals.ChannelResponse{AnswerRef: body.AnswerRef, ConversationRef: body.ConversationRef},
	}
	if body.Note != nil {
		d.Note = *body.Note
	}
	return s.decide(ctx, d, "teams")
}
