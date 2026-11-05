//go:build acceptance

package apiconventions

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// Requirement: Errors are one Problem.
func TestErrorsAreOneProblem(t *testing.T) {
	t.Run("the Problem schema", func(t *testing.T) {
		problem := fieldMap(t, openAPI(t), "components", "schemas", "Problem")
		props := fieldMap(t, problem, "properties")
		if got := sortedKeys(props); !slices.Equal(got, []string{"detail", "status", "title", "type"}) {
			t.Errorf("Problem's properties are %q, want exactly type, status, title and detail", got)
		}
		if got := sortedStrings(t, "Problem's required", field(t, problem, "required")); !slices.Equal(got, []string{"status", "title"}) {
			t.Errorf("Problem requires %q, want exactly status and title", got)
		}

		status := fieldMap(t, props, "status")
		if status["type"] != "integer" || status["format"] != "int32" {
			t.Errorf("Problem's status is type %v with format %v, want an int32 integer", status["type"], status["format"])
		}
		if lo, ok := number(status["minimum"]); !ok || lo != 400 {
			t.Errorf("Problem's status has minimum %v, want 400", status["minimum"])
		}
		if hi, ok := number(status["maximum"]); !ok || hi != 599 {
			t.Errorf("Problem's status has maximum %v, want 599", status["maximum"])
		}
		for _, bound := range []string{"exclusiveMinimum", "exclusiveMaximum"} {
			if v, ok := status[bound]; ok && v != false {
				t.Errorf("Problem's status has %s %v, want 400 to 599 inclusive", bound, v)
			}
		}
		for _, name := range []string{"type", "title", "detail"} {
			if got := fieldMap(t, props, name)["type"]; got != "string" {
				t.Errorf("Problem's %s is type %v, want string", name, got)
			}
		}
	})

	t.Run("the Problem JSON Schema", func(t *testing.T) {
		problem := jsonSchema(t, "Problem.json")
		props := fieldMap(t, problem, "properties")
		if got := sortedKeys(props); !slices.Equal(got, []string{"detail", "status", "title", "type"}) {
			t.Errorf("Problem.json's properties are %q, want exactly type, status, title and detail", got)
		}
		if got := sortedStrings(t, "Problem.json's required", field(t, problem, "required")); !slices.Equal(got, []string{"status", "title"}) {
			t.Errorf("Problem.json requires %q, want exactly status and title", got)
		}
		if got := fieldMap(t, props, "status")["type"]; got != "integer" {
			t.Errorf("Problem.json's status is type %v, want integer", got)
		}
	})

	t.Run("every operation's responses", func(t *testing.T) {
		paths := fieldMap(t, openAPI(t), "paths")
		operations := 0
		for _, path := range sortedKeys(paths) {
			item := fieldMap(t, paths, path)
			for _, method := range operationKeys {
				if _, ok := item[method]; !ok {
					continue
				}
				operations++
				op := strings.ToUpper(method) + " " + path
				responses := fieldMap(t, item, method, "responses")

				successes := 0
				for _, code := range sortedKeys(responses) {
					switch {
					case code == "default":
					case successCode.MatchString(code):
						successes++
					case errorCode.MatchString(code):
						t.Errorf("%s lists %s, want no 4xx or 5xx: the default Problem covers it", op, code)
					default:
						t.Errorf("%s lists the response %q, want only 2xx codes and default", op, code)
					}
				}
				if successes == 0 {
					t.Errorf("%s has no 2xx response", op)
				}

				def, ok := lookup(responses, "default", "content")
				content, isMapping := mapping(def)
				if !ok || !isMapping {
					t.Errorf("%s has no default response with content, want application/problem+json", op)
					continue
				}
				if got := sortedKeys(content); !slices.Equal(got, []string{"application/problem+json"}) {
					t.Errorf("%s's default response is %q, want only application/problem+json", op, got)
				}
				if ref, _ := lookup(content, "application/problem+json", "schema", "$ref"); ref != "#/components/schemas/Problem" {
					t.Errorf("%s's default schema is %v, want #/components/schemas/Problem", op, ref)
				}
			}
		}
		if operations == 0 {
			t.Fatal("the contract has no operations, so this scenario checked nothing")
		}
	})

	t.Run("no wire-only schemas", func(t *testing.T) {
		entries, err := os.ReadDir(filepath.Join(root(t), "api", "jsonschema"))
		if err != nil {
			t.Fatalf("list api/jsonschema/: %v", err)
		}
		for _, entry := range entries {
			name := strings.TrimSuffix(entry.Name(), ".json")
			for _, wire := range []string{"ProblemResponse", "PageParams"} {
				if name == wire || strings.HasSuffix(name, "."+wire) {
					t.Errorf("api/jsonschema/ holds %s, a shape that exists only on the wire", entry.Name())
				}
			}
		}
	})
}

