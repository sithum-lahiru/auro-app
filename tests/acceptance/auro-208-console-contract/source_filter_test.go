//go:build acceptance

package rulesandagents

import "testing"

// Requirement: Agents filtered by source.
//
// It depends on decision 3 of the 10 Dec sprint plan. If that says no, an
// amendment removes the requirement and the source parameter, and this file is
// retired with its tests.lock line (design.md, decision 4). It defines nothing
// another file uses, so the rest of the package runs without it.
func TestAgentsFilteredBySource(t *testing.T) {
	t.Run("the source filter", func(t *testing.T) {
		doc := openAPI(t)
		const what = "GET /api/v1/agents"
		op := getOperation(t, doc, "/api/v1/agents")

		ps := parameters(t, doc, op, what)
		wantSet(t, what+"'s parameters", parameterNames(ps), []string{"cursor", "limit", "source"})
		wantArrayFilter(t, ps, what, "source", schemaIs("ObjectSource"), schemaPrefix+"ObjectSource")
	})
}
