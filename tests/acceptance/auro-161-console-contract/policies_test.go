//go:build acceptance

package consolecontract

import (
	"slices"
	"strings"
	"testing"
)

// Requirement: Policies in the contract.
func TestPoliciesInTheContract(t *testing.T) {
	t.Run("the list operation", func(t *testing.T) {
		doc := openAPI(t)
		const what = "GET /api/v1/policies"
		op := getOperation(t, doc, "/api/v1/policies")
		wantOperationID(t, op, what, "Policies_list")

		ps := parameters(t, doc, op, what)
		wantSet(t, what+"'s parameters", parameterNames(ps), []string{"cursor", "limit", "status"})
		for _, name := range []string{"cursor", "limit"} {
			p, ok := findParameter(ps, name)
			if !ok {
				continue
			}
			if !strings.HasSuffix(p.ref, "PageParams."+name) {
				t.Errorf("%s's %s is %s, want the one PageParams declares, as a $ref into components.parameters",
					what, name, describe(p.raw))
			}
		}
		if p, ok := findParameter(ps, "status"); ok {
			if p.raw["in"] != "query" {
				t.Errorf("%s's status is in %v, want query", what, p.raw["in"])
			}
			if !p.notRequired() {
				t.Errorf("%s's status has required %v, want it not required", what, p.raw["required"])
			}
			if p.explodeFalse() {
				t.Errorf("%s's status says explode: false, want it sent exploded", what)
			}
			if items, ok := arrayItems(p.raw["schema"]); !ok || !isSchema(items, "PolicyStatus") {
				t.Errorf("%s's status schema is %s, want an array whose items are %sPolicyStatus",
					what, describe(p.raw["schema"]), schemaPrefix)
			}
		}

		wantOK(t, op, what, "PolicySummaryPage")
	})

	t.Run("the detail operation", func(t *testing.T) {
		doc := openAPI(t)
		const what = "GET /api/v1/policies/{key}"
		op := getOperation(t, doc, "/api/v1/policies/{key}")
		wantOperationID(t, op, what, "Policies_get")

		ps := parameters(t, doc, op, what)
		if names := parameterNames(ps); len(names) != 1 || names[0] != "key" {
			t.Errorf("%s's parameters are %q, want only key", what, names)
		}
		if p, ok := findParameter(ps, "key"); ok {
			if p.raw["in"] != "path" {
				t.Errorf("%s's key is in %v, want path", what, p.raw["in"])
			}
			schema := p.raw["schema"]
			if !isString(schema) {
				t.Errorf("%s's key schema is %s, want a string", what, describe(schema))
			}
			if n, ok := lookup(schema, "maxLength"); !ok {
				t.Errorf("%s's key has no maxLength, want 128", what)
			} else if v, isNumber := number(n); !isNumber || v != 128 {
				t.Errorf("%s's key has maxLength %v, want 128", what, n)
			}
		}

		wantOK(t, op, what, "PolicyDetail")
	})

	t.Run("a policy's fields", func(t *testing.T) {
		doc := openAPI(t)
		props, required := shape(t, doc, "PolicySummary")
		wantSet(t, "PolicySummary's properties", sortedKeys(props),
			[]string{"id", "key", "name", "origin", "version", "baseVersion", "mapsTo", "status", "ruleCount", "lastApply"})
		wantSet(t, "PolicySummary's required properties", required,
			[]string{"id", "key", "origin", "mapsTo", "status", "ruleCount"})

		if items, ok := arrayItems(props["mapsTo"]); !ok || !isString(items) {
			t.Errorf("PolicySummary's mapsTo is %s, want an array of strings", describe(props["mapsTo"]))
		}
		if !isInt32(props["ruleCount"]) {
			t.Errorf("PolicySummary's ruleCount is %s, want an int32 integer", describe(props["ruleCount"]))
		}
		for field, want := range map[string]string{"origin": "PolicyOrigin", "status": "PolicyStatus", "lastApply": "ApplyRef"} {
			if !isSchema(props[field], want) {
				t.Errorf("PolicySummary's %s is %s, want %s, directly or as the only entry of an allOf",
					field, describe(props[field]), want)
			}
		}
	})

	t.Run("a policy in detail", func(t *testing.T) {
		doc := openAPI(t)
		summaryProps, summaryRequired := shape(t, doc, "PolicySummary")
		if len(summaryProps) == 0 {
			t.Fatal("PolicySummary has no properties, so PolicyDetail's can't be checked against them")
		}
		if _, ok := summaryProps["rules"]; ok {
			t.Fatal("PolicySummary already has rules, want them only in PolicyDetail")
		}

		props, required := shape(t, doc, "PolicyDetail")
		wantSet(t, "PolicyDetail's properties", sortedKeys(props), append(sortedKeys(summaryProps), "rules"))
		wantSet(t, "PolicyDetail's required properties", required, append(slices.Clone(summaryRequired), "rules"))

		if items, ok := arrayItems(props["rules"]); !ok || !isSchema(items, "PolicyRule") {
			t.Errorf("PolicyDetail's rules is %s, want an array of %sPolicyRule", describe(props["rules"]), schemaPrefix)
		}
	})

	t.Run("a rule in a policy", func(t *testing.T) {
		doc := openAPI(t)
		props, required := shape(t, doc, "PolicyRule")
		wantSet(t, "PolicyRule's properties", sortedKeys(props),
			[]string{"id", "key", "position", "description", "effect", "action", "cedar", "activePolicyCount"})
		wantSet(t, "PolicyRule's required properties", required, []string{"id", "key", "activePolicyCount"})

		for _, field := range []string{"position", "activePolicyCount"} {
			if !isInt32(props[field]) {
				t.Errorf("PolicyRule's %s is %s, want an int32 integer", field, describe(props[field]))
			}
		}
		for field, want := range map[string]string{"effect": "Effect", "action": "Action"} {
			if !isSchema(props[field], want) {
				t.Errorf("PolicyRule's %s is %s, want %s, directly or as the only entry of an allOf",
					field, describe(props[field]), want)
			}
		}
	})

	t.Run("the apply a policy came from", func(t *testing.T) {
		doc := openAPI(t)
		props, required := shape(t, doc, "ApplyRef")
		wantSet(t, "ApplyRef's properties", sortedKeys(props), []string{"id", "repo", "ref", "commitSha", "finishedAt"})
		wantSet(t, "ApplyRef's required properties", required, []string{"id", "commitSha"})
		if !isDateTime(props["finishedAt"]) {
			t.Errorf("ApplyRef's finishedAt is %s, want a date-time string", describe(props["finishedAt"]))
		}
	})

	t.Run("the policy enums", func(t *testing.T) {
		doc := openAPI(t)
		wantEnum(t, doc, "PolicyStatus", []string{"active", "not_applied", "retired"})
		wantEnum(t, doc, "PolicyOrigin", []string{"auro_default", "custom"})
	})
}
