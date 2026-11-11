//go:build acceptance

// Package approvedmodels holds the locked acceptance tests of AURO-73, written
// from the plan before any code exists (ADR-007, ADR-008). design.md's test
// strategy fixes how they reach the system. The package has no transport, so
// they call only models.Parse, with the signature and types design.md gives, on
// the Northwind file and on a fixture of their own. The schema scenarios
// validate against the committed api/jsonschema/ModelList.json with
// santhosh-tekuri/jsonschema/v6. None needs a database, Docker or a built binary.
//
// Each Test is one requirement of specs/model-approval/spec.md, and each subtest
// is one of its scenarios, by name. "The generated schema is current" is not
// here: design.md leaves it to CI's check-generated job.
package approvedmodels

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"

	"github.com/Type-B-Digital/auro/internal/models"
)

// mib is the largest file Parse loads.
const mib = 1 << 20

// northwindFixture is the test author's models.yaml for Northwind Housing Agency,
// after the file design.md sketches: the two ADR-020 models for personal
// information, Standard in Canada East, and one model for non-personal data
// only. Each scenario changes one thing in it. The file in demo/ is the
// implementer's, and only the scenarios that name it read it.
const northwindFixture = `# Northwind Housing Agency's approved models (fictional).
schema_version: 1
models:
  - key: gpt-4.1-mini-canada-east
    display_name: GPT-4.1 mini (Canada East)
    family: gpt-4.1-mini
    provider: azure-openai
    version: "2025-04-14"
    deployment_kind: standard
    region: canadaeast
    residency: CA
    status: approved
    allowed_data_classes: [public, internal, pii]
    conditions: { residency: CA, deployment_kinds: [standard] }
  - key: gpt-4o-canada-east
    display_name: GPT-4o (Canada East)
    family: gpt-4o
    provider: azure-openai
    version: "2024-11-20"
    deployment_kind: standard
    region: canadaeast
    residency: CA
    status: approved
    allowed_data_classes: [public, internal, pii]
    conditions: { residency: CA, deployment_kinds: [standard] }
  - key: claude-sonnet-us
    display_name: Claude Sonnet (US)
    family: claude-sonnet-4.5
    provider: anthropic
    version: "2025-09-29"
    deployment_kind: standard
    region: us
    residency: US
    status: approved
    allowed_data_classes: [public, internal]
`

// The keys the fixture and the Northwind file share.
const (
	miniKey   = "gpt-4.1-mini-canada-east"
	gpt4oKey  = "gpt-4o-canada-east"
	claudeKey = "claude-sonnet-us"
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

// northwindPath is where design.md puts the demo client's file.
const northwindPath = "demo/northwind/resources/models.yaml"

// northwindFile is the committed demo/northwind/resources/models.yaml.
func northwindFile(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root(t), filepath.FromSlash(northwindPath)))
	if err != nil {
		t.Fatalf("read %s: %v", northwindPath, err)
	}
	return b
}

// decode reads b as a YAML mapping, for a scenario to change. Mappings decode as
// map[string]any and sequences as []any.
func decode(t *testing.T, what string, b []byte) map[string]any {
	t.Helper()
	var f map[string]any
	if err := yaml.Unmarshal(b, &f); err != nil {
		t.Fatalf("%s is not YAML: %v", what, err)
	}
	if f == nil {
		t.Fatalf("%s is empty", what)
	}
	return f
}

// fixture is a fresh, decoded copy of northwindFixture.
func fixture(t *testing.T) map[string]any {
	t.Helper()
	return decode(t, "the fixture", []byte(northwindFixture))
}

// encode writes f out as YAML. The encoder quotes any string that would read
// back as another type, or as YAML syntax, such as "*" or "2024-11-20".
func encode(t *testing.T, f map[string]any) []byte {
	t.Helper()
	b, err := yaml.Marshal(f)
	if err != nil {
		t.Fatalf("encode the file as YAML: %v", err)
	}
	return b
}

// entry is the model under key in f, failing the test if there is none.
func entry(t *testing.T, f map[string]any, key string) map[string]any {
	t.Helper()
	list, ok := f["models"].([]any)
	if !ok {
		t.Fatalf("the file's models is %T, want a list", f["models"])
	}
	for _, item := range list {
		if m, ok := item.(map[string]any); ok && m["key"] == key {
			return m
		}
	}
	t.Fatalf("the file has no model %s", key)
	return nil
}

// conditionsOf is m's conditions mapping, failing the test if it has none.
func conditionsOf(t *testing.T, m map[string]any) map[string]any {
	t.Helper()
	c, ok := m["conditions"].(map[string]any)
	if !ok {
		t.Fatalf("the model %v has no conditions mapping", m["key"])
	}
	return c
}

// copyOf is a deep copy of m.
func copyOf(t *testing.T, m map[string]any) map[string]any {
	t.Helper()
	return decode(t, "the copied model", encode(t, m))
}

// appendEntry adds m to the end of f's models.
func appendEntry(t *testing.T, f, m map[string]any) {
	t.Helper()
	list, ok := f["models"].([]any)
	if !ok {
		t.Fatalf("the file's models is %T, want a list", f["models"])
	}
	f["models"] = append(list, m)
}

