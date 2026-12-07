//go:build acceptance

package sharedrules

import "testing"

// The seed's rules the scope scenarios expect to decide.
const (
	intakeAgentUsesModels = "intake-agent-uses-models"
	routeRule             = "pii-to-approved-model" // in approved-models
)

// intakeAgentInvokes is the intake agent invoking a model through the gateway.
func intakeAgentInvokes(name, model string, dataClasses ...string) policyCase {
	return policyCase{
		Name:      name,
		Principal: "agent:intake-agent", Action: "invoke", Resource: "model:" + model,
		DataClasses: dataClasses,
	}
}

// Requirement: A policy decides only within its scope.
func TestAPolicyDecidesOnlyWithinItsScope(t *testing.T) {
	// The first two scenarios share one ruleset, as the second's "the same
	// ruleset" says: northwind-vendor-agents, scoped to vendor agents, holding
	// no-model-x and nothing else, and no-model-x in no other policy.
	const vendorAgents = "northwind-vendor-agents"
	const noModelX = "no-model-x"
	scoped := newEnv(t)
	addPolicy(t, scoped.db, vendorAgents, "Northwind vendor agents", "custom")
	addScopeValue(t, scoped.db, vendorAgents, "principal_type", "vendor_agent")
	addRule(t, scoped.db, rule{
		policy: vendorAgents, key: noModelX, origin: "custom",
		action: "invoke", effect: "deny",
		rule: "No request goes to Model X.",
		source: `@id("no-model-x")
@rule("No request goes to Model X.")
forbid (principal, action == Action::"invoke", resource == model::"model-x");
`,
	})
	if got := policiesHolding(t, scoped.db, noModelX); got != vendorAgents {
		t.Fatalf("setup: %s is held by %q, want %s alone", noModelX, got, vendorAgents)
	}
	if got, want := scopeOf(t, scoped.db, vendorAgents), "principal_type=vendor_agent"; got != want {
		t.Fatalf("setup: %s has scope %q, want %q", vendorAgents, got, want)
	}

	t.Run("an out-of-scope forbid doesn't decide", func(t *testing.T) {
		c := intakeAgentInvokes("the intake agent sends internal data to Model X, the forbid scoped to vendor agents", "model-x", "internal")
		c.Expect, c.Rule = "allow", intakeAgentUsesModels
		scoped.wantCases(t, c)
	})

	t.Run("an in-scope forbid decides", func(t *testing.T) {
		scoped.wantCases(t, policyCase{
			Name:      "Copilot sends internal data to Model X for Maya, the forbid scoped to vendor agents",
			Principal: "vendor_agent:m365-copilot", OnBehalfOf: "person:maya.chen",
			Action: "invoke", Resource: "model:model-x", DataClasses: []string{"internal"},
			Expect: "deny", ReasonCode: "forbidden", Rule: noModelX,
			winningPolicy: vendorAgents,
		})
	})

	// "a group scope follows the token's claims" is a unit test: a case can't
	// carry a token's group claims (design.md, "Test strategy").

	t.Run("a resource scope covers its system's tools", func(t *testing.T) {
		e := newEnv(t)
		const caseSystem = "northwind-case-system"
		const noCaseTools = "no-case-tools"
		if got := queryString(t, e.db, `
			SELECT s.key FROM registry.resource r JOIN registry.resource s ON s.id = r.system_id
			WHERE r.type = 'tool' AND r.key = 'case-system.update-case'`); got != "case-system" {
			t.Fatalf("setup: case-system.update-case's system is %q, want case-system", got)
		}
		addPolicy(t, e.db, caseSystem, "Northwind case system", "custom")
		addScopeTarget(t, e.db, caseSystem, "resource", resourceID(t, e.db, "system", "case-system"))
		addRule(t, e.db, rule{
			policy: caseSystem, key: noCaseTools, origin: "custom",
			action: "call", effect: "deny",
			rule: "No one calls a tool where this policy applies.",
			source: `@id("no-case-tools")
@rule("No one calls a tool where this policy applies.")
forbid (principal, action == Action::"call", resource);
`,
		})

		update := policyCase{
			Name:      "the intake agent calls update_case, a tool the case system holds",
			Principal: "agent:intake-agent", Action: "call", Resource: "tool:case-system.update-case",
			Expect: "deny", ReasonCode: "forbidden", Rule: noCaseTools,
		}
		invoke := intakeAgentInvokes("the intake agent sends internal data to Model X, outside the case system", "model-x", "internal")
		invoke.Expect, invoke.Rule = "allow", intakeAgentUsesModels
		e.wantCases(t, update, invoke)
	})

	t.Run("a resource scope follows a route", func(t *testing.T) {
		e := newEnv(t)
		const modelY = "northwind-model-y"
		const modelYForbid = "no-invokes-where-scoped"
		addPolicy(t, e.db, modelY, "Northwind Model Y", "custom")
		addScopeTarget(t, e.db, modelY, "resource", resourceID(t, e.db, "model", "model-y"))
		addRule(t, e.db, rule{
			policy: modelY, key: modelYForbid, origin: "custom",
			action: "invoke", effect: "deny",
			rule: "No model is invoked where this policy applies.",
			source: `@id("no-invokes-where-scoped")
@rule("No model is invoked where this policy applies.")
forbid (principal, action == Action::"invoke", resource is model);
`,
		})

		routed := intakeAgentInvokes("the intake agent sends personal information to Model X, routed to Model Y", "model-x", "pii")
		routed.Expect, routed.ReasonCode, routed.Rule, routed.RoutedTo = "deny", "forbidden", modelYForbid, "model:model-y"

		// A control from the requirement's text, on the same ruleset: with no
		// route, every rule sees Model X, which the policy's scope doesn't
		// cover. Without it, a scope that ignored resource would pass.
		direct := intakeAgentInvokes("the intake agent sends internal data to Model X, not routed", "model-x", "internal")
		direct.Expect, direct.Rule, direct.noRoutedTo = "allow", intakeAgentUsesModels, true

		e.wantCases(t, routed, direct)
	})

	t.Run("a route sees the requested model", func(t *testing.T) {
		e := newEnv(t)
		if got := scopeOf(t, e.db, approvedModelsPolicy); got != "" {
			t.Fatalf("setup: the seed's %s has scope %q, want none before the scenario's", approvedModelsPolicy, got)
		}
		for _, key := range []string{routeRule, modelApproval} {
			if got := policiesHolding(t, e.db, key); got != approvedModelsPolicy {
				t.Fatalf("setup: %s is held by %q, want %s alone", key, got, approvedModelsPolicy)
			}
		}
		addScopeTarget(t, e.db, approvedModelsPolicy, "resource", resourceID(t, e.db, "model", "model-x"))

		c := intakeAgentInvokes("the intake agent sends personal information to Model X, Approved models scoped to Model X", "model-x", "pii")
		c.Expect, c.ReasonCode, c.Rule, c.RoutedTo = "allow", "routed", routeRule, "model:model-y"
		e.wantCases(t, c)
	})

	t.Run("the demo decides as before", func(t *testing.T) {
		e := newEnv(t)
		if got, want := scopeOf(t, e.db, starterPolicy), "principal_type=agent,principal_type=vendor_agent"; got != want {
			t.Fatalf("setup: the seed's %s has scope %q, want %q", starterPolicy, got, want)
		}

		f := readCaseFile(t, northwindCasesPath)
		out := e.runNorthwind(t)
		if out.code != 0 {
			t.Fatalf("authorizer -cases %s exited %d, want 0\nstderr:\n%s\nstdout:\n%s",
				northwindCasesPath, out.code, out.stderr, out.stdout)
		}
		answers := parseAnswers(t, out.stdout, len(f.Cases))
		for i, c := range f.Cases {
			wantAnswer(t, c, answers[i])
		}
	})

	// "cached sets answer as a fresh build" is a unit test: the binary builds
	// one snapshot per run, and its cache can't be seen from outside.
}
