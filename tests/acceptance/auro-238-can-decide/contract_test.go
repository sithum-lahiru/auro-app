//go:build acceptance

package candecide

// "in the contract" reads the committed api/jsonschema/, which `make generate`
// writes from api/typespec/console.tsp (tasks.md, 1.1), as it is written.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// root is the repository's root: go test runs a package's tests in its directory.
func root(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatalf("find the repository root: %v", err)
	}
	return dir
}

// jsonSchema is api/jsonschema/<file>, failing the test when it's missing or
// isn't a JSON object.
func jsonSchema(t *testing.T, file string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root(t), "api", "jsonschema", file))
	if err != nil {
		t.Fatalf("read api/jsonschema/%s: %v", file, err)
	}
	var schema map[string]any
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatalf("api/jsonschema/%s is not a JSON object: %v", file, err)
	}
	return schema
}

// stringList is v as a list of strings, and nil when it isn't one.
func stringList(v any) []string {
	list, _ := v.([]any)
	out := make([]string, 0, len(list))
	for _, item := range list {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// refersTo reports whether s is a reference to file: a $ref to it, with nothing
// beside it that shapes a value of its own (a description may sit beside it, as
// TypeSpec writes a doc comment), or an allOf holding only that $ref.
func refersTo(s any, file string) bool {
	m, ok := s.(map[string]any)
	if !ok {
		return false
	}
	for _, shaping := range []string{"type", "properties", "items", "anyOf", "oneOf", "enum", "additionalProperties"} {
		if _, present := m[shaping]; present {
			return false
		}
	}
	if ref, isRef := m["$ref"].(string); isRef {
		return ref == file
	}
	all, _ := m["allOf"].([]any)
	if len(all) != 1 {
		return false
	}
	only, ok := all[0].(map[string]any)
	return ok && len(only) == 1 && only["$ref"] == file
}
