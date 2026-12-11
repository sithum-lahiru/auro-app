//go:build acceptance

package clientneutralpacks

import "testing"

// residencyRule is the residency forbid, in approved-models after AURO-146.
const residencyRule = "pii-stays-in-canada"

// Requirement: Auro's defaults keep personal information in Canada (ADDED).
func TestAurosDefaultsKeepPersonalInformationInCanada(t *testing.T) {
	t.Run("personal information to a model hosted elsewhere", func(t *testing.T) {
		e := newEnv(t)
		addModel(t, e.db, "model-u", "US", "{internal,public,pii}")

		c := intakeAgentInvokes("the intake agent sends personal information to Model U, approved for it and hosted in the US", "model-u", "pii")
		c.Expect, c.ReasonCode, c.Rule = "deny", "forbidden", residencyRule
		c.winningPolicy = approvedModelsPolicy
		c.reasonPrefix = "Blocked by pii-stays-in-canada in approved-models: "
		e.wantCases(t, c)
	})

	// "a client with no route sends personal information abroad" is a unit
	// test: its snapshot is built from packs/ alone, and the binary decides only
	// from the registry (design.md, "Test strategy").
}
