package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/Type-B-Digital/auro/internal/api/generated"
)

const (
	// summaryDay is the range the summary counts when the request names no from.
	summaryDay = 24 * time.Hour
	// summaryLongest is the longest range the summary counts (ADR-033).
	summaryLongest = 31 * 24 * time.Hour
	// summaryDeadline is how long the summary's reads may take together. The
	// console sets no timeout of its own, so this is the only one, and it
	// retries a 5xx up to three times (AURO-162's design.md, decision 12).
	summaryDeadline = 5 * time.Second
)

// errTooSlow is a summary that ran out of time. It answers 503 with a title of its
// own, not the database's.
var errTooSlow = errors.New("api: the summary ran out of time")

// GetSummary is the console's counts: decisions over [from, to), and approvals,
// AI in use and policies as of now (AURO-162).
func (s *Server) GetSummary(ctx context.Context, req generated.GetSummaryRequestObject) (generated.GetSummaryResponseObject, error) {
	to := s.clock()
	if req.Params.To != nil {
		to = *req.Params.To
	}
	from := to.Add(-summaryDay)
	if req.Params.From != nil {
		from = *req.Params.From
	}
	switch {
	case !from.Before(to):
		return badRange("Pick a range that ends after it starts."), nil
	case to.Sub(from) > summaryLongest:
		return badRange("Pick a range of 31 days or less."), nil
	}

	reads, cancel := context.WithTimeout(ctx, s.summaryDeadline())
	defer cancel()
	failed := func(err error) error {
		// The request itself has no deadline, so only ours can run out here.
		if errors.Is(reads.Err(), context.DeadlineExceeded) {
			return fmt.Errorf("%w: %w", errTooSlow, err)
		}
		return err
	}
	decisions, err := s.Decisions.Counts(reads, from, to)
	if err != nil {
		return nil, failed(err)
	}
	waiting, err := s.Approvals.CountPending(reads)
	if err != nil {
		return nil, failed(err)
	}
	ai, err := s.Registry.AIInUse(reads)
	if err != nil {
		return nil, failed(err)
	}
	policies, err := s.Registry.PolicyCounts(reads)
	if err != nil {
		return nil, failed(err)
	}
	return generated.GetSummary200JSONResponse{
		Decisions: generated.DecisionCounts{
			All: decisions.All, Blocked: decisions.Blocked, Rerouted: decisions.Rerouted,
			Flagged: decisions.Flagged, Pending: decisions.Pending,
		},
		ApprovalsWaiting: waiting,
		AiInUse:          generated.AiInUse{Apps: ai.Apps, Agents: ai.Agents, VendorAgents: ai.VendorAgents},
		Policies:         generated.PolicyCounts(policies),
	}, nil
}

// badRange is a 400 for a range no single parameter makes wrong. Its title names
// no value the caller sent.
func badRange(title string) generated.GetSummaryResponseObject {
	return generated.GetSummarydefaultApplicationProblemPlusJSONResponse{
		Body:       problem(http.StatusBadRequest, typeInvalidRequest, title),
		StatusCode: http.StatusBadRequest,
	}
}

// clock is now, or a test's.
func (s *Server) clock() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

func (s *Server) summaryDeadline() time.Duration {
	if s.summaryTimeout > 0 {
		return s.summaryTimeout
	}
	return summaryDeadline
}