// vocabulary is the nine vocab.* enums of docs/data-model.md, value for value and
// in order, as the api-conventions spec lists them.
var vocabulary = []struct {
	name   string
	values []string
}{
	{"PrincipalType", []string{"person", "app", "agent", "vendor_agent"}},
	{"ResourceType", []string{"model", "data_source", "tool", "system"}},
	{"Action", []string{"invoke", "read", "write", "call", "export"}},
	{"DataClass", []string{"phi", "pii", "pci", "internal", "public"}},
	{"Effect", []string{"allow", "deny", "require_approval", "route", "redact"}},
	{"Result", []string{"allow", "deny", "pending"}},
	{"EntryPoint", []string{"gateway", "hook", "connect"}},
	{"Identification", []string{"signed", "asserted", "observed"}},
	{"ObjectSource", []string{"declared", "observed", "seeded"}},
}

// Requirement: The vocabulary matches the data model.
func TestTheVocabularyMatchesTheDataModel(t *testing.T) {
	t.Run("the enums", func(t *testing.T) {
		schemas := fieldMap(t, openAPI(t), "components", "schemas")
		for _, want := range vocabulary {
			schema, ok := mapping(schemas[want.name])
			if !ok {
				t.Errorf("components.schemas has no %s", want.name)
				continue
			}
			if schema["type"] != "string" {
				t.Errorf("%s is type %v, want a string enum", want.name, schema["type"])
			}
			if got, ok := stringList(schema["enum"]); !ok || !slices.Equal(got, want.values) {
				t.Errorf("%s's values are %v, want exactly %q in this order", want.name, schema["enum"], want.values)
			}
		}
	})

	t.Run("the id scalar", func(t *testing.T) {
		id := fieldMap(t, openAPI(t), "components", "schemas", "uuid")
		if id["type"] != "string" || id["format"] != "uuid" {
			t.Errorf("components.schemas.uuid is type %v with format %v, want a string with format uuid", id["type"], id["format"])
		}
	})
}

// operationKeys are the keys of an OpenAPI path item that hold an operation.
var operationKeys = []string{"get", "put", "post", "delete", "options", "head", "patch", "trace"}

var (
	successCode = regexp.MustCompile(`^2[0-9]{2}$`)
	errorCode   = regexp.MustCompile(`^[45]([0-9]{2}|[Xx]{2})$`)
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

// jsonSchema is one committed file under api/jsonschema/.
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

// field is lookup, failing the test when keys lead nowhere.
func field(t *testing.T, doc any, keys ...string) any {
	t.Helper()
	v, ok := lookup(doc, keys...)
	if !ok {
		t.Fatalf("the document has no %s", strings.Join(keys, " > "))
	}
	return v
}

// fieldMap is field, wanting a mapping.
func fieldMap(t *testing.T, doc any, keys ...string) map[string]any {
	t.Helper()
	m, ok := mapping(field(t, doc, keys...))
	if !ok {
		t.Fatalf("%s is not a mapping", strings.Join(keys, " > "))
	}
	return m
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

// sortedStrings is v as a sorted list of strings, failing the test if it isn't
// a list of strings.
func sortedStrings(t *testing.T, what string, v any) []string {
	t.Helper()
	list, ok := stringList(v)
	if !ok {
		t.Fatalf("%s is %v, want a list of strings", what, v)
	}
	return slices.Sorted(slices.Values(list))
}

func sortedKeys(m map[string]any) []string {
	return slices.Sorted(maps.Keys(m))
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