// unknownFields adds a field notes in each of the three shapes design.md seals:
// a model, as the scenarios say, and the file and conditions, which the
// requirement's "unknown fields" and design.md's "has an unknown field" also
// cover. Each works on the fixture and on the Northwind file, where
// gpt-4.1-mini-canada-east has conditions.
var unknownFields = []struct {
	name string
	add  func(t *testing.T, f map[string]any)
}{
	{"on a model", func(t *testing.T, f map[string]any) {
		entry(t, f, miniKey)["notes"] = "Northwind review pending"
	}},
	{"at the top level", func(t *testing.T, f map[string]any) {
		f["notes"] = "Northwind review pending"
	}},
	{"in conditions", func(t *testing.T, f map[string]any) {
		conditionsOf(t, entry(t, f, miniKey))["notes"] = "Northwind review pending"
	}},
}

// modelListSchema compiles the committed api/jsonschema/ModelList.json. Its $refs
// name sibling files, such as ApprovedModel.json and DataClass.json, which the
// compiler loads from the same folder.
func modelListSchema(t *testing.T) *jsonschema.Schema {
	t.Helper()
	path := filepath.Join(root(t), "api", "jsonschema", "ModelList.json")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("api/jsonschema/ModelList.json: %v", err)
	}
	schema, err := jsonschema.NewCompiler().Compile(path)
	if err != nil {
		t.Fatalf("compile api/jsonschema/ModelList.json: %v", err)
	}
	return schema
}

// instance is a decoded file as the validator takes it: JSON values, with
// numbers as json.Number.
func instance(t *testing.T, f map[string]any) any {
	t.Helper()
	b, err := json.Marshal(f)
	if err != nil {
		t.Fatalf("the file has no JSON form: %v", err)
	}
	v, err := jsonschema.UnmarshalJSON(bytes.NewReader(b))
	if err != nil {
		t.Fatalf("read the file's JSON form back: %v", err)
	}
	return v
}

// loads parses b and wants no error.
func loads(t *testing.T, what string, b []byte) models.List {
	t.Helper()
	list, err := models.Parse(b)
	if err != nil {
		t.Fatalf("Parse refused %s: %v", what, err)
	}
	return list
}

// wantModels wants list to hold n models.
func wantModels(t *testing.T, what string, list models.List, n int) {
	t.Helper()
	if len(list.Models) != n {
		t.Fatalf("Parse returned %d models from %s, want %d: %q", len(list.Models), what, n, keysOf(list))
	}
}

// refused parses b and wants an error and no models, as "A bad list fails to
// load as a whole" says of every refusal. It returns the error's text.
func refused(t *testing.T, what string, b []byte) string {
	t.Helper()
	list, err := models.Parse(b)
	if len(list.Models) != 0 {
		t.Errorf("Parse returned %d models from %s, want none: a bad list fails as a whole", len(list.Models), what)
	}
	if err == nil {
		t.Fatalf("Parse loaded %s, want an error", what)
	}
	return err.Error()
}

// refusedAfter checks that the fixture loads as it is, makes one change to a
// fresh copy, and wants Parse to refuse the result. It returns the error's text.
func refusedAfter(t *testing.T, change func(f map[string]any)) string {
	t.Helper()
	wantModels(t, "the unchanged fixture", loads(t, "the unchanged fixture", encode(t, fixture(t))), 3)
	f := fixture(t)
	change(f)
	b := encode(t, f)
	t.Logf("the changed fixture:\n%s", b)
	return refused(t, "the changed fixture", b)
}

// wantNamed wants msg to name each of names.
func wantNamed(t *testing.T, msg string, names ...string) {
	t.Helper()
	for _, name := range names {
		if !strings.Contains(msg, name) {
			t.Errorf("the error doesn't name %q: %s", name, msg)
		}
	}
}

// modelOf is the model under key in list, failing the test if there is none.
func modelOf(t *testing.T, list models.List, key string) models.Model {
	t.Helper()
	for _, m := range list.Models {
		if m.Key == key {
			return m
		}
	}
	t.Fatalf("Parse returned no model %s, only %q", key, keysOf(list))
	return models.Model{}
}

// keysOf is list's keys, sorted.
func keysOf(list models.List) []string {
	keys := make([]string, 0, len(list.Models))
	for _, m := range list.Models {
		keys = append(keys, m.Key)
	}
	slices.Sort(keys)
	return keys
}

// classesOf is m's allowed data classes, sorted.
func classesOf(m models.Model) []string {
	classes := make([]string, 0, len(m.AllowedDataClasses))
	for _, c := range m.AllowedDataClasses {
		classes = append(classes, string(c))
	}
	slices.Sort(classes)
	return classes
}

// padTo is b followed by one YAML comment, so it holds the same models, exactly
// size bytes long.
func padTo(t *testing.T, b []byte, size int) []byte {
	t.Helper()
	out := slices.Clone(b)
	if !bytes.HasSuffix(out, []byte("\n")) {
		out = append(out, '\n')
	}
	need := size - len(out)
	if need < 2 {
		t.Fatalf("the file is %d bytes, too long to pad to %d", len(out), size)
	}
	out = append(out, '#')
	out = append(out, bytes.Repeat([]byte("x"), need-2)...)
	out = append(out, '\n')
	if len(out) != size {
		t.Fatalf("padded the file to %d bytes, want %d", len(out), size)
	}
	return out
}

// saysOverMiB reports whether msg names the 1 MiB limit, however it spells it.
func saysOverMiB(msg string) bool {
	lower := strings.ToLower(msg)
	for _, limit := range []string{"1 mib", "1mib", "1048576", "1,048,576"} {
		if strings.Contains(lower, limit) {
			return true
		}
	}
	return false
}
