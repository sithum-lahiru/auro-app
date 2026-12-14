//go:build acceptance

package rulesandagents

import (
	"strings"
	"testing"
)

// vendorWords are the names ADR-009 keeps out of core shapes, as the delta's "no
// vendor's name in the new shapes" lists them.
var vendorWords = []string{"microsoft", "copilot", "teams", "graph", "entra"}

// Requirement: Agents and MCP servers in the contract.
//
// The agent list's source parameter is "Agents filtered by source", in
// source_filter_test.go, so "the agent list operation" checks only that its
// parameters include PageParams'.
func TestAgentsAndMCPServersInTheContract(t *testing.T) {
	t.Run("the agent list operation", func(t *testing.T) {
		doc := openAPI(t)
		const what = "GET /api/v1/agents"
		op := getOperation(t, doc, "/api/v1/agents")
		wantOperationID(t, op, what, "Agents_list")
		wantFromPageParams(t, parameters(t, doc, op, what), what)
		wantOK(t, op, what, "AgentSummaryPage")
	})

	t.Run("an agent's fields", func(t *testing.T) {
		doc := openAPI(t)
		const owner = "AgentSummary"
		props, required := shape(t, doc, owner)
		wantSet(t, owner+"'s properties", sortedKeys(props),
			[]string{"id", "type", "key", "displayName", "externalId", "owner", "source", "firstSeenAt"})
		wantSet(t, owner+"'s required properties", required, []string{"id", "type", "source"})

		wantFieldIs(t, owner, props, "type", "PrincipalType")
		wantFieldIs(t, owner, props, "source", "ObjectSource")
		wantFieldIs(t, owner, props, "owner", "PrincipalRef")
		if !isDateTime(props["firstSeenAt"]) {
			t.Errorf("%s's firstSeenAt is %s, want a date-time string", owner, describe(props["firstSeenAt"]))
		}
		if !isString(props["externalId"]) {
			t.Errorf("%s's externalId is %s, want a string", owner, describe(props["externalId"]))
		}
	})

	t.Run("the MCP server list operation", func(t *testing.T) {
		doc := openAPI(t)
		const what = "GET /api/v1/mcp-servers"
		op := getOperation(t, doc, "/api/v1/mcp-servers")
		wantOperationID(t, op, what, "McpServers_list")

		ps := parameters(t, doc, op, what)
		wantSet(t, what+"'s parameters", parameterNames(ps), []string{"cursor", "limit"})
		wantFromPageParams(t, ps, what)

		wantOK(t, op, what, "McpServerSummaryPage")
	})

	t.Run("an MCP server's fields", func(t *testing.T) {
		doc := openAPI(t)
		const owner = "McpServerSummary"
		props, required := shape(t, doc, owner)
		wantSet(t, owner+"'s properties", sortedKeys(props),
			[]string{"id", "key", "displayName", "owner", "source", "toolCount"})
		wantSet(t, owner+"'s required properties", required, []string{"id", "source", "toolCount"})

		wantFieldIs(t, owner, props, "source", "ObjectSource")
		if !isInt32(props["toolCount"]) {
			t.Errorf("%s's toolCount is %s, want an int32 integer", owner, describe(props["toolCount"]))
		}
		wantFieldIs(t, owner, props, "owner", "PrincipalRef")
	})

	t.Run("no vendor's name in the new shapes", func(t *testing.T) {
		doc := openAPI(t)
		for _, owner := range []string{"AgentSummary", "McpServerSummary"} {
			props, _ := shape(t, doc, owner)
			if len(props) == 0 {
				t.Errorf("%s has no properties, so this checked nothing", owner)
				continue
			}
			for _, name := range sortedKeys(props) {
				lower := strings.ToLower(name)
				for _, word := range vendorWords {
					if strings.Contains(lower, word) {
						t.Errorf("%s's property %s contains %q, a vendor's name (ADR-009)", owner, name, word)
					}
				}
			}
		}
	})

	// Not a scenario: the requirement's "a page of the registry's agents and
	// vendor agents" and "a page of the systems".
	t.Run("a page of agents, and one of MCP servers", func(t *testing.T) {
		doc := openAPI(t)
		wantPage(t, doc, "AgentSummaryPage", "AgentSummary")
		wantPage(t, doc, "McpServerSummaryPage", "McpServerSummary")
	})
}
