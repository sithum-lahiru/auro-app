//go:build acceptance

package consolecontract

import "testing"

// Requirement: The deployment in the contract.
func TestTheDeploymentInTheContract(t *testing.T) {
	t.Run("the deployment operation", func(t *testing.T) {
		doc := openAPI(t)
		const what = "GET /api/v1/deployment"
		op := getOperation(t, doc, "/api/v1/deployment")
		wantOperationID(t, op, what, "getDeployment")
		if ps := parameters(t, doc, op, what); len(ps) != 0 {
			t.Errorf("%s's parameters are %q, want none", what, parameterNames(ps))
		}
		wantOK(t, op, what, "Deployment")

		props, required := shape(t, doc, "Deployment")
		wantSet(t, "Deployment's properties", sortedKeys(props), []string{"organisationName"})
		if len(required) != 0 {
			t.Errorf("Deployment requires %q, want nothing required", required)
		}
		if field, ok := props["organisationName"]; ok && !isString(field) {
			t.Errorf("Deployment's organisationName is %s, want a string", describe(field))
		}
	})
}
