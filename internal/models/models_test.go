package models_test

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

// base is a valid file with one model. Each case changes one line of it.
const base = `schema_version: 1
models:
  - key: gpt-4o-canada-east
    display_name: GPT-4o (Canada East)
    family: gpt-4o
    provider: azure-openai
    version: "2024-11-20"
    deployment_kind: standard
    region: canadaeast
    residency: CA
    status: approved
    allowed_data_classes: [public, pii]
    conditions: { residency: CA, deployment_kinds: [standard] }
`

// second is another model, for the cases about two entries.
const second = `  - key: gpt-4o-canada-central
    display_name: GPT-4o (Canada Central)
    family: gpt-4o
    provider: azure-openai
    version: "2024-11-20"
    deployment_kind: standard
    region: canadacentral
    residency: CA
    status: approved
    allowed_data_classes: [public]
`

func replace(old, new string) string {
	if !strings.Contains(base, old) {
		panic("base has no " + old)
	}
	return strings.Replace(base, old, new, 1)
}

// Schema says whether ModelList.json refuses the file too. Uniqueness across
// entries, floating or padded versions, conditions and an unquoted date are Go's alone,
// so the schema accepts those files, and the test checks that both ways.
type schemaVerdict int

const (
	schemaRefuses schemaVerdict = iota
	schemaAccepts
	schemaNotAsked // the schema can't see it, such as the file's size
)

var refusals = []struct {
	name   string
	file   string
	want   []string
	schema schemaVerdict
}{
	{"empty file", "", []string{"empty"}, schemaNotAsked},
	{"second document", base + "---\n" + base, []string{"more than one"}, schemaNotAsked},
	{"unknown field on a model", replace("    region:", "    notes: x\n    region:"), []string{"notes"}, schemaRefuses},
	{"unknown field at the top level", "notes: x\n" + base, []string{"notes"}, schemaRefuses},
	{"unknown field in conditions", replace("deployment_kinds:", "notes: x, deployment_kinds:"), []string{"notes"}, schemaRefuses},
	{"schema_version 2", replace("schema_version: 1", "schema_version: 2"), []string{"schema_version"}, schemaRefuses},
	{"fractional schema_version", replace("schema_version: 1", "schema_version: 1.5"), []string{"schema_version"}, schemaRefuses},
	{"no schema_version", replace("schema_version: 1\n", ""), []string{"schema_version"}, schemaRefuses},
	{"no models", "schema_version: 1\n", []string{"models"}, schemaRefuses},
	{"missing field", replace("    family: gpt-4o\n", ""), []string{"gpt-4o-canada-east", "family"}, schemaRefuses},
	{"key not a string", replace("key: gpt-4o-canada-east", "key: 123"), []string{"string"}, schemaRefuses},
	{"unquoted date", replace(`version: "2024-11-20"`, "version: 2024-11-20"), []string{"quote it"}, schemaAccepts},
	{"key with capitals", replace("key: gpt-4o-canada-east", "key: GPT-4o"), []string{"key"}, schemaRefuses},
	{"empty version", replace(`version: "2024-11-20"`, `version: ""`), []string{"gpt-4o-canada-east", "version"}, schemaRefuses},
	{"residency not a code", replace("residency: CA\n    status", "residency: Canada\n    status"), []string{"gpt-4o-canada-east", "residency"}, schemaRefuses},
	{"unknown status", replace("status: approved", "status: pending"), []string{"gpt-4o-canada-east", "status"}, schemaRefuses},
	{"no data classes", replace("[public, pii]", "[]"), []string{"gpt-4o-canada-east", "allowed_data_classes"}, schemaRefuses},
	{"unknown data class", replace("[public, pii]", "[public, secret]"), []string{"gpt-4o-canada-east", "secret"}, schemaRefuses},
	{"repeated data class", replace("[public, pii]", "[pii, pii]"), []string{"gpt-4o-canada-east", "pii"}, schemaRefuses},
	{"conditions residency not a code", replace("{ residency: CA,", "{ residency: ca,"), []string{"conditions.residency"}, schemaRefuses},
	{"empty deployment_kinds", replace("deployment_kinds: [standard]", "deployment_kinds: []"), []string{"conditions.deployment_kinds"}, schemaRefuses},
	{"null conditions", replace("{ residency: CA, deployment_kinds: [standard] }", "~"), []string{"models[0].conditions", "null"}, schemaRefuses},
	{"null deployment_kinds", replace("deployment_kinds: [standard]", "deployment_kinds: ~"), []string{"models[0].conditions.deployment_kinds", "null"}, schemaRefuses},
	{"null data class", replace("[public, pii]", "[public, ~]"), []string{"models[0].allowed_data_classes[1]", "null"}, schemaRefuses},
	{"latest", replace(`"2024-11-20"`, "latest"), []string{"gpt-4o-canada-east", "version"}, schemaAccepts},
	{"Latest", replace(`"2024-11-20"`, "Latest"), []string{"gpt-4o-canada-east", "version"}, schemaAccepts},
	{"star", replace(`"2024-11-20"`, `"*"`), []string{"gpt-4o-canada-east", "version"}, schemaAccepts},
	{"ends in -latest", replace(`"2024-11-20"`, "2024-latest"), []string{"gpt-4o-canada-east", "version"}, schemaAccepts},
	{"latest padded after", replace(`"2024-11-20"`, `"latest "`), []string{"gpt-4o-canada-east", "version"}, schemaAccepts},
	{"latest padded before", replace(`"2024-11-20"`, `" latest"`), []string{"gpt-4o-canada-east", "version"}, schemaAccepts},
	{"padded version twins a deployment", base + strings.NewReplacer("gpt-4o-canada-central", "gpt-4o-canada-east-2",
		"region: canadacentral", "region: canadaeast", `version: "2024-11-20"`, `version: "2024-11-20 "`).Replace(second),
		[]string{"gpt-4o-canada-east-2", "version"}, schemaAccepts},
	{"repeated key", base + strings.Replace(second, "gpt-4o-canada-central", "gpt-4o-canada-east", 1), []string{"gpt-4o-canada-east", "repeats"}, schemaAccepts},
	{"repeated deployment", base + strings.Replace(second, "region: canadacentral", "region: canadaeast", 1), []string{"gpt-4o-canada-east", "gpt-4o-canada-central"}, schemaAccepts},
	{"residency breaks conditions", replace("residency: CA\n    status", "residency: US\n    status"), []string{"gpt-4o-canada-east", "residency"}, schemaAccepts},
	{"deployment kind breaks conditions", replace("deployment_kind: standard", "deployment_kind: global"), []string{"gpt-4o-canada-east", "deployment_kind"}, schemaAccepts},
}

