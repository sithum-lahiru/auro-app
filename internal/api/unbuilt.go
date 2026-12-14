package api

import (
	"context"
	"net/http"

	"github.com/Type-B-Digital/auro/internal/api/generated"
)

// AURO-208's operations answer 503 unavailable until the tickets that serve
// them replace these stubs: AURO-165 the rules, AURO-16 the agents and MCP
// servers. Each removes its own stubs here, and the last one deletes this file.
// They are here so the contract can reach develop on its own and the strict
// interface still builds. Their role-table entries already name the
// readers, so admin and auditor reach a stub and every other role gets 403.

const unbuiltTitle = "This part of Auro isn't built yet."

var unbuilt = problem(http.StatusServiceUnavailable, typeUnavailable, unbuiltTitle)

func (s *Server) RulesList(context.Context, generated.RulesListRequestObject) (generated.RulesListResponseObject, error) {
	return generated.RulesListdefaultApplicationProblemPlusJSONResponse{Body: unbuilt, StatusCode: http.StatusServiceUnavailable}, nil
}

func (s *Server) RulesGet(context.Context, generated.RulesGetRequestObject) (generated.RulesGetResponseObject, error) {
	return generated.RulesGetdefaultApplicationProblemPlusJSONResponse{Body: unbuilt, StatusCode: http.StatusServiceUnavailable}, nil
}

func (s *Server) AgentsList(context.Context, generated.AgentsListRequestObject) (generated.AgentsListResponseObject, error) {
	return generated.AgentsListdefaultApplicationProblemPlusJSONResponse{Body: unbuilt, StatusCode: http.StatusServiceUnavailable}, nil
}

func (s *Server) McpServersList(context.Context, generated.McpServersListRequestObject) (generated.McpServersListResponseObject, error) {
	return generated.McpServersListdefaultApplicationProblemPlusJSONResponse{Body: unbuilt, StatusCode: http.StatusServiceUnavailable}, nil
}
