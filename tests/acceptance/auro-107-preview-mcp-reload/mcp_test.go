//go:build acceptance

package previewmcpreload

import "testing"

// The case system's three tools, by the keys design.md gives the seed.
const (
	updateCaseTool   = "tool:case-system.update-case"
	searchCasesTool  = "tool:case-system.search-cases"
	sendCaseFileTool = "tool:case-system.send-case-file"
)

// The rules this change adds, by @id.
const (
	updateGate                = "case-updates-need-approval"
	intakeAgentCaseTools      = "intake-agent-uses-case-tools"
	applicantHelperCaseTools  = "applicant-helper-uses-case-tools"
	caseFilesStayInTheAgency  = "case-files-stay-in-the-agency"
	vendorAgentsActForAPerson = "vendor-agents-act-for-a-person" // AURO-19's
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

// Requirement: Scene 4 gates through the gateway's MCP route.
func TestScene4GatesThroughTheGatewaysMCPRoute(t *testing.T) {
	e := newEnv(t)

	t.Run("the update tool and the search tool", func(t *testing.T) {
		noClasses := calls("the intake agent calls update_case with no data classes",
			"agent:intake-agent", "", updateCaseTool)
		noClasses.Expect, noClasses.ReasonCode, noClasses.Rule = "pending", "approval_required", updateGate

		pii := calls("the intake agent calls update_case with personal information",
			"agent:intake-agent", "", updateCaseTool)
		pii.DataClasses = []string{"pii"}
		pii.Expect, pii.ReasonCode, pii.Rule = "pending", "approval_required", updateGate

		approved := calls("the intake agent calls update_case with no data classes, approved",
			"agent:intake-agent", "", updateCaseTool)
		approved.Approved = true
		approved.Expect, approved.Rule = "allow", intakeAgentCaseTools

		search := calls("the intake agent calls search_cases", "agent:intake-agent", "", searchCasesTool)
		search.Expect, search.Rule = "allow", intakeAgentCaseTools

		send := calls("the intake agent calls send_case_file", "agent:intake-agent", "", sendCaseFileTool)
		send.Expect, send.ReasonCode, send.Rule = "deny", "forbidden", caseFilesStayInTheAgency

		e.wantCases(t, noClasses, pii, approved, search, send)
	})

	t.Run("no permit, no gate", func(t *testing.T) {
		c := calls("Maya calls update_case herself, through no agent", "person:maya.chen", "", updateCaseTool)
		c.Expect, c.ReasonCode = "deny", "no_permit"
		e.wantCases(t, c)
	})

	t.Run("on the hook", func(t *testing.T) {
		c := calls("the intake agent calls update_case on the hook, which can't wait",
			"agent:intake-agent", "", updateCaseTool)
		c.EntryPoint = "hook"
		c.Expect, c.ReasonCode, c.Rule = "deny", "approval_required", updateGate
		e.wantCases(t, c)
	})
}

// Requirement: The demo's three beats through the gateway's MCP route.
func TestTheDemosThreeBeatsThroughTheGatewaysMCPRoute(t *testing.T) {
	e := newEnv(t)
	const helper = "vendor_agent:applicant-helper"

	t.Run("Maya's three beats", func(t *testing.T) {
		search := calls("Allow: the Applicant helper calls search_cases for Maya", helper, "maya.chen", searchCasesTool)
		search.Expect, search.Rule = "allow", applicantHelperCaseTools

		send := calls("Blocked: the Applicant helper calls send_case_file for Maya", helper, "maya.chen", sendCaseFileTool)
		send.Expect, send.ReasonCode, send.Rule = "deny", "forbidden", caseFilesStayInTheAgency

		update := calls("Pending: the Applicant helper calls update_case for Maya", helper, "maya.chen", updateCaseTool)
		update.Expect, update.ReasonCode, update.Rule = "pending", "approval_required", updateGate

		approved := calls("Approved: the Applicant helper calls update_case for Maya, approved", helper, "maya.chen", updateCaseTool)
		approved.Approved = true
		approved.Expect, approved.Rule = "allow", applicantHelperCaseTools

		e.wantCases(t, search, send, update, approved)
	})

	t.Run("the Applicant helper acting for no one", func(t *testing.T) {
		c := calls("the Applicant helper calls search_cases for no one", helper, "", searchCasesTool)
		c.Expect, c.ReasonCode, c.Rule = "deny", "forbidden", vendorAgentsActForAPerson
		e.wantCases(t, c)
	})

	t.Run("another vendor agent calls a case tool", func(t *testing.T) {
		search := calls("Copilot calls search_cases for Maya", "vendor_agent:m365-copilot", "maya.chen", searchCasesTool)
		search.Expect, search.ReasonCode = "deny", "no_permit"

		// The requirement says search_cases or update_case: the Applicant
		// helper's grant names it alone, so Copilot has no permit for either,
		// and the update gate never runs for it.
		update := calls("Copilot calls update_case for Maya", "vendor_agent:m365-copilot", "maya.chen", updateCaseTool)
		update.Expect, update.ReasonCode = "deny", "no_permit"

		e.wantCases(t, search, update)
	})
}
