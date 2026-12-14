//go:build acceptance

package rulesandagents

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// The committed api/openapi/openapi.yaml is what `make generate` writes from
// api/typespec/console.tsp (tasks.md, 1.1), so these helpers read it as it is
// written, and follow $ref only into components. Most are AURO-161's.

const (
	schemaPrefix    = "#/components/schemas/"
	parameterPrefix = "#/components/parameters/"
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

// stringList is v as a list of strings.
func stringList(v any) ([]string, bool) {
	list, ok := v.([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		s, ok := item.(string)
		if !ok {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}

// number is v as a float64, if it is a number.
func number(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case uint64:
		return float64(n), true
	case float64:
		return n, true
	default:
		return 0, false
	}
}

// describe is v as compact JSON, for failure messages.
func describe(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(data)
}

// wantSet wants got and want to hold the same names, in any order.
func wantSet(t *testing.T, what string, got, want []string) {
	t.Helper()
	g := slices.Sorted(slices.Values(got))
	w := slices.Sorted(slices.Values(want))
	if !slices.Equal(g, w) {
		t.Errorf("%s are %q, want exactly %q", what, g, w)
	}
}

// getOperation is paths[path].get, failing the test when the contract has none.
func getOperation(t *testing.T, doc map[string]any, path string) map[string]any {
	t.Helper()
	v, ok := lookup(doc, "paths", path, "get")
	if !ok {
		t.Fatalf("api/openapi/openapi.yaml has no paths.%s.get", path)
	}
	op, ok := mapping(v)
	if !ok {
		t.Fatalf("paths.%s.get is not a mapping", path)
	}
	return op
}

func wantOperationID(t *testing.T, op map[string]any, what, want string) {
	t.Helper()
	if got := op["operationId"]; got != want {
		t.Errorf("%s's operationId is %v, want %s", what, got, want)
	}
}

// wantOK wants op's 200 response to be name, as application/json.
func wantOK(t *testing.T, op map[string]any, what, name string) {
	t.Helper()
	schema, ok := lookup(op, "responses", "200", "content", "application/json", "schema")
	if !ok {
		t.Errorf("%s has no 200 response with an application/json schema", what)
		return
	}
	if !isSchema(schema, name) {
		t.Errorf("%s's 200 response is %s, want %s%s", what, describe(schema), schemaPrefix, name)
	}
}

// parameter is one of an operation's parameters, with a $ref into
// components.parameters followed. ref is that component's key, and "" for a
// parameter written in place.
type parameter struct {
	name string
	ref  string
	raw  map[string]any
}

// parameters are op's parameters, in order. A missing list is no parameters.
func parameters(t *testing.T, doc, op map[string]any, what string) []parameter {
	t.Helper()
	listed, present := op["parameters"]
	if !present || listed == nil {
		return nil
	}
	entries, ok := listed.([]any)
	if !ok {
		t.Fatalf("%s's parameters are %s, want a list", what, describe(listed))
	}
	var out []parameter
	for i, entry := range entries {
		m, ok := mapping(entry)
		if !ok {
			t.Fatalf("%s's parameter %d is %s, want a mapping", what, i, describe(entry))
		}
		p := parameter{raw: m}
		if ref, isRef := m["$ref"].(string); isRef {
			key, local := strings.CutPrefix(ref, parameterPrefix)
			if !local {
				t.Errorf("%s's parameter %d refers to %s, outside components.parameters", what, i, ref)
				continue
			}
			target, found := lookup(doc, "components", "parameters", key)
			resolved, isMap := mapping(target)
			if !found || !isMap {
				t.Errorf("%s's parameter %d refers to %s, which components.parameters doesn't hold", what, i, ref)
				continue
			}
			p.ref, p.raw = key, resolved
		}
		p.name, _ = p.raw["name"].(string)
		out = append(out, p)
	}
	return out
}

func parameterNames(ps []parameter) []string {
	names := make([]string, 0, len(ps))
	for _, p := range ps {
		names = append(names, p.name)
	}
	return names
}

// findParameter is the parameter named name.
func findParameter(ps []parameter, name string) (parameter, bool) {
	for _, p := range ps {
		if p.name == name {
			return p, true
		}
	}
	return parameter{}, false
}

// notRequired reports whether p's required is absent or false.
func (p parameter) notRequired() bool {
	v, present := p.raw["required"]
	return !present || v == false
}

// explodeFalse reports whether p says explode: false.
func (p parameter) explodeFalse() bool {
	v, present := p.raw["explode"]
	return present && v == false
}

// wantFromPageParams wants ps to hold cursor and limit, each the one PageParams
// declares, as a $ref into components.parameters.
func wantFromPageParams(t *testing.T, ps []parameter, what string) {
	t.Helper()
	for _, name := range []string{"cursor", "limit"} {
		p, ok := findParameter(ps, name)
		if !ok {
			t.Errorf("%s has no %s parameter, want the one PageParams declares", what, name)
			continue
		}
		if !strings.HasSuffix(p.ref, "PageParams."+name) {
			t.Errorf("%s's %s is %s, want the one PageParams declares, as a $ref into components.parameters",
				what, name, describe(p.raw))
		}
	}
}

// wantArrayFilter wants ps to hold a filter named name that is in the query, not
// required, with no explode: false, and an array whose items pass items, which
// itemsWant describes. It returns the filter's array schema, for checks of its
// own, and false when there's none to check.
func wantArrayFilter(t *testing.T, ps []parameter, what, name string, items func(any) bool, itemsWant string) (map[string]any, bool) {
	t.Helper()
	p, ok := findParameter(ps, name)
	if !ok {
		t.Errorf("%s has no %s parameter", what, name)
		return nil, false
	}
	if p.raw["in"] != "query" {
		t.Errorf("%s's %s is in %v, want query", what, name, p.raw["in"])
	}
	if !p.notRequired() {
		t.Errorf("%s's %s has required %v, want it not required", what, name, p.raw["required"])
	}
	if p.explodeFalse() {
		t.Errorf("%s's %s says explode: false, want it sent exploded", what, name)
	}
	schema, isMap := mapping(p.raw["schema"])
	got, isArray := arrayItems(p.raw["schema"])
	if !isMap || !isArray {
		t.Errorf("%s's %s schema is %s, want an array whose items are %s", what, name, describe(p.raw["schema"]), itemsWant)
		return nil, false
	}
	if !items(got) {
		t.Errorf("%s's %s items are %s, want %s", what, name, describe(got), itemsWant)
	}
	return schema, true
}

// isSchema reports whether s is the component name: a $ref to it, or an allOf
// holding only that $ref, which is how TypeSpec writes a reference that carries
// a doc comment or a default of its own (design.md, Test strategy).
func isSchema(s any, name string) bool {
	m, ok := mapping(s)
	if !ok {
		return false
	}
	want := schemaPrefix + name
	if ref, isRef := m["$ref"].(string); isRef {
		return ref == want
	}
	for _, shaping := range []string{"type", "properties", "items", "anyOf", "oneOf", "enum", "additionalProperties"} {
		if _, present := m[shaping]; present {
			return false
		}
	}
	all, _ := m["allOf"].([]any)
	if len(all) != 1 {
		return false
	}
	only, ok := mapping(all[0])
	if !ok || len(only) != 1 {
		return false
	}
	return only["$ref"] == want
}

// schemaIs is isSchema for name, as a check wantArrayFilter can take.
func schemaIs(name string) func(any) bool {
	return func(s any) bool { return isSchema(s, name) }
}

// wantFieldIs wants props[field] to be the component name, directly or as the
// only entry of an allOf.
func wantFieldIs(t *testing.T, owner string, props map[string]any, field, name string) {
	t.Helper()
	if !isSchema(props[field], name) {
		t.Errorf("%s's %s is %s, want %s, directly or as the only entry of an allOf",
			owner, field, describe(props[field]), name)
	}
}

// component is components.schemas[name], failing the test when there's none.
func component(t *testing.T, doc map[string]any, name string) map[string]any {
	t.Helper()
	v, ok := lookup(doc, "components", "schemas", name)
	if !ok {
		t.Fatalf("components.schemas in api/openapi/openapi.yaml has no %s", name)
	}
	m, ok := mapping(v)
	if !ok {
		t.Fatalf("components.schemas.%s is not a mapping", name)
	}
	return m
}

// shape is a component's properties and the names it requires, with those of
// everything in its allOf, so a spread and an allOf read alike.
func shape(t *testing.T, doc map[string]any, name string) (map[string]any, []string) {
	t.Helper()
	props := map[string]any{}
	var required []string
	var gather func(s map[string]any, seen map[string]bool)
	gather = func(s map[string]any, seen map[string]bool) {
		if own, ok := mapping(s["properties"]); ok {
			maps.Copy(props, own)
		}
		if list, ok := stringList(s["required"]); ok {
			for _, r := range list {
				if !slices.Contains(required, r) {
					required = append(required, r)
				}
			}
		} else if s["required"] != nil {
			t.Errorf("a required list in %s is %s, want a list of names", name, describe(s["required"]))
		}
		all, _ := s["allOf"].([]any)
		for _, part := range all {
			m, ok := mapping(part)
			if !ok {
				continue
			}
			if ref, isRef := m["$ref"].(string); isRef {
				target, local := strings.CutPrefix(ref, schemaPrefix)
				if !local || seen[target] {
					continue
				}
				seen[target] = true
				gather(component(t, doc, target), seen)
				continue
			}
			gather(m, seen)
		}
	}
	gather(component(t, doc, name), map[string]bool{name: true})
	return props, required
}

// wantPage wants components.schemas[page] to be a page of item: its items an
// array of item.
func wantPage(t *testing.T, doc map[string]any, page, item string) {
	t.Helper()
	props, _ := shape(t, doc, page)
	if items, ok := arrayItems(props["items"]); !ok || !isSchema(items, item) {
		t.Errorf("%s's items is %s, want an array of %s%s", page, describe(props["items"]), schemaPrefix, item)
	}
}

// isInt32 reports whether s is an int32 integer.
func isInt32(s any) bool {
	m, ok := mapping(s)
	return ok && m["type"] == "integer" && m["format"] == "int32"
}

// isDateTime reports whether s is a date-time string.
func isDateTime(s any) bool {
	m, ok := mapping(s)
	return ok && m["type"] == "string" && m["format"] == "date-time"
}

// isString reports whether s is a string.
func isString(s any) bool {
	m, ok := mapping(s)
	return ok && m["type"] == "string"
}

// arrayItems is the items of an array schema.
func arrayItems(s any) (any, bool) {
	m, ok := mapping(s)
	if !ok || m["type"] != "array" {
		return nil, false
	}
	items, ok := m["items"]
	return items, ok
}

// wantEnum wants components.schemas[name] to be a string enum of exactly values.
func wantEnum(t *testing.T, doc map[string]any, name string, values []string) {
	t.Helper()
	s := component(t, doc, name)
	if s["type"] != "string" {
		t.Errorf("%s is type %v, want a string enum", name, s["type"])
	}
	got, ok := stringList(s["enum"])
	if !ok {
		t.Errorf("%s's enum is %s, want a list of values", name, describe(s["enum"]))
		return
	}
	wantSet(t, name+"'s values", got, values)
}
