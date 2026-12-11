//go:build acceptance

package clientneutralpacks

import "testing"

// Requirement: A client's route decides in the client's policy (ADDED).
func TestAClientsRouteDecidesInTheClientsPolicy(t *testing.T) {
	t.Run("personal information routes to an approved Canadian model", func(t *testing.T) {
		e := newEnv(t)
		c := intakeAgentInvokes("the intake agent sends personal information to Model X, routed by Northwind's own policy", "model-x", "pii")
		c.Expect, c.ReasonCode, c.Rule, c.RoutedTo = "allow", "routed", routeRule, "model:model-y"
		c.winningPolicy = northwindPolicy
		c.reason = "Routed by pii-to-approved-model in northwind-access: Personal information goes to a model approved for it."
		e.wantCases(t, c)
	})

	// "a client with no route" is a unit test: its snapshot is built from
	// packs/ alone, and the binary decides only from the registry (design.md,
	// "Test strategy").
}
