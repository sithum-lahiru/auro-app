//go:build acceptance

package updatecard

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// The committed api/openapi/openapi.yaml is where `make generate` puts CardUpdate
// (tasks.md, 1.1), beside AURO-28's ApprovalCard and AURO-163's RequesterNotice,
// which no operation names either. An update is checked against it, so
// "CardUpdate's fields" are the contract's. These helpers are AURO-163's, copied.

// repoRoot is the repository's root: go test runs a package's tests in its
// directory.
func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatalf("find the repository root: %v", err)
	}
	return dir
}

// openAPI is the committed api/openapi/openapi.yaml, decoded as it is written.
func openAPI(t *testing.T) map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repoRoot(t), "api", "openapi", "openapi.yaml"))
	if err != nil {
		t.Fatalf("read api/openapi/openapi.yaml: %v", err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(data, &doc); err != nil {
		t.Fatalf("api/openapi/openapi.yaml is not YAML: %v", err)
	}
	return doc
}

// mapping is v as a mapping with string keys, however YAML or JSON decoded it.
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

func list(v any) []any {
	l, _ := v.([]any)
	return l
}

// schemaRef is a reference to a schema in components.schemas.
func schemaRef(name string) map[string]any {
	return map[string]any{"$ref": "#/components/schemas/" + name}
}

// resolve follows $ref until it reaches a schema.
func resolve(doc map[string]any, schema any) (map[string]any, bool) {
	s, ok := mapping(schema)
	for hops := 0; ok && hops < 32; hops++ {
		ref, isRef := s["$ref"].(string)
		if !isRef {
			return s, true
		}
		name, local := strings.CutPrefix(ref, "#/components/schemas/")
		if !local {
			return nil, false
		}
		components, _ := mapping(doc["components"])
		schemas, _ := mapping(components["schemas"])
		s, ok = mapping(schemas[name])
	}
	return nil, false
}

// declaredProperties are a schema's properties, with those of everything in its
// allOf.
func declaredProperties(doc, s map[string]any) map[string]any {
	props := map[string]any{}
	if own, ok := mapping(s["properties"]); ok {
		maps.Copy(props, own)
	}
	for _, part := range list(s["allOf"]) {
		if sub, ok := resolve(doc, part); ok {
			maps.Copy(props, declaredProperties(doc, sub))
		}
	}
	return props
}

// extraProperties is the schema of a key a schema doesn't name, and whether it
// allows one at all, as a Record does.
func extraProperties(doc, s map[string]any) (any, bool) {
	switch extra := s["additionalProperties"].(type) {
	case nil:
	case bool:
		if extra {
			return nil, true
		}
	default:
		if _, ok := mapping(extra); ok {
			return extra, true
		}
	}
	for _, part := range list(s["allOf"]) {
		if sub, ok := resolve(doc, part); ok {
			if schema, allowed := extraProperties(doc, sub); allowed {
				return schema, true
			}
		}
	}
	return nil, false
}

// itemsOf is an array schema's items.
func itemsOf(doc, s map[string]any) (any, bool) {
	if items, ok := s["items"]; ok {
		return items, true
	}
	for _, part := range list(s["allOf"]) {
		if sub, ok := resolve(doc, part); ok {
			if items, ok := itemsOf(doc, sub); ok {
				return items, true
			}
		}
	}
	return nil, false
}

// undeclaredKeys lists every key in value, at any depth, that the schema doesn't
// declare, by its path from path.
func undeclaredKeys(doc map[string]any, schema, value any, path string) []string {
	s, ok := resolve(doc, schema)
	if !ok {
		return []string{path + " (the contract has no schema for it)"}
	}
	if alternatives := slices.Concat(list(s["anyOf"]), list(s["oneOf"])); len(alternatives) > 0 {
		var best []string
		for i, alternative := range alternatives {
			got := undeclaredKeys(doc, alternative, value, path)
			if len(got) == 0 {
				return nil
			}
			if i == 0 || len(got) < len(best) {
				best = got
			}
		}
		return best
	}
	switch v := value.(type) {
	case map[string]any:
		props := declaredProperties(doc, s)
		var out []string
		for _, key := range slices.Sorted(maps.Keys(v)) {
			if sub, ok := props[key]; ok {
				out = append(out, undeclaredKeys(doc, sub, v[key], path+"."+key)...)
				continue
			}
			if extra, allowed := extraProperties(doc, s); allowed {
				if extra != nil {
					out = append(out, undeclaredKeys(doc, extra, v[key], path+"."+key)...)
				}
				continue
			}
			out = append(out, path+"."+key)
		}
		return out
	case []any:
		items, ok := itemsOf(doc, s)
		if !ok {
			return []string{path + " (a list where the contract has none)"}
		}
		var out []string
		for i, item := range v {
			out = append(out, undeclaredKeys(doc, items, item, fmt.Sprintf("%s[%d]", path, i))...)
		}
		return out
	}
	return nil
}

// propertyNames are a component schema's property names, sorted.
func propertyNames(t *testing.T, doc map[string]any, name string) []string {
	t.Helper()
	s, ok := resolve(doc, schemaRef(name))
	if !ok {
		t.Fatalf("components.schemas in api/openapi/openapi.yaml has no %s", name)
	}
	return slices.Sorted(maps.Keys(declaredProperties(doc, s)))
}
