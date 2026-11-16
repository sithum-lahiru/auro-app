//go:build acceptance

package democonsole

import (
	"net/http"
	"slices"
	"strings"
	"testing"
)

// operation is one operation as a request a test can make, with the roles
// design.md's role table lets through. name is the Go method name the table is
// keyed by.
type operation struct {
	name  string
	path  string
	roles []string
}

var allRoles = []string{"admin", "approver", "auditor"}

// operations are the five of this change, on the seed's newest decision and the
// seeded pack.
func (e *env) operations(t *testing.T, pack seededPack) []operation {
	t.Helper()
	readers := []string{"admin", "auditor"}
	return []operation{
		{"DecisionsList", "/api/v1/decisions", readers},
		{"DecisionsGet", "/api/v1/decisions/" + e.newestSeededDecision(t), readers},
		{"ApprovalsList", "/api/v1/approvals", allRoles},
		{"EvidencePacksList", "/api/v1/evidence-packs", readers},
		{"EvidencePacksDownload", downloadPath(pack.id), readers},
	}
}

// Requirement: Signed-in access by role.
func TestSignedInAccessByRole(t *testing.T) {
	e := newEnv(t)
	pack := e.placeSeededPack(t)
	ops := e.operations(t, pack)

	t.Run("no session", func(t *testing.T) {
		for _, op := range ops {
			t.Run(op.name, func(t *testing.T) {
				resp := e.get(t, op.path, nil)
				wantProblem(t, resp, http.StatusUnauthorized, "no-session")
				wantNoData(t, resp)
			})
		}
	})

	t.Run("wrong role", func(t *testing.T) {
		s := e.approver(t)
		resp := e.get(t, "/api/v1/decisions", &s)
		wantProblem(t, resp, http.StatusForbidden, "no-role")
		wantNoData(t, resp)
		title := problemTitle(t, resp)
		lower := strings.ToLower(title)
		for _, word := range []string{"decision", "admin", "auditor"} {
			if !strings.Contains(lower, word) {
				t.Errorf("the title is %q, want it to say the decision list needs the admin or auditor role", title)
				break
			}
		}
	})

	t.Run("right role", func(t *testing.T) {
		s := e.auditor(t)
		wantStatus(t, e.get(t, "/api/v1/decisions", &s), http.StatusOK)
	})

	// Not a scenario: the requirement's own sentence, that decisions and evidence
	// packs are for admin and auditor and approvals for all three roles. GetMe is
	// in design.md's role table too, letting any session through, so the table
	// can't close /api/v1/me by mistake.
	t.Run("each role gets what the role table gives it", func(t *testing.T) {
		sessions := map[string]session{}
		for _, role := range allRoles {
			sessions[role] = e.signIn(t, "Northwind "+role, role)
		}
		me := operation{"GetMe", "/api/v1/me", allRoles}
		for _, op := range append(slices.Clone(ops), me) {
			for _, role := range allRoles {
				t.Run(op.name+" as "+role, func(t *testing.T) {
					s := sessions[role]
					resp := e.get(t, op.path, &s)
					if slices.Contains(op.roles, role) {
						wantStatus(t, resp, http.StatusOK)
						return
					}
					wantProblem(t, resp, http.StatusForbidden, "no-role")
					wantNoData(t, resp)
				})
			}
		}
	})
}
