//go:build acceptance

package cedarevaluator

import "testing"

// intakeAgentInvokes is the intake agent invoking a model through the gateway.
func intakeAgentInvokes(name, model string, dataClasses ...string) policyCase {
	return policyCase{
		Name:      name,
		Principal: "agent:intake-agent", Action: "invoke", Resource: "model:" + model,
		DataClasses: dataClasses,
	}
}

// Requirement: Only an approved model takes traffic.
func TestOnlyAnApprovedModelTakesTraffic(t *testing.T) {
	t.Run("a deprecated model", func(t *testing.T) {
		e := newEnv(t)
		execOne(t, e.db, `
			UPDATE registry.model_approval SET status = 'deprecated'
			WHERE effective_to IS NULL
			  AND resource_id = (SELECT id FROM registry.resource WHERE type = 'model' AND key = 'model-x')`)

		c := intakeAgentInvokes("the intake agent sends internal data to deprecated Model X", "model-x", "internal")
		c.Expect, c.ReasonCode, c.Rule = "deny", "forbidden", "model-approval"
		e.wantCases(t, c)
	})

	t.Run("a model with no approval row", func(t *testing.T) {
		e := newEnv(t)
		addModel(t, e.db, "model-v", "CA", "")

		internal := intakeAgentInvokes("the intake agent sends internal data to Model V, never approved", "model-v", "internal")
		internal.Expect, internal.ReasonCode, internal.Rule = "deny", "forbidden", "model-approval"

		none := intakeAgentInvokes("the intake agent invokes Model V, never approved, with no data classes", "model-v")
		none.Expect, none.ReasonCode, none.Rule = "deny", "forbidden", "model-approval"

		e.wantCases(t, internal, none)
	})
}

// Requirement: Personal information stays in Canada.
func TestPersonalInformationStaysInCanada(t *testing.T) {
	t.Run("an approved model hosted elsewhere", func(t *testing.T) {
		e := newEnv(t)
		addModel(t, e.db, "model-u", "US", "{internal,public,pii}")

		agentPII := intakeAgentInvokes("the intake agent sends personal information to Model U, hosted in the US", "model-u", "pii")
		agentPII.Expect, agentPII.ReasonCode, agentPII.Rule = "deny", "forbidden", "pii-stays-in-canada"

		agentInternal := intakeAgentInvokes("the intake agent sends internal data to Model U", "model-u", "internal")
		agentInternal.Expect, agentInternal.Rule = "allow", "intake-agent-uses-models"

		mayaPII := policyCase{
			Name:      "Maya sends personal information to Model U",
			Principal: "person:maya.chen", Action: "invoke", Resource: "model:model-u",
			DataClasses: []string{"pii"},
			Expect:      "deny", ReasonCode: "forbidden", Rule: "pii-stays-in-canada",
		}

		e.wantCases(t, agentPII, agentInternal, mayaPII)
	})
}
