//go:build acceptance

package mcproute

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

// metadata is the processor's metadata the scenario lists, key by key.
var metadata = map[string]string{
	"auro_issuer":         `jwt.iss`,
	"auro_subject":        `jwt["${AGENTGATEWAY_AGENT_CLAIM}"]`,
	"auro_obo_issuer":     `"${AGENTGATEWAY_DELEGATION_CLAIM}" in jwt && "${AGENTGATEWAY_PERSON_CLAIM}" in jwt && jwt["${AGENTGATEWAY_PERSON_CLAIM}"] != "" && !(has(jwt.idtyp) && jwt.idtyp == "app") ? jwt.iss : ""`,
	"auro_obo_subject":    `"${AGENTGATEWAY_DELEGATION_CLAIM}" in jwt && "${AGENTGATEWAY_PERSON_CLAIM}" in jwt && jwt["${AGENTGATEWAY_PERSON_CLAIM}"] != "" && !(has(jwt.idtyp) && jwt.idtyp == "app") ? jwt["${AGENTGATEWAY_PERSON_CLAIM}"] : ""`,
	"auro_approval_token": `request.headers["x-auro-approval-token"]`,
}

// normalised is an expression with its spaces removed and its single quotes made
// double, as "the metadata" compares them.
func normalised(expression string) string {
	return strings.ReplaceAll(strings.ReplaceAll(expression, " ", ""), "'", `"`)
}

// Requirement: The Authorizer gets the agent and the person from the deployment's
// claim map.
func TestTheAuthorizerGetsTheAgentAndThePersonFromTheDeploymentsClaimMap(t *testing.T) {
	t.Run("the metadata", func(t *testing.T) {
		for _, file := range configFiles {
			p := processor(t, file, parseYAML(t, file))
			if p == nil {
				continue
			}
			got, ok := p["metadata"].(map[string]any)
			if !ok {
				t.Errorf("%s's processor has no metadata mapping: %v", file, p["metadata"])
				continue
			}
			if keys, want := slices.Sorted(maps.Keys(got)), slices.Sorted(maps.Keys(metadata)); !slices.Equal(keys, want) {
				t.Errorf("%s's processor's metadata has keys %q, want exactly %q", file, keys, want)
			}
			for _, key := range slices.Sorted(maps.Keys(metadata)) {
				if expression := text(got[key]); normalised(expression) != normalised(metadata[key]) {
					t.Errorf("%s's metadata.%s is %q, want %q", file, key, expression, metadata[key])
				}
			}
		}
	})

	t.Run("the agent alone", func(t *testing.T) {
		s := endToEnd(t)
		row := s.searchCasesAs(t, s.intakeAgentToken())
		if row == nil {
			return
		}
		if row.actor != "intake-agent" || row.entryPoint != "gateway" || row.result != "allow" || row.onBehalfOf != "" {
			t.Errorf("the decision row is %v, want actor intake-agent, entry point gateway, result allow and no on_behalf_of_id", row)
		}
	})

	t.Run("an agent for a person", func(t *testing.T) {
		s := endToEnd(t)
		row := s.searchCasesAs(t, s.mayaToken(mayaSubject))
		if row == nil {
			return
		}
		maya := s.principalID(t, "maya.chen")
		if row.actor != applicantHelper || row.onBehalfOf != maya {
			t.Errorf("the decision row is %v, want actor %s and on_behalf_of_id %s, maya.chen's", row, applicantHelper, maya)
		}
	})
}

// searchCasesAs sends tools/call for search_cases with {"query": "A-1042"} and
// token, wants the stub case system to receive the call, and returns the one
// decision row written for case-system.search-cases, or nil, after an error, when
// there isn't one.
func (s *stack) searchCasesAs(t *testing.T, token string) *decisionRow {
	t.Helper()
	caseMark := s.caseSystemMark(t)
	rowMark := s.decisionMark(t)

	resp := s.callTool(t, token, "search_cases", searchArguments, nil)
	if calls := toolCalls(s.caseSystemSince(t, caseMark)); !slices.Equal(calls, []string{"search_cases"}) {
		t.Errorf("the stub case system received tools/call for %q, want search_cases once. The gateway answered %s", calls, resp.show())
	}

	var rows []decisionRow
	for _, row := range s.decisionsSince(t, rowMark, 1) {
		if row.resource == "case-system.search-cases" {
			rows = append(rows, row)
		}
	}
	if len(rows) != 1 {
		t.Errorf("%d decision rows for case-system.search-cases, want one: %v", len(rows), rows)
		return nil
	}
	return &rows[0]
}
