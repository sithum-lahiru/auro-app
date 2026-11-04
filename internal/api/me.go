package api

import (
	"context"
	"errors"

	"github.com/Type-B-Digital/auro/internal/api/generated"
)

// GetMe is the signed-in person. Only a role in the contract's closed set is
// listed, and no roles is an empty list, not null.
func (s *Server) GetMe(ctx context.Context, _ generated.GetMeRequestObject) (generated.GetMeResponseObject, error) {
	sess, ok := sessionFrom(ctx)
	if !ok {
		return nil, errors.New("api: GetMe ran without requireSession")
	}
	roles := make([]generated.Role, 0, len(sess.Roles))
	for _, r := range sess.Roles {
		if role := generated.Role(r); role.Valid() {
			roles = append(roles, role)
		}
	}
	return generated.GetMe200JSONResponse{DisplayName: sess.DisplayName, Roles: roles}, nil
}
