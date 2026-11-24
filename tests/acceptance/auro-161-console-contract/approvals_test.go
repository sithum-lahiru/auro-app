//go:build acceptance

package consolecontract

import "testing"

// Requirement: The approvals list takes several statuses.
//
// "statuses before AURO-162" is a unit test, and AURO-162 replaces it, so it
// isn't here.
func TestTheApprovalsListTakesSeveralStatuses(t *testing.T) {
	t.Run("the parameters", func(t *testing.T) {
		doc := openAPI(t)
		const what = "GET /api/v1/approvals"
		op := getOperation(t, doc, "/api/v1/approvals")
		ps := parameters(t, doc, op, what)

		status, ok := findParameter(ps, "status")
		if !ok {
			t.Errorf("%s has no status parameter, want it kept: v1 only grows", what)
		} else {
			schema := status.raw["schema"]
			if !isSchema(schema, "ApprovalStatus") {
				t.Errorf("%s's status schema is %s, want one ApprovalStatus, directly or as the only entry of an allOf",
					what, describe(schema))
			}
			if !status.notRequired() {
				t.Errorf("%s's status has required %v, want it not required", what, status.raw["required"])
			}
			for _, where := range defaultsIn(status) {
				t.Errorf("%s's status has a default in %s, want none: validate would write it into a request that sends only statuses",
					what, where)
			}
			if !status.explodeFalse() {
				t.Errorf("%s's status has explode %v, want explode: false", what, describe(status.raw["explode"]))
			}
		}

		statuses, ok := findParameter(ps, "statuses")
		if !ok {
			t.Fatalf("%s has no statuses parameter", what)
		}
		if statuses.raw["in"] != "query" {
			t.Errorf("%s's statuses is in %v, want query", what, statuses.raw["in"])
		}
		if !statuses.notRequired() {
			t.Errorf("%s's statuses has required %v, want it not required", what, statuses.raw["required"])
		}
		if statuses.explodeFalse() {
			t.Errorf("%s's statuses says explode: false, want it sent exploded", what)
		}
		if items, ok := arrayItems(statuses.raw["schema"]); !ok || !isSchema(items, "ApprovalStatus") {
			t.Errorf("%s's statuses schema is %s, want an array whose items are %sApprovalStatus",
				what, describe(statuses.raw["schema"]), schemaPrefix)
		}
	})
}

// defaultsIn names every place on p that carries a default: the parameter, its
// schema, and each entry of the schema's allOf.
func defaultsIn(p parameter) []string {
	var found []string
	if _, ok := p.raw["default"]; ok {
		found = append(found, "the parameter")
	}
	schema, ok := mapping(p.raw["schema"])
	if !ok {
		return found
	}
	if _, ok := schema["default"]; ok {
		found = append(found, "its schema")
	}
	all, _ := schema["allOf"].([]any)
	for _, part := range all {
		if m, ok := mapping(part); ok {
			if _, ok := m["default"]; ok {
				found = append(found, "its schema's allOf")
			}
		}
	}
	return found
}
