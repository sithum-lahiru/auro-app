//go:build acceptance

package cedarevaluator

import "testing"

// Requirement: Unknown and unregistered names deny before the rules.
//
// -cases builds each Call with no lookup of its own (design.md), so these test
// the check Evaluate runs, the one Decide runs too.
func TestUnknownAndUnregisteredNamesDenyBeforeTheRules(t *testing.T) {
	t.Run("a retired principal", func(t *testing.T) {
		e := newEnv(t)
		execOne(t, e.db, `
			UPDATE registry.principal SET status = 'retired', retired_at = now(), updated_at = now()
			WHERE type = 'agent' AND key = 'intake-agent'`)

		e.wantCases(t, policyCase{
			Name:      "the retired intake agent invokes Model X",
			Principal: "agent:intake-agent", Action: "invoke", Resource: "model:model-x",
			DataClasses: []string{"internal"},
			Expect:      "deny", ReasonCode: "unknown_principal", noWinning: true,
		})
	})

	e := newEnv(t)

	t.Run("unknown names", func(t *testing.T) {
		e.wantCases(t,
			policyCase{
				Name:      "an unregistered agent reads the applicant files",
				Principal: "agent:shadow-agent", Action: "read", Resource: "data_source:applicant-files",
				Expect: "deny", ReasonCode: "unknown_principal", noWinning: true,
			},
			policyCase{
				Name:      "the intake agent invokes an unregistered model",
				Principal: "agent:intake-agent", Action: "invoke", Resource: "model:model-z",
				Expect: "deny", ReasonCode: "unknown_resource", noWinning: true,
			},
		)
	})

	t.Run("a registered key under the wrong type", func(t *testing.T) {
		e.wantCases(t, policyCase{
			Name:      "the applicant helper, a vendor agent, named as an agent",
			Principal: "agent:applicant-helper", Action: "invoke", Resource: "model:model-x",
			DataClasses: []string{"internal"},
			Expect:      "deny", ReasonCode: "unknown_principal", noWinning: true,
		})
	})

	t.Run("acting for someone unregistered", func(t *testing.T) {
		e.wantCases(t, policyCase{
			Name:       "the applicant helper reads the applicant files for an unregistered person",
			EntryPoint: "hook",
			Principal:  "vendor_agent:applicant-helper", OnBehalfOf: "person:nobody",
			Action: "read", Resource: "data_source:applicant-files",
			Expect: "deny", ReasonCode: "unknown_principal", noWinning: true,
		})
	})
}
