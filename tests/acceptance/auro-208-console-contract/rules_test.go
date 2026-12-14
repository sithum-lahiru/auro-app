//go:build acceptance

package rulesandagents

import "testing"

// Requirement: Rules in the contract.
func TestRulesInTheContract(t *testing.T) {
	t.Run("the rule list operation", func(t *testing.T) {
		doc := openAPI(t)
		const what = "GET /api/v1/rules"
		op := getOperation(t, doc, "/api/v1/rules")
		wantOperationID(t, op, what, "Rules_list")

		ps := parameters(t, doc, op, what)
		wantSet(t, what+"'s parameters", parameterNames(ps), []string{"cursor", "limit", "origin", "status", "policy"})
		wantFromPageParams(t, ps, what)

		wantArrayFilter(t, ps, what, "origin", schemaIs("PolicyOrigin"), schemaPrefix+"PolicyOrigin")
		wantArrayFilter(t, ps, what, "status", schemaIs("RuleStatus"), schemaPrefix+"RuleStatus")
		if schema, ok := wantArrayFilter(t, ps, what, "policy", isString, "strings"); ok {
			if n, present := schema["maxItems"]; !present {
				t.Errorf("%s's policy schema has no maxItems, want 50: %s", what, describe(schema))
			} else if v, isNumber := number(n); !isNumber || v != 50 {
				t.Errorf("%s's policy schema has maxItems %v, want 50", what, n)
			}
		}

		wantOK(t, op, what, "RuleSummaryPage")
	})

	t.Run("the rule detail operation", func(t *testing.T) {
		doc := openAPI(t)
		const what = "GET /api/v1/rules/{key}"
		op := getOperation(t, doc, "/api/v1/rules/{key}")
		wantOperationID(t, op, what, "Rules_get")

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

		wantOK(t, op, what, "RuleDetail")
	})

	t.Run("a rule's fields", func(t *testing.T) {
		doc := openAPI(t)
		const owner = "RuleSummary"
		props, required := shape(t, doc, owner)
		wantSet(t, owner+"'s properties", sortedKeys(props),
			[]string{"id", "key", "description", "origin", "effect", "action", "status", "policies"})
		wantSet(t, owner+"'s required properties", required,
			[]string{"id", "key", "origin", "status", "policies"})

		wantFieldIs(t, owner, props, "origin", "PolicyOrigin")
		wantFieldIs(t, owner, props, "effect", "Effect")
		wantFieldIs(t, owner, props, "action", "Action")
		wantFieldIs(t, owner, props, "status", "RuleStatus")

		if items, ok := arrayItems(props["policies"]); !ok || !isSchema(items, "RulePolicy") {
			t.Errorf("%s's policies is %s, want an array of %sRulePolicy", owner, describe(props["policies"]), schemaPrefix)
		}
	})

	t.Run("a policy that holds a rule", func(t *testing.T) {
		doc := openAPI(t)
		const owner = "RulePolicy"
		props, required := shape(t, doc, owner)
		wantSet(t, owner+"'s properties", sortedKeys(props),
			[]string{"id", "key", "name", "version", "origin", "status"})
		wantSet(t, owner+"'s required properties", required,
			[]string{"id", "key", "origin", "status"})

		wantFieldIs(t, owner, props, "origin", "PolicyOrigin")
		wantFieldIs(t, owner, props, "status", "PolicyStatus")
	})

	t.Run("a rule in detail", func(t *testing.T) {
		doc := openAPI(t)
		summaryProps, summaryRequired := shape(t, doc, "RuleSummary")
		if len(summaryProps) == 0 {
			t.Fatal("RuleSummary has no properties, so RuleDetail's can't be checked against them")
		}
		for _, field := range []string{"cedar", "lastApply"} {
			if _, ok := summaryProps[field]; ok {
				t.Fatalf("RuleSummary already has %s, want it only in RuleDetail", field)
			}
		}

		const owner = "RuleDetail"
		props, required := shape(t, doc, owner)
		wantSet(t, owner+"'s properties", sortedKeys(props), append(sortedKeys(summaryProps), "cedar", "lastApply"))
		wantSet(t, owner+"'s required properties", required, summaryRequired)

		if !isString(props["cedar"]) {
			t.Errorf("%s's cedar is %s, want a string", owner, describe(props["cedar"]))
		}
		wantFieldIs(t, owner, props, "lastApply", "ApplyRef")
	})

	t.Run("the rule status enum", func(t *testing.T) {
		wantEnum(t, openAPI(t), "RuleStatus", []string{"active", "retired"})
	})

	// Not a scenario: the requirement's "a page of rules".
	t.Run("a page of rules", func(t *testing.T) {
		wantPage(t, openAPI(t), "RuleSummaryPage", "RuleSummary")
	})
}
