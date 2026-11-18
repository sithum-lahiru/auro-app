//go:build acceptance

package previewmcpreload

import "testing"

// copilotConnect is Microsoft 365 Copilot acting on a data source through
// Connect. An empty person is an act for no one.
func copilotConnect(name, action, person, resourceKey string) policyCase {
	c := policyCase{
		Name:       name,
		EntryPoint: "connect",
		Principal:  "vendor_agent:m365-copilot",
		Action:     action, Resource: "data_source:" + resourceKey,
	}
	if person != "" {
		c.OnBehalfOf = "person:" + person
	}
	return c
}

// Requirement: A vendor agent acts only for a person (AURO-19's, MODIFIED).
//
// The scenarios are AURO-19's, unchanged; the requirement now also says the
// Applicant helper may call the case system's tools, which "Maya's three
// beats" tests. They run here, after this change's rules are in the seed, so
// the Applicant helper's grant and the person's call permit are shown not to
// widen what any other vendor agent may do.
func TestAVendorAgentActsOnlyForAPerson(t *testing.T) {
	e := newEnv(t)

	// This scenario is given the seed alone, so it runs before public-notices
	// is added for the other two.
	t.Run("two forbids, no person and personal information", func(t *testing.T) {
		c := copilotConnect("Copilot reads the applicant files for no one", "read", "", "applicant-files")
		c.Expect, c.ReasonCode, c.Rule = "deny", "forbidden", "no-pii-reads-by-vendor-agents"
		e.wantCases(t, c)
	})

	addPublicNotices(t, e.db)

	t.Run("with and without a person", func(t *testing.T) {
		forJordan := copilotConnect("Copilot reads the public notices for Jordan", "read", "jordan.blake", "public-notices")
		forJordan.Expect, forJordan.Rule = "allow", "vendor-agents-read-for-a-person"

		forNoOne := copilotConnect("Copilot reads the public notices for no one", "read", "", "public-notices")
		forNoOne.Expect, forNoOne.ReasonCode, forNoOne.Rule = "deny", "forbidden", vendorAgentsActForAPerson

		e.wantCases(t, forJordan, forNoOne)
	})

	t.Run("reads only", func(t *testing.T) {
		c := copilotConnect("Copilot exports the public notices for Jordan", "export", "jordan.blake", "public-notices")
		c.Expect, c.ReasonCode = "deny", "no_permit"
		e.wantCases(t, c)
	})
}
