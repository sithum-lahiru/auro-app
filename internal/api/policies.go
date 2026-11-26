package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/Type-B-Digital/auro/internal/api/generated"
	"github.com/Type-B-Digital/auro/internal/registry"
)

// PoliciesList is a page of policies in key order, every status unless status
// names some (AURO-162).
func (s *Server) PoliciesList(ctx context.Context, req generated.PoliciesListRequestObject) (generated.PoliciesListResponseObject, error) {
	p := req.Params
	after, limit, ok := keyPageArgs(p.Cursor, p.Limit)
	if !ok {
		return generated.PoliciesListdefaultApplicationProblemPlusJSONResponse{Body: badCursor, StatusCode: http.StatusBadRequest}, nil
	}
	var statuses []string
	if p.Status != nil {
		for _, st := range *p.Status {
			statuses = append(statuses, string(st))
		}
	}
	list, next, err := s.Registry.Policies(ctx, statuses, after, limit)
	if err != nil {
		return nil, err
	}
	items := make([]generated.PolicySummary, len(list))
	for i, pol := range list {
		items[i] = policySummary(pol)
	}
	var cursor *string
	if next != nil {
		c := next.String()
		cursor = &c
	}
	return generated.PoliciesList200JSONResponse{Items: items, NextCursor: cursor}, nil
}

// PoliciesGet is one policy with its rules, whatever its status.
func (s *Server) PoliciesGet(ctx context.Context, req generated.PoliciesGetRequestObject) (generated.PoliciesGetResponseObject, error) {
	pol, err := s.Registry.Policy(ctx, req.Key)
	switch {
	case errors.Is(err, registry.ErrNotFound):
		return generated.PoliciesGetdefaultApplicationProblemPlusJSONResponse{
			Body:       problem(http.StatusNotFound, typeNotFound, "Auro has no policy with this key."),
			StatusCode: http.StatusNotFound,
		}, nil
	case err != nil:
		return nil, err
	}
	rules := make([]generated.PolicyRule, len(pol.Rules))
	for i, ru := range pol.Rules {
		rules[i] = generated.PolicyRule{
			Id: ru.ID, Key: ru.Key, Position: ru.Position, Description: ru.Description,
			Effect: optionalEnum[generated.Effect](ru.Effect), Action: optionalEnum[generated.Action](ru.Action),
			Cedar: ru.Cedar, ActivePolicyCount: ru.ActivePolicyCount,
		}
	}
	sum := policySummary(pol.PolicySummary)
	return generated.PoliciesGet200JSONResponse{
		Id: sum.Id, Key: sum.Key, Name: sum.Name, Origin: sum.Origin, Version: sum.Version,
		BaseVersion: sum.BaseVersion, MapsTo: sum.MapsTo, Status: sum.Status, RuleCount: sum.RuleCount,
		LastApply: sum.LastApply, Rules: rules,
	}, nil
}

func policySummary(p registry.PolicySummary) generated.PolicySummary {
	out := generated.PolicySummary{
		Id: p.ID, Key: p.Key, Name: p.Name, Origin: generated.PolicyOrigin(p.Origin), Version: p.Version,
		BaseVersion: p.BaseVersion, MapsTo: p.MapsTo, Status: generated.PolicyStatus(p.Status), RuleCount: p.RuleCount,
	}
	if a := p.LastApply; a != nil {
		out.LastApply = &generated.ApplyRef{Id: a.ID, Repo: a.Repo, Ref: a.Ref, CommitSha: a.CommitSHA, FinishedAt: a.FinishedAt}
	}
	return out
}

// optionalEnum is nil for "", which the registry gives for a value the row
// doesn't name.
func optionalEnum[E ~string](v string) *E {
	if v == "" {
		return nil
	}
	e := E(v)
	return &e
}