func TestParseRefuses(t *testing.T) {
	schema := modelListSchema(t)
	for _, tc := range refusals {
		t.Run(tc.name, func(t *testing.T) {
			list, err := models.Parse([]byte(tc.file))
			if err == nil {
				t.Fatalf("Parse loaded the file, want an error")
			}
			if len(list.Models) != 0 {
				t.Errorf("Parse returned %d models with its error, want none", len(list.Models))
			}
			for _, w := range tc.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("the error doesn't name %q: %v", w, err)
				}
			}

			if tc.schema == schemaNotAsked {
				return
			}
			schemaErr := schema.Validate(instance(t, tc.file))
			switch {
			case tc.schema == schemaRefuses && schemaErr == nil:
				t.Errorf("ModelList.json accepts the file Parse refuses")
			case tc.schema == schemaAccepts && schemaErr != nil:
				t.Errorf("ModelList.json refuses a file only Parse should: %v", schemaErr)
			}
		})
	}
}

func TestParseLoads(t *testing.T) {
	// A model that isn't approved carries no approval to lie about, so its
	// conditions aren't checked against its deployment.
	notApproved := func(status string) string {
		file := replace("residency: CA\n    status", "residency: US\n    status")
		return strings.Replace(file, "status: approved", "status: "+status, 1)
	}
	for _, tc := range []struct{ name, file string }{
		{"deprecated breaks its conditions", notApproved("deprecated")},
		{"retired breaks its conditions", notApproved("retired")},
		{"no conditions", replace("    conditions: { residency: CA, deployment_kinds: [standard] }\n", "")},
		{"dotted key", replace("key: gpt-4o-canada-east", "key: gpt-4.1-mini-canada-east")},
		{"two deployments", base + second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := models.Parse([]byte(tc.file)); err != nil {
				t.Fatalf("Parse refused the file: %v", err)
			}
		})
	}
}

// TestDataClasses keeps Parse's data classes in step with vocab.data_class,
// both ways.
func TestDataClasses(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "api", "jsonschema", "DataClass.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema struct{ Enum []string }
	if err := json.Unmarshal(b, &schema); err != nil {
		t.Fatal(err)
	}
	if len(schema.Enum) == 0 {
		t.Fatal("DataClass.json has no enum")
	}
	var parsed []string
	for _, c := range models.DataClasses {
		parsed = append(parsed, string(c))
	}
	slices.Sort(parsed)
	slices.Sort(schema.Enum)
	if !slices.Equal(parsed, schema.Enum) {
		t.Errorf("Parse has data classes %v, DataClass.json has %v", parsed, schema.Enum)
	}
	for _, c := range schema.Enum {
		if _, err := models.Parse([]byte(replace("[public, pii]", "["+c+"]"))); err != nil {
			t.Errorf("Parse refused data class %s: %v", c, err)
		}
	}
}

func TestParseSize(t *testing.T) {
	pad := func(size int) []byte {
		b := []byte(base + "#")
		b = append(b, bytes.Repeat([]byte("x"), size-len(b)-1)...)
		return append(b, '\n')
	}
	if _, err := models.Parse(pad(1 << 20)); err != nil {
		t.Errorf("Parse refused a file of exactly 1 MiB: %v", err)
	}
	if _, err := models.Parse(pad(1<<20 + 1)); err == nil || !strings.Contains(err.Error(), "1 MiB") {
		t.Errorf("Parse of 1 MiB and one byte returned %v, want an error naming 1 MiB", err)
	}
}

func TestNorthwindFile(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "demo", "northwind", "resources", "models.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	list, err := models.Parse(b)
	if err != nil {
		t.Fatalf("Parse refused the Northwind file: %v", err)
	}
	if len(list.Models) != 3 {
		t.Errorf("the Northwind file has %d models, want 3", len(list.Models))
	}
	if err := modelListSchema(t).Validate(instance(t, string(b))); err != nil {
		t.Errorf("the Northwind file is invalid against ModelList.json: %v", err)
	}
}

func modelListSchema(t *testing.T) *jsonschema.Schema {
	t.Helper()
	schema, err := jsonschema.NewCompiler().Compile(filepath.Join("..", "..", "api", "jsonschema", "ModelList.json"))
	if err != nil {
		t.Fatalf("compile ModelList.json: %v", err)
	}
	return schema
}

// instance is a YAML file as the schema validator takes it.
func instance(t *testing.T, file string) any {
	t.Helper()
	var v any
	if err := yaml.Unmarshal([]byte(file), &v); err != nil {
		t.Fatalf("the file is not YAML: %v", err)
	}
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("the file has no JSON form: %v", err)
	}
	out, err := jsonschema.UnmarshalJSON(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return out
}
