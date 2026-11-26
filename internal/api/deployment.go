package api

import (
	"context"

	"github.com/Type-B-Digital/auro/internal/api/generated"
)

// GetDeployment is what this deployment calls itself, for anyone with a role
// (AURO-162). organisationName is absent when the deployment sets none.
func (s *Server) GetDeployment(context.Context, generated.GetDeploymentRequestObject) (generated.GetDeploymentResponseObject, error) {
	var d generated.Deployment
	if s.OrganisationName != "" {
		name := s.OrganisationName
		d.OrganisationName = &name
	}
	return generated.GetDeployment200JSONResponse(d), nil
}
