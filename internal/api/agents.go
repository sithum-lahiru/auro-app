package api

import (
	"context"
	"net/http"

	"github.com/Type-B-Digital/auro/internal/api/generated"
)

// AgentsList is a page of the active agents and vendor agents, by key, then id,
// with the keyless ones last, every source unless source names some (AURO-16).
func (s *Server) AgentsList(ctx context.Context, req generated.AgentsListRequestObject) (generated.AgentsListResponseObject, error) {
	p := req.Params
	after, limit, ok := keyIDPageArgs(p.Cursor, p.Limit)
	if !ok {
		return generated.AgentsListdefaultApplicationProblemPlusJSONResponse{Body: badCursor, StatusCode: http.StatusBadRequest}, nil
	}
	var sources []string
	if p.Source != nil {
		for _, src := range *p.Source {
			sources = append(sources, string(src))
		}
	}
	list, next, err := s.Registry.Agents(ctx, sources, after, limit)
	if err != nil {
		return nil, err
	}
	items := make([]generated.AgentSummary, len(list))
	for i, a := range list {
		items[i] = generated.AgentSummary{
			Id: a.ID, Type: generated.PrincipalType(a.Type), Key: a.Key, DisplayName: a.DisplayName,
			ExternalId: a.ExternalID, Owner: optionalPrincipal(a.Owner),
			Source: generated.ObjectSource(a.Source), FirstSeenAt: a.FirstSeenAt,
		}
	}
	var cursor *string
	if next != nil {
		c := next.String()
		cursor = &c
	}
	return generated.AgentsList200JSONResponse{Items: items, NextCursor: cursor}, nil
}

// McpServersList is a page of the active systems with a tool Auro can route, by
// key, then id, with the keyless ones last (AURO-16).
func (s *Server) McpServersList(ctx context.Context, req generated.McpServersListRequestObject) (generated.McpServersListResponseObject, error) {
	p := req.Params
	after, limit, ok := keyIDPageArgs(p.Cursor, p.Limit)
	if !ok {
		return generated.McpServersListdefaultApplicationProblemPlusJSONResponse{Body: badCursor, StatusCode: http.StatusBadRequest}, nil
	}
	list, next, err := s.Registry.McpServers(ctx, after, limit)
	if err != nil {
		return nil, err
	}
	items := make([]generated.McpServerSummary, len(list))
	for i, m := range list {
		items[i] = generated.McpServerSummary{
			Id: m.ID, Key: m.Key, DisplayName: m.DisplayName, Owner: optionalPrincipal(m.Owner),
			Source: generated.ObjectSource(m.Source), ToolCount: m.ToolCount,
		}
	}
	var cursor *string
	if next != nil {
		c := next.String()
		cursor = &c
	}
	return generated.McpServersList200JSONResponse{Items: items, NextCursor: cursor}, nil
}
