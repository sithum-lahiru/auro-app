//go:build acceptance

package clientneutralpacks

import "testing"

// The case system's tools, by the keys the seed gives them.
const (
	searchCasesTool  = "tool:case-system.search-cases"
	updateCaseTool   = "tool:case-system.update-case"
	sendCaseFileTool = "tool:case-system.send-case-file"
)

// The rules that decide the case system's tools.
const (
	intakeAgentCaseTools     = "intake-agent-uses-case-tools"
	updateGate               = "case-updates-need-approval"
	caseFilesStayInTheAgency = "case-files-stay-in-the-agency"
)

// calls is principal calling tool through the gateway, the case format's
// default way in. An empty person is a call for no one.
func calls(name, principal, person, tool string) policyCase {
	c := policyCase{Name: name, Principal: principal, Action: "call", Resource: tool}
	if person != "" {
		c.OnBehalfOf = "person:" + person
	}
	return c
}

// Requirement: A grant on a system's tools names them (ADDED).
func TestAGrantOnASystemsToolsNamesThem(t *testing.T) {
	t.Run("a new tool in the case system", func(t *testing.T) {
		e := newEnv(t)
		const closeCaseKey = "case-system.close-case"
		const closeCase = "tool:" + closeCaseKey
		addCaseTool(t, e.db, closeCaseKey, "close_case")
		if got := queryString(t, e.db, `
			SELECT s.key FROM registry.resource r JOIN registry.resource s ON s.id = r.system_id
			WHERE r.type = 'tool' AND r.key = $1 AND r.status = 'active'`, closeCaseKey); got != "case-system" {
			t.Fatalf("setup: %s's system is %q, want case-system", closeCaseKey, got)
		}

		agent := calls("the intake agent calls close_case, a tool no grant names", "agent:intake-agent", "", closeCase)
		agent.Expect, agent.ReasonCode = "deny", "no_permit"

		helper := calls("the Applicant helper calls close_case for Maya, a tool no grant names",
			"vendor_agent:applicant-helper", "maya.chen", closeCase)
		helper.Expect, helper.ReasonCode = "deny", "no_permit"

		// A control on the same ruleset: a tool a grant names is still allowed,
		// so the two denials are close_case's own.
		search := calls("the intake agent calls search_cases, a tool its grant names", "agent:intake-agent", "", searchCasesTool)
		search.Expect, search.Rule = "allow", intakeAgentCaseTools

		e.wantCases(t, agent, helper, search)

		// A second control, after the scenario's cases: the snapshot holds
		// close_case as a tool of the case system, so the denials above aren't
		// a tool the binary never saw. A rule over everything in the case system
		// decides it, as the old grants' `resource in system::"case-system"` did.
		const wholeSystem = "no-calls-in-the-case-system"
		addRule(t, e.db, rule{
			policy: northwindPolicy, key: wholeSystem, origin: "custom",
			action: "call", effect: "deny",
			rule: "No tool in the case system is called.",
			source: `@id("no-calls-in-the-case-system")
@rule("No tool in the case system is called.")
forbid (principal, action == Action::"call", resource in system::"case-system");
`,
		})
		seen := calls("the intake agent calls close_case, with a forbid over the whole case system", "agent:intake-agent", "", closeCase)
		seen.Expect, seen.ReasonCode, seen.Rule = "deny", "forbidden", wholeSystem
		e.wantCases(t, seen)
	})

	t.Run("the named tools still decide as before", func(t *testing.T) {
		e := newEnv(t)

		// Every case in Northwind's file passes as the file writes it.
		e.wantNorthwindCases(t)

		// The file still holds the three decisions the scenario names, so the
		// run above includes them.
		f := readCaseFile(t, northwindCasesPath)
		for _, want := range []struct{ tool, expect string }{
			{searchCasesTool, "allow"},
			{updateCaseTool, "pending"},
			{sendCaseFileTool, "deny"},
		} {
			found := false
			for _, c := range f.Cases {
				if c.Action == "call" && c.Resource == want.tool && c.Expect == want.expect {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("%s holds no case calling %s that expects %s", northwindCasesPath, want.tool, want.expect)
			}
		}

		// And each is decided by the rule the scenario names.
		search := calls("the intake agent calls search_cases", "agent:intake-agent", "", searchCasesTool)
		search.Expect, search.Rule = "allow", intakeAgentCaseTools

		update := calls("the intake agent calls update_case", "agent:intake-agent", "", updateCaseTool)
		update.Expect, update.ReasonCode, update.Rule = "pending", "approval_required", updateGate

		send := calls("the intake agent calls send_case_file", "agent:intake-agent", "", sendCaseFileTool)
		send.Expect, send.ReasonCode, send.Rule = "deny", "forbidden", caseFilesStayInTheAgency

		e.wantCases(t, search, update, send)
	})
}
