//go:build acceptance

package cedarevaluator

import "testing"

// Requirement: A data source is read only for a purpose it is held for.
//
// "no stated purpose" is marked "(unit test)": it is the Demo 1 exception, and
// the plan keeps it unlocked so tightening it needs no re-lock.
func TestADataSourceIsReadOnlyForAPurposeItIsHeldFor(t *testing.T) {
	t.Run("a purpose the data source isn't held for", func(t *testing.T) {
		e := newEnv(t)
		e.wantCases(t, policyCase{
			Name:      "the intake agent reads the applicant files for marketing",
			Principal: "agent:intake-agent", Action: "read", Resource: "data_source:applicant-files",
			Purpose: "marketing",
			Expect:  "deny", ReasonCode: "forbidden", Rule: "reads-only-for-a-held-purpose",
		})
	})

	t.Run("a held purpose", func(t *testing.T) {
		e := newEnv(t)
		addIntakeAgentReadGrant(t, e)
		e.wantCases(t, policyCase{
			Name:      "the intake agent reads the applicant files for application assessment",
			Principal: "agent:intake-agent", Action: "read", Resource: "data_source:applicant-files",
			Purpose: "application_assessment",
			Expect:  "allow", Rule: intakeAgentReadGrant,
		})
	})

	t.Run("a data source with no purposes", func(t *testing.T) {
		e := newEnv(t)
		addPublicNotices(t, e.db)
		c := copilotReads("Copilot reads the public notices for Jordan, for marketing", "jordan.blake", "public-notices")
		c.Purpose = "marketing"
		c.Expect, c.Rule = "allow", "vendor-agents-read-for-a-person"
		e.wantCases(t, c)
	})
}
