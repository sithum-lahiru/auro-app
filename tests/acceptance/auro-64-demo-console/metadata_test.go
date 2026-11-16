//go:build acceptance

package democonsole

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"
)

// notMetadata are the columns of decisions.decision and approvals.approval that
// hold more than metadata (ADR-022).
var notMetadata = []string{"refs", "findings", "usage", "matched", "context", "note"}

// Requirement: Metadata only.
func TestMetadataOnly(t *testing.T) {
	t.Run("the response shape", func(t *testing.T) {
		doc := openAPI(t)
		schemas := fieldMap(t, doc, "components", "schemas")
		check := func(owner, property string) {
			for _, column := range notMetadata {
				if strings.EqualFold(property, column) {
					t.Errorf("%s has a property named %s", owner, property)
				}
			}
		}

		for _, name := range []string{"DecisionSummary", "DecisionDetail", "ApprovalSummary"} {
			if _, ok := schemas[name]; !ok {
				t.Errorf("components.schemas has no %s", name)
				continue
			}
			count := 0
			walkProperties(t, schemas, map[string]any{"$ref": "#/components/schemas/" + name}, map[string]bool{}, name,
				func(owner, property string) {
					count++
					check(owner, property)
				})
			if count == 0 {
				t.Errorf("%s has no properties, so this checked nothing", name)
			}
		}

		// Everything the five operations answer with, whatever its name.
		for _, path := range []string{
			"/api/v1/decisions",
			"/api/v1/decisions/{id}",
			"/api/v1/approvals",
			"/api/v1/evidence-packs",
			"/api/v1/evidence-packs/{id}/file",
		} {
			responses := fieldMap(t, doc, "paths", path, "get", "responses")
			for _, code := range sortedKeys(responses) {
				if !strings.HasPrefix(code, "2") {
					continue
				}
				content, _ := lookup(responses, code, "content")
				media, _ := mapping(content)
				for _, mediaType := range sortedKeys(media) {
					schema, _ := lookup(media, mediaType, "schema")
					walkProperties(t, schemas, schema, map[string]bool{}, "GET "+path+" "+code, check)
				}
			}
		}
	})

	// Not a scenario: the requirement's "under any field name". The content
	// columns of one decision and its approval hold marks no answer may carry.
	t.Run("no answer carries a content column", func(t *testing.T) {
		e := newEnv(t)
		auditor := e.auditor(t)
		tag := "nw" + strings.ToLower(rand.Text()[:12])
		mark := map[string]string{}
		for _, column := range notMetadata {
			mark[column] = tag + "-" + column
		}

		actor := newPrincipal(t, e.db, "agent", "Northwind Lettings Agent")
		now := time.Now().UTC()
		decision := newID()
		approval := insertApproval(t, e.db, approvalRow{
			requestedAt: now.Add(-10 * time.Minute), actorID: actor, pendingDecisionID: decision,
			context: `{"channel": "` + mark["context"] + `"}`, note: mark["note"],
		})
		insertDecision(t, e.db, decisionRow{
			id: decision, at: now.Add(-10 * time.Minute), result: "pending", actorID: actor, approvalID: approval,
			refs:     `{"trace": "` + mark["refs"] + `"}`,
			findings: `{"field": "` + mark["findings"] + `"}`,
			matched:  `["` + mark["matched"] + `"]`,
			usage:    `{"meter": "` + mark["usage"] + `"}`,
		})

		type answer struct {
			what string
			body []byte
		}
		var answers []answer
		listed := false
		for i, p := range listPages[decisionSummary](t, e, auditor, decisionsPath, nil) {
			answers = append(answers, answer{fmt.Sprintf("decision list page %d", i+1), p.body})
			listed = listed || containsID(idsOf(t, p.Items), decision)
		}
		if !listed {
			t.Fatalf("decision %s isn't listed, so the list proves nothing", decision)
		}
		detail := e.get(t, decisionsPath+"/"+decision, &auditor)
		wantStatus(t, detail, http.StatusOK)
		answers = append(answers, answer{"the decision's detail", detail.body})
		inbox := false
		for i, p := range listPages[approvalSummary](t, e, auditor, approvalsPath, nil) {
			answers = append(answers, answer{fmt.Sprintf("approval list page %d", i+1), p.body})
			inbox = inbox || containsID(idsOf(t, p.Items), approval)
		}
		if !inbox {
			t.Fatalf("approval %s isn't listed, so the inbox proves nothing", approval)
		}

		for _, a := range answers {
			for _, column := range notMetadata {
				if bytes.Contains(a.body, []byte(mark[column])) {
					t.Errorf("%s carries the %s column's content", a.what, column)
				}
			}
		}
	})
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
		name, local := strings.CutPrefix(ref, "#/components/schemas/")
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

// openAPI is the committed api/openapi/openapi.yaml, decoded as it is written.
func openAPI(t *testing.T) map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root(t), "api", "openapi", "openapi.yaml"))
	if err != nil {
		t.Fatalf("read api/openapi/openapi.yaml: %v", err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(data, &doc); err != nil {
		t.Fatalf("api/openapi/openapi.yaml is not YAML: %v", err)
	}
	return doc
}

// mapping is v as a mapping with string keys, however YAML decoded it.
func mapping(v any) (map[string]any, bool) {
	switch m := v.(type) {
	case map[string]any:
		return m, true
	case map[any]any:
		out := make(map[string]any, len(m))
		for key, value := range m {
			out[fmt.Sprint(key)] = value
		}
		return out, true
	default:
		return nil, false
	}
}

// lookup walks doc by keys.
func lookup(doc any, keys ...string) (any, bool) {
	cur := doc
	for _, key := range keys {
		m, ok := mapping(cur)
		if !ok {
			return nil, false
		}
		if cur, ok = m[key]; !ok {
			return nil, false
		}
	}
	return cur, true
}

// fieldMap is lookup, wanting a mapping, and failing the test when keys lead
// nowhere.
func fieldMap(t *testing.T, doc any, keys ...string) map[string]any {
	t.Helper()
	v, ok := lookup(doc, keys...)
	if !ok {
		t.Fatalf("the document has no %s", strings.Join(keys, " > "))
	}
	m, ok := mapping(v)
	if !ok {
		t.Fatalf("%s is not a mapping", strings.Join(keys, " > "))
	}
	return m
}

func sortedKeys(m map[string]any) []string {
	return slices.Sorted(maps.Keys(m))
}
