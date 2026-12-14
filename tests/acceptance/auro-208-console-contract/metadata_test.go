//go:build acceptance

package rulesandagents

import (
	"strings"
	"testing"
)

// notMetadata are the columns of decisions.decision and approvals.approval that
// hold more than metadata (ADR-022).
var notMetadata = []string{"refs", "findings", "usage", "matched", "context", "note"}

// Requirement: Metadata only.
//
// The delta modifies it by adding "the rule, agent and MCP server shapes". The
// first two scenarios are unchanged, and AURO-64's and AURO-161's suites check
// them too.
func TestMetadataOnly(t *testing.T) {
	t.Run("the response shape", func(t *testing.T) {
		wantNoContentColumn(t, openAPI(t), []string{"DecisionSummary", "DecisionDetail", "ApprovalSummary"})
	})

	t.Run("the new shapes", func(t *testing.T) {
		wantNoContentColumn(t, openAPI(t), []string{
			"PolicySummary", "PolicyDetail", "PolicyRule", "ApplyRef",
			"Summary", "DecisionCounts", "AiInUse", "PolicyCounts", "Deployment",
		})
	})

	t.Run("the rule, agent and MCP server shapes", func(t *testing.T) {
		wantNoContentColumn(t, openAPI(t), []string{
			"RuleSummary", "RuleDetail", "RulePolicy", "AgentSummary", "McpServerSummary",
		})
	})

	// Not a scenario: the requirement's "under any field name". Everything the
	// four new operations answer with, whatever its schema is called.
	t.Run("every new operation's answer", func(t *testing.T) {
		doc := openAPI(t)
		schemas := fieldMap(t, doc, "components", "schemas")
		for _, op := range newOperations {
			responses := fieldMap(t, doc, "paths", op.contractPath, "get", "responses")
			answers := 0
			for _, code := range sortedKeys(responses) {
				if !strings.HasPrefix(code, "2") {
					continue
				}
				content, _ := lookup(responses, code, "content")
				media, _ := mapping(content)
				for _, mediaType := range sortedKeys(media) {
					schema, _ := lookup(media, mediaType, "schema")
					answers++
					walkProperties(t, schemas, schema, map[string]bool{}, "GET "+op.contractPath+" "+code, checkProperty(t))
				}
			}
			if answers == 0 {
				t.Errorf("GET %s has no 2xx answer with content, so this checked nothing", op.contractPath)
			}
		}
	})
}

// wantNoContentColumn wants each named schema, and every schema it reaches, to
// have no property named for a content column.
func wantNoContentColumn(t *testing.T, doc map[string]any, names []string) {
	t.Helper()
	schemas := fieldMap(t, doc, "components", "schemas")
	check := checkProperty(t)
	for _, name := range names {
		if _, ok := schemas[name]; !ok {
			t.Errorf("components.schemas has no %s", name)
			continue
		}
		count := 0
		walkProperties(t, schemas, map[string]any{"$ref": schemaPrefix + name}, map[string]bool{}, name,
			func(owner, property string) {
				count++
				check(owner, property)
			})
		if count == 0 {
			t.Errorf("%s has no properties, so this checked nothing", name)
		}
	}
}

// checkProperty fails the test for a property named for a content column, in
// any case.
func checkProperty(t *testing.T) func(owner, property string) {
	return func(owner, property string) {
		for _, column := range notMetadata {
			if strings.EqualFold(property, column) {
				t.Errorf("%s has a property named %s", owner, property)
			}
		}
	}
}

// walkProperties calls found for every property of schema, and of every schema it
// reaches through $ref, allOf, anyOf, oneOf, items and additionalProperties.
// seen holds the components already walked.
func walkProperties(t *testing.T, schemas map[string]any, schema any, seen map[string]bool, owner string, found func(owner, property string)) {
	t.Helper()
	m, ok := mapping(schema)
	if !ok {
		return
	}
	if ref, ok := m["$ref"].(string); ok {
		name, local := strings.CutPrefix(ref, schemaPrefix)
		if !local {
			t.Errorf("%s refers to %s, outside components.schemas", owner, ref)
			return
		}
		if seen[name] {
			return
		}
		seen[name] = true
		target, ok := schemas[name]
		if !ok {
			t.Errorf("%s refers to %s, which components.schemas doesn't hold", owner, ref)
			return
		}
		walkProperties(t, schemas, target, seen, name, found)
		return
	}
	if props, ok := mapping(m["properties"]); ok {
		for _, name := range sortedKeys(props) {
			found(owner, name)
			walkProperties(t, schemas, props[name], seen, owner+"."+name, found)
		}
	}
	for _, key := range []string{"allOf", "anyOf", "oneOf"} {
		if list, ok := m[key].([]any); ok {
			for _, sub := range list {
				walkProperties(t, schemas, sub, seen, owner, found)
			}
		}
	}
	walkProperties(t, schemas, m["items"], seen, owner+"[]", found)
	walkProperties(t, schemas, m["additionalProperties"], seen, owner+"{}", found)
}
