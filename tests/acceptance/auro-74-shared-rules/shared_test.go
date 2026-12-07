//go:build acceptance

package sharedrules

import (
	"slices"
	"testing"
)

// The seed's rules the shared-rule scenarios put in a second policy.
const (
	caseFilesStayInTheAgency = "case-files-stay-in-the-agency" // in northwind-access
	modelApproval            = "model-approval"                // in approved-models
)

// sendCaseFileTool is the case system's tool that case-files-stay-in-the-agency
// forbids.
const sendCaseFileTool = "tool:case-system.send-case-file"

// Requirement: A rule may be held by several policies.
func TestARuleMayBeHeldBySeveralPolicies(t *testing.T) {
	t.Run("a shared forbid decides once and names both policies", func(t *testing.T) {
		e := newEnv(t)
		const vendorAgents = "northwind-vendor-agents"
		if got := policiesHolding(t, e.db, caseFilesStayInTheAgency); got != northwindPolicy {
			t.Fatalf("setup: %s is held by %q, want %s alone", caseFilesStayInTheAgency, got, northwindPolicy)
		}
		addPolicy(t, e.db, vendorAgents, "Northwind vendor agents", "custom")
		holdRule(t, e.db, vendorAgents, caseFilesStayInTheAgency)
		if got, want := policiesHolding(t, e.db, caseFilesStayInTheAgency), northwindPolicy+","+vendorAgents; got != want {
			t.Fatalf("setup: %s is held by %q, want %q", caseFilesStayInTheAgency, got, want)
		}
		if got := scopeOf(t, e.db, vendorAgents); got != "" {
			t.Fatalf("setup: %s has scope %q, want none", vendorAgents, got)
		}

		c := policyCase{
			Name:      "the Applicant helper calls send_case_file for Maya, its forbid held by two policies",
			Principal: "vendor_agent:applicant-helper", OnBehalfOf: "person:maya.chen",
			Action: "call", Resource: sendCaseFileTool,
			Expect: "deny", ReasonCode: "forbidden", Rule: caseFilesStayInTheAgency,
			winningPolicy: northwindPolicy,
		}
		a := e.decide(t, c)[0]
		wantAnswer(t, c, a)

		// "Once for each" is per side. Neither policy has a scope, so the forbid
		// matches the Applicant helper and Maya alike, and AURO-89 lists both
		// sides in matched, Maya's with on_behalf_of. The actor's side must name
		// the rule once per policy, both custom, so by key. The person's side, if
		// the answer lists it, must do the same.
		want := []string{northwindPolicy, vendorAgents}
		if got := a.matchedPolicies(caseFilesStayInTheAgency, false); !slices.Equal(got, want) {
			t.Errorf("matched names %s for the actor in %q, want once each in %q\n%s",
				caseFilesStayInTheAgency, got, want, a.line)
		}
		if got := a.matchedPolicies(caseFilesStayInTheAgency, true); len(got) > 0 && !slices.Equal(got, want) {
			t.Errorf("matched names %s for the person acted for in %q, want once each in %q, or not at all\n%s",
				caseFilesStayInTheAgency, got, want, a.line)
		}

		const reason = "Blocked by case-files-stay-in-the-agency in northwind-access: A case file is never sent outside the agency."
		if a.Reason != reason {
			t.Errorf("reason is %q, want %q\n%s", a.Reason, reason, a.line)
		}
	})

	t.Run("a custom policy is named before an Auro default", func(t *testing.T) {
		e := newEnv(t)
		const northwindModels = "northwind-models"
		if got := policiesHolding(t, e.db, modelApproval); got != approvedModelsPolicy {
			t.Fatalf("setup: %s is held by %q, want %s alone", modelApproval, got, approvedModelsPolicy)
		}
		if got := queryString(t, e.db, `SELECT origin FROM registry.policy WHERE key = $1`, approvedModelsPolicy); got != "auro_default" {
			t.Fatalf("setup: %s's origin is %q, want auro_default", approvedModelsPolicy, got)
		}
		addPolicy(t, e.db, northwindModels, "Northwind models", "custom")
		holdRule(t, e.db, northwindModels, modelApproval)
		if got := scopeOf(t, e.db, northwindModels); got != "" {
			t.Fatalf("setup: %s has scope %q, want none", northwindModels, got)
		}

		c := policyCase{
			Name:      "Maya sends health information to Model X, model-approval held by Northwind's policy too",
			Principal: "person:maya.chen", Action: "invoke", Resource: "model:model-x",
			DataClasses: []string{"phi"},
			Expect:      "deny", Rule: modelApproval,
			winningPolicy: northwindModels,
		}
		a := e.decide(t, c)[0]
		wantAnswer(t, c, a)

		// By key alone approved-models would come first, so this order is the
		// custom-before-default rule's.
		want := []string{northwindModels, approvedModelsPolicy}
		if got := a.matchedPolicies(modelApproval, false); !slices.Equal(got, want) {
			t.Errorf("matched names %s in %q, want %q\n%s", modelApproval, got, want, a.line)
		}
	})
}
