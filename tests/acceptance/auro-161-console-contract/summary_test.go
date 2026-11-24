//go:build acceptance

package consolecontract

import "testing"

// The three count models and their properties, as the spec lists them.
var countModels = []struct {
	name   string
	fields []string
}{
	{"DecisionCounts", []string{"all", "blocked", "rerouted", "flagged", "pending"}},
	{"AiInUse", []string{"apps", "agents", "vendorAgents"}},
	{"PolicyCounts", []string{"activeAuroDefault", "activeCustom", "notApplied", "rulesInUse", "rulesShared"}},
}

// Requirement: The summary in the contract.
func TestTheSummaryInTheContract(t *testing.T) {
	t.Run("the summary operation", func(t *testing.T) {
		doc := openAPI(t)
		const what = "GET /api/v1/summary"
		op := getOperation(t, doc, "/api/v1/summary")
		wantOperationID(t, op, what, "getSummary")

		ps := parameters(t, doc, op, what)
		wantSet(t, what+"'s parameters", parameterNames(ps), []string{"from", "to"})
		for _, name := range []string{"from", "to"} {
			p, ok := findParameter(ps, name)
			if !ok {
				continue
			}
			if p.raw["in"] != "query" {
				t.Errorf("%s's %s is in %v, want query", what, name, p.raw["in"])
			}
			if !p.notRequired() {
				t.Errorf("%s's %s has required %v, want it not required", what, name, p.raw["required"])
			}
			if !isDateTime(p.raw["schema"]) {
				t.Errorf("%s's %s schema is %s, want a date-time string", what, name, describe(p.raw["schema"]))
			}
		}

		wantOK(t, op, what, "Summary")
	})

	t.Run("the summary's fields", func(t *testing.T) {
		doc := openAPI(t)
		all := []string{"decisions", "approvalsWaiting", "aiInUse", "policies"}
		props, required := shape(t, doc, "Summary")
		wantSet(t, "Summary's properties", sortedKeys(props), all)
		wantSet(t, "Summary's required properties", required, all)

		if !isInt32(props["approvalsWaiting"]) {
			t.Errorf("Summary's approvalsWaiting is %s, want an int32 integer", describe(props["approvalsWaiting"]))
		}
		for field, want := range map[string]string{"decisions": "DecisionCounts", "aiInUse": "AiInUse", "policies": "PolicyCounts"} {
			if !isSchema(props[field], want) {
				t.Errorf("Summary's %s is %s, want %s, directly or as the only entry of an allOf",
					field, describe(props[field]), want)
			}
		}
	})

	t.Run("the counts' fields", func(t *testing.T) {
		doc := openAPI(t)
		for _, model := range countModels {
			props, required := shape(t, doc, model.name)
			wantSet(t, model.name+"'s properties", sortedKeys(props), model.fields)
			wantSet(t, model.name+"'s required properties", required, model.fields)
			for _, field := range sortedKeys(props) {
				if !isInt32(props[field]) {
					t.Errorf("%s's %s is %s, want an int32 integer", model.name, field, describe(props[field]))
				}
			}
		}
	})
}
