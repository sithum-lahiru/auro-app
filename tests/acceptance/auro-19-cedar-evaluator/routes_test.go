//go:build acceptance

package cedarevaluator

import (
	"strings"
	"testing"
)

// routeRule is the seed's route, in approved-models.
const routeRule = "pii-to-approved-model"

// routeToPattern matches a @route_to annotation, whatever model it names.
const routeToPattern = `@route_to\(\s*"[^"]*"\s*\)`

// intakeAgentSendsPII is scene 3's request: the intake agent sends personal
// information to Model X.
func intakeAgentSendsPII(name string) policyCase {
	return intakeAgentInvokes(name, "model-x", "pii")
}

// Requirement: A routed request is denied whenever the rules deny it on the
// target model.
func TestARoutedRequestIsDeniedWheneverTheRulesDenyItOnTheTargetModel(t *testing.T) {
	t.Run("the target's rules deny", func(t *testing.T) {
		e := newEnv(t)
		addModel(t, e.db, "model-w", "CA", "{internal,public}")
		editRule(t, e.db, routeRule, routeToPattern, `@route_to("model-w")`)
		if got := ruleCondition(t, e.db, routeRule); !strings.Contains(got, `@route_to("model-w")`) {
			t.Fatalf("setup: the route's condition doesn't route to model-w:\n%s", got)
		}

		c := intakeAgentSendsPII("personal information routed to Model W, which isn't approved for it")
		c.Expect, c.ReasonCode, c.Rule, c.RoutedTo = "deny", "forbidden", "model-approval", "model:model-w"
		e.wantCases(t, c)
	})

	t.Run("two targets", func(t *testing.T) {
		e := newEnv(t)
		addModel(t, e.db, "model-w", "CA", "{internal,public}")
		addRule(t, e.db, rule{
			policy: starterPolicy, key: "pii-to-model-w", origin: "auro_default",
			action: "invoke", effect: "route",
			rule: "Personal information goes to Model W.",
			source: `@id("pii-to-model-w")
@rule("Personal information goes to Model W.")
@outcome("route")
@route_to("model-w")
forbid (principal, action == Action::"invoke", resource is model)
when {
  context.data_classes.contains(data_class::"pii") &&
  !resource.allowed_data_classes.contains(data_class::"pii")
};
`,
		})

		c := intakeAgentSendsPII("personal information with two routes that disagree")
		c.Expect, c.ReasonCode, c.noWinning = "deny", "route_conflict", true
		e.wantCases(t, c)
	})

	t.Run("a route isn't followed twice", func(t *testing.T) {
		e := newEnv(t)
		addRule(t, e.db, rule{
			policy: northwindPolicy, key: "model-y-to-model-x", origin: "custom",
			action: "invoke", effect: "route",
			rule: "Requests to Model Y go to Model X.",
			source: `@id("model-y-to-model-x")
@rule("Requests to Model Y go to Model X.")
@outcome("route")
@route_to("model-x")
forbid (principal, action == Action::"invoke", resource is model)
when { resource == model::"model-y" };
`,
		})

		c := intakeAgentSendsPII("personal information is routed once, to Model Y")
		c.Expect, c.ReasonCode, c.Rule, c.RoutedTo = "allow", "routed", routeRule, "model:model-y"
		e.wantCases(t, c)
	})

	e := newEnv(t)

	t.Run("people and agents alike", func(t *testing.T) {
		e.wantCases(t,
			policyCase{
				Name:      "Maya sends personal information to Model X",
				Principal: "person:maya.chen", Action: "invoke", Resource: "model:model-x",
				DataClasses: []string{"pii"},
				Expect:      "allow", ReasonCode: "routed", Rule: routeRule, RoutedTo: "model:model-y",
			},
			policyCase{
				Name:      "Maya sends health information to Model X",
				Principal: "person:maya.chen", Action: "invoke", Resource: "model:model-x",
				DataClasses: []string{"phi"},
				Expect:      "deny", ReasonCode: "forbidden", Rule: "model-approval", noRoutedTo: true,
			},
		)
	})

	t.Run("on the hook and Connect", func(t *testing.T) {
		var cases []policyCase
		for _, entryPoint := range []string{"hook", "connect"} {
			cases = append(cases, policyCase{
				Name:       "the applicant helper sends personal information to Model X for Jordan, through " + entryPoint,
				EntryPoint: entryPoint,
				Principal:  "vendor_agent:applicant-helper", OnBehalfOf: "person:jordan.blake",
				Action: "invoke", Resource: "model:model-x", DataClasses: []string{"pii"},
				Expect: "deny", ReasonCode: "forbidden", Rule: routeRule, noRoutedTo: true,
			})
		}
		e.wantCases(t, cases...)
	})
}
