//go:build acceptance

package cedarevaluator

import "testing"

// mayaSendsPHI is Maya invoking Model X with health information, which only
// model-approval stands between.
func mayaSendsPHI(name string) policyCase {
	return policyCase{
		Name:      name,
		Principal: "person:maya.chen", Action: "invoke", Resource: "model:model-x",
		DataClasses: []string{"phi"},
	}
}

// Requirement: Approval only clears a gate.
func TestApprovalOnlyClearsAGate(t *testing.T) {
	t.Run("approved but forbidden", func(t *testing.T) {
		e := newEnv(t)
		c := intakeAgentInvokes("the intake agent sends health information to Model X, approved", "model-x", "phi")
		c.Approved = true
		c.Expect, c.ReasonCode, c.Rule = "deny", "forbidden", "model-approval"
		e.wantCases(t, c)
	})
}

// Requirement: Only active rules in active policies decide.
func TestOnlyActiveRulesInActivePoliciesDecide(t *testing.T) {
	t.Run("a policy not applied", func(t *testing.T) {
		e := newEnv(t)

		active := mayaSendsPHI("Maya sends health information to Model X, Approved models active")
		active.Expect, active.ReasonCode, active.Rule = "deny", "forbidden", "model-approval"
		e.wantCases(t, active)

		execOne(t, e.db, `
			UPDATE registry.policy SET status = 'not_applied', updated_at = now()
			WHERE key = $1`, approvedModelsPolicy)

		notApplied := mayaSendsPHI("Maya sends health information to Model X, Approved models not applied")
		notApplied.Expect, notApplied.Rule = "allow", "staff-use-models"
		e.wantCases(t, notApplied)
	})

	t.Run("a retired rule in an active policy", func(t *testing.T) {
		e := newEnv(t)
		execOne(t, e.db, `
			UPDATE registry.rule SET status = 'retired', retired_at = now(), updated_at = now()
			WHERE key = 'model-approval'`)
		if status := queryString(t, e.db, `SELECT status FROM registry.policy WHERE key = $1`, approvedModelsPolicy); status != "active" {
			t.Fatalf("setup: %s's status is %q, want active", approvedModelsPolicy, status)
		}

		c := mayaSendsPHI("Maya sends health information to Model X, model-approval retired")
		c.Expect, c.Rule = "allow", "staff-use-models"
		e.wantCases(t, c)
	})
}

// Requirement: Errors deny.
func TestErrorsDeny(t *testing.T) {
	t.Run("a rule that errors", func(t *testing.T) {
		e := newEnv(t)
		addRule(t, e.db, rule{
			policy: northwindPolicy, key: "invoke-overflows", origin: "custom",
			action: "invoke", effect: "deny",
			rule: "A rule that overflows on every invoke.",
			source: `@id("invoke-overflows")
@rule("A rule that overflows on every invoke.")
forbid (principal, action == Action::"invoke", resource is model)
when { 9223372036854775807 + 1 > 0 };
`,
		})

		c := intakeAgentInvokes("the intake agent sends internal data to Model X, past a rule that overflows", "model-x", "internal")
		c.Expect, c.ReasonCode = "deny", "evaluation_error"
		e.wantCases(t, c)
	})
}
