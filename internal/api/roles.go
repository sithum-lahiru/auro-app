package api

import (
	"context"
	"net/http"
	"slices"

	"github.com/Type-B-Digital/auro/internal/api/generated"
)

// access is who may call one operation, and the title a session without one of
// the roles is refused with. anySession lets every signed-in person through.
type access struct {
	roles      []generated.Role
	anySession bool
	title      string
}

var readers = []generated.Role{generated.Admin, generated.Auditor}

// roleTable is keyed by the Go method name the strict handler passes, not the
// OpenAPI operation id (AURO-64's design.md). Go checks the role, and the console
// only hides what a role can't use (ADR-017). Auditors read approvals because
// status=approved is an audit view; approve and deny will need admin or approver.
var roleTable = map[string]access{
	// /api/v1/me skips requireAnyRole on purpose, so a session with no role can
	// still learn that it has none.
	"GetMe":                 {anySession: true},
	"DecisionsList":         {roles: readers, title: "The decision list needs the admin or auditor role."},
	"DecisionsGet":          {roles: readers, title: "A decision's detail needs the admin or auditor role."},
	"ApprovalsList":         {roles: []generated.Role{generated.Admin, generated.Approver, generated.Auditor}, title: "The approvals inbox needs the admin, approver or auditor role."},
	"EvidencePacksList":     {roles: readers, title: "Evidence packs need the admin or auditor role."},
	"EvidencePacksDownload": {roles: readers, title: "Downloading an evidence pack needs the admin or auditor role."},
}

// requireRole refuses a session without one of the operation's roles with 403
// no-role, and an operation with no entry in roleTable for everyone, so a new
// operation can't go out open by mistake. It runs after validate, so a bad
// parameter is a 400 first. It writes the Problem itself and returns no response,
// so the strict handler writes nothing more.
func requireRole(next generated.StrictHandlerFunc, operation string) generated.StrictHandlerFunc {
	a, known := roleTable[operation]
	return func(ctx context.Context, w http.ResponseWriter, r *http.Request, request any) (any, error) {
		if known && a.allows(ctx) {
			return next(ctx, w, r, request)
		}
		title := a.title
		if !known {
			title = "No role may use this part of Auro yet."
		}
		writeProblem(w, http.StatusForbidden, typeNoRole, title)
		return nil, nil
	}
}

// allows checks roles only. requireSession, earlier on every /api/ route, is what
// refuses a request with no session.
func (a access) allows(ctx context.Context) bool {
	if a.anySession {
		return true
	}
	s, _ := sessionFrom(ctx)
	return slices.ContainsFunc(s.Roles, func(role string) bool { return slices.Contains(a.roles, generated.Role(role)) })
}
