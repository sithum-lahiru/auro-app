package api

import (
	"context"
	"net/http"

	"github.com/Type-B-Digital/auro/internal/api/generated"
)

// AURO-161's operations answer 503 unavailable until AURO-162 serves them and
// deletes this file. They are here so the contract can reach develop on its own
// and the strict interface still builds. Their role-table entries name no role,
// so over HTTP every session is refused with 403 before reaching them.

const unbuiltTitle = "This part of Auro isn't built yet."

var unbuilt = problem(http.StatusServiceUnavailable, typeUnavailable, unbuiltTitle)

// closed is the role-table entry of an operation no role may use yet. Its roles
// are empty but not nil, so it counts as a roles entry in
// TestEveryOperationHasARole and lets nobody through.
var closed = access{roles: []generated.Role{}, title: "No role may use this part of Auro yet."}

func (s *Server) PoliciesList(context.Context, generated.PoliciesListRequestObject) (generated.PoliciesListResponseObject, error) {
	return generated.PoliciesListdefaultApplicationProblemPlusJSONResponse{Body: unbuilt, StatusCode: http.StatusServiceUnavailable}, nil
}

func (s *Server) PoliciesGet(context.Context, generated.PoliciesGetRequestObject) (generated.PoliciesGetResponseObject, error) {
	return generated.PoliciesGetdefaultApplicationProblemPlusJSONResponse{Body: unbuilt, StatusCode: http.StatusServiceUnavailable}, nil
}

func (s *Server) GetSummary(context.Context, generated.GetSummaryRequestObject) (generated.GetSummaryResponseObject, error) {
	return generated.GetSummarydefaultApplicationProblemPlusJSONResponse{Body: unbuilt, StatusCode: http.StatusServiceUnavailable}, nil
}

func (s *Server) GetDeployment(context.Context, generated.GetDeploymentRequestObject) (generated.GetDeploymentResponseObject, error) {
	return generated.GetDeploymentdefaultApplicationProblemPlusJSONResponse{Body: unbuilt, StatusCode: http.StatusServiceUnavailable}, nil
}
