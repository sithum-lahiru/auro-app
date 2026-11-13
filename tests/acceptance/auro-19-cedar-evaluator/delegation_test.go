//go:build acceptance

package cedarevaluator

import "testing"

// intakeAgentReadGrant is the grant several scenarios add: the intake agent may
// read the applicant files.
const intakeAgentReadGrant = "intake-agent-reads-applicant-files"

func addIntakeAgentReadGrant(t *testing.T, e *env) {
	t.Helper()
	addRule(t, e.db, rule{
		policy: northwindPolicy, key: intakeAgentReadGrant, origin: "custom",
		action: "read", effect: "allow",
		rule: "The intake agent may read the applicant files.",
		source: `@id("intake-agent-reads-applicant-files")
@rule("The intake agent may read the applicant files.")
permit (
  principal == agent::"intake-agent",
  action == Action::"read",
  resource == data_source::"applicant-files"
);
`,
	})
}

// copilotReads is a Connect read by Microsoft 365 Copilot. An empty person is a
// read for no one.
func copilotReads(name, person, resourceKey string, dataClasses ...string) policyCase {
	c := policyCase{
		Name:       name,
		EntryPoint: "connect",
		Principal:  "vendor_agent:m365-copilot",
		Action:     "read", Resource: "data_source:" + resourceKey,
		DataClasses: dataClasses,
	}
	if person != "" {
		c.OnBehalfOf = "person:" + person
	}
	return c
}

// Requirement: An agent never exceeds the person it acts for.
func TestAnAgentNeverExceedsThePersonItActsFor(t *testing.T) {
	t.Run("the person may not", func(t *testing.T) {
		e := newEnv(t)
		addIntakeAgentReadGrant(t, e)

		// No control case for the agent alone: with no purpose it would lock the
		// Demo 1 exception, which the plan leaves to unit tests.
		e.wantCases(t, policyCase{
			Name:      "the intake agent reads the applicant files for Priya, who has no read grant",
			Principal: "agent:intake-agent", OnBehalfOf: "person:priya.nair",
			Action: "read", Resource: "data_source:applicant-files",
			Expect: "deny", ReasonCode: "no_permit",
		})
	})
}

// Requirement: A vendor agent acts only for a person.
func TestAVendorAgentActsOnlyForAPerson(t *testing.T) {
	t.Run("two forbids, no person and personal information", func(t *testing.T) {
		e := newEnv(t)
		c := copilotReads("Copilot reads the applicant files for no one", "", "applicant-files")
		c.Expect, c.ReasonCode, c.Rule = "deny", "forbidden", "no-pii-reads-by-vendor-agents"
		e.wantCases(t, c)
	})

	// Both remaining scenarios are given the seed plus public-notices.
	e := newEnv(t)
	addPublicNotices(t, e.db)

	t.Run("with and without a person", func(t *testing.T) {
		forJordan := copilotReads("Copilot reads the public notices for Jordan", "jordan.blake", "public-notices")
		forJordan.Expect, forJordan.Rule = "allow", "vendor-agents-read-for-a-person"

		forNoOne := copilotReads("Copilot reads the public notices for no one", "", "public-notices")
		forNoOne.Expect, forNoOne.ReasonCode, forNoOne.Rule = "deny", "forbidden", "vendor-agents-act-for-a-person"

		e.wantCases(t, forJordan, forNoOne)
	})

	t.Run("reads only", func(t *testing.T) {
		e.wantCases(t, policyCase{
			Name:       "Copilot exports the public notices for Jordan",
			EntryPoint: "connect",
			Principal:  "vendor_agent:m365-copilot", OnBehalfOf: "person:jordan.blake",
			Action: "export", Resource: "data_source:public-notices",
			Expect: "deny", ReasonCode: "no_permit",
		})
	})
}

// Requirement: Connect's reads are decided by the file's classes and the
// person's access.
func TestConnectsReadsAreDecidedByTheFilesClassesAndThePersonsAccess(t *testing.T) {
	t.Run("an unlabelled file, a labelled one, and other classes", func(t *testing.T) {
		e := newEnv(t)
		addResource(t, e.db, resource{typ: "system", key: "staff-workspace", dataClasses: "{}", residency: "CA"})
		addResource(t, e.db, resource{
			typ: "data_source", key: "staff-handbook", system: "staff-workspace",
			dataClasses: "{internal}", residency: "CA",
		})
		addResource(t, e.db, resource{
			typ: "data_source", key: "staff-files", system: "staff-workspace",
			dataClasses: "{}", residency: "CA",
		})

		handbook := copilotReads("Copilot reads the staff handbook for Maya, unlabelled", "maya.chen", "staff-handbook")
		handbook.Expect, handbook.Rule = "allow", "vendor-agents-read-for-a-person"

		pii := copilotReads("Copilot reads a staff file labelled personal information for Maya", "maya.chen", "staff-files", "pii")
		pii.Expect, pii.ReasonCode, pii.Rule = "deny", "forbidden", "no-pii-reads-by-vendor-agents"

		phi := copilotReads("Copilot reads a staff file labelled health information for Maya", "maya.chen", "staff-files", "phi")
		phi.Expect, phi.ReasonCode = "deny", "no_permit"

		pci := copilotReads("Copilot reads the staff handbook labelled card data for Maya", "maya.chen", "staff-handbook", "pci")
		pci.Expect, pci.ReasonCode = "deny", "no_permit"

		e.wantCases(t, handbook, pii, phi, pci)
	})

	t.Run("an unlabelled read of a personal-information source", func(t *testing.T) {
		e := newEnv(t)
		c := copilotReads("Copilot reads the applicant files for Maya, unlabelled", "maya.chen", "applicant-files")
		c.Expect, c.ReasonCode, c.Rule = "deny", "forbidden", "no-pii-reads-by-vendor-agents"
		e.wantCases(t, c)
	})
}
