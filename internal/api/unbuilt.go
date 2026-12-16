package api

import (
	"context"
	"net/http"

	"github.com/Type-B-Digital/auro/internal/api/generated"
)

// AURO-208's rules operations answer 503 unavailable until AURO-165 serves them
// and deletes this file. They are here so the contract can reach develop on its
// own and the strict interface still builds. Their role-table entries already
// name the readers, so admin and auditor reach a stub and every other role gets
// 403.

const unbuiltTitle = "This part of Auro isn't built yet."

var unbuilt = problem(http.StatusServiceUnavailable, typeUnavailable, unbuiltTitle)

func (s *Server) RulesList(context.Context, generated.RulesListRequestObject) (generated.RulesListResponseObject, error) {
	return generated.RulesListdefaultApplicationProblemPlusJSONResponse{Body: unbuilt, StatusCode: http.StatusServiceUnavailable}, nil
}

func (s *Server) RulesGet(context.Context, generated.RulesGetRequestObject) (generated.RulesGetResponseObject, error) {
	return generated.RulesGetdefaultApplicationProblemPlusJSONResponse{Body: unbuilt, StatusCode: http.StatusServiceUnavailable}, nil
}
