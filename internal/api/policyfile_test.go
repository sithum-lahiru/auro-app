package api

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"
)

// starter is the privacy-act-starter policy file from AURO-74's design.md.
const starter = `schema_version: 1
key: privacy-act-starter
name: Privacy Act starter
version: 0.1.0
maps_to: [Privacy Act]
scope:
  principal_type: [agent, vendor_agent]
rules:
  - vendor-agents-act-for-a-person
  - no-pii-export-by-vendor-agents
  - no-pii-reads-by-vendor-agents
  - reads-only-for-a-held-purpose
  - case-writes-need-approval
  - case-updates-need-approval
`

func TestPolicyFileAcceptsTheStarter(t *testing.T) {
	if err := policyFileSchema(t).Validate(policyFileInstance(t, starter)); err != nil {
		t.Errorf("the starter is invalid against PolicyFile.json: %v", err)
	}
}

func TestPolicyFileAcceptsACopyWithEveryScopeKind(t *testing.T) {
	file := `schema_version: 1
key: northwind-privacy-act
name: Northwind Privacy Act
version: 1.2.0
base_version: 0.1.0
scope:
  principal_type: [agent]
  principal: [agent:intake-agent]
  group: [case-workers]
  resource: [system:case-system]
  data_class: [pii]
rules: [case-writes-need-approval]
`
	if err := policyFileSchema(t).Validate(policyFileInstance(t, file)); err != nil {
		t.Errorf("a copy with every scope kind is invalid against PolicyFile.json: %v", err)
	}
}

func TestPolicyFileRefuses(t *testing.T) {
	tests := []struct{ name, old, new string }{
		{"an unknown field", "name: Privacy Act starter\n", "name: Privacy Act starter\nowner: someone\n"},
		{"an unknown scope kind", "  principal_type: [agent, vendor_agent]\n", "  principal_type: [agent, vendor_agent]\n  team: [intake]\n"},
		{"an unknown principal_type", "[agent, vendor_agent]", "[agent, robot]"},
		{"an unknown data_class", "  principal_type: [agent, vendor_agent]\n", "  data_class: [pi]\n"},
		{"an empty scope kind", "[agent, vendor_agent]", "[]"},
		{"an empty scope", "scope:\n  principal_type: [agent, vendor_agent]\n", "scope: {}\n"},
		{"a version that isn't semver", "version: 0.1.0", "version: one"},
		{"a version with a leading zero", "version: 0.1.0", "version: 0.01.0"},
		{"a base_version that isn't semver", "version: 0.1.0\n", "version: 0.1.0\nbase_version: 1.0\n"},
		{"a rule listed twice", "  - case-updates-need-approval\n", "  - case-updates-need-approval\n  - case-writes-need-approval\n"},
		{"no rules", "rules:\n" + starter[strings.Index(starter, "  - vendor"):], "rules: []\n"},
		{"a key with a capital", "key: privacy-act-starter", "key: Privacy-act-starter"},
		{"a principal that isn't type:key", "  principal_type: [agent, vendor_agent]\n", "  principal: [intake-agent]\n"},
		{"a resource of an unknown type", "  principal_type: [agent, vendor_agent]\n", "  resource: [bucket:case-files]\n"},
		{"schema_version 2", "schema_version: 1", "schema_version: 2"},
		{"no version", "version: 0.1.0\n", ""},
	}
	schema := policyFileSchema(t)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !strings.Contains(starter, tt.old) {
				t.Fatalf("the starter holds no %q", tt.old)
			}
			file := strings.Replace(starter, tt.old, tt.new, 1)
			if err := schema.Validate(policyFileInstance(t, file)); err == nil {
				t.Errorf("PolicyFile.json accepts %s", tt.name)
			}
		})
	}
}

// northwindDefaults is the demo client's defaults.yaml from AURO-74's design.md.
const northwindDefaults = `schema_version: 1
defaults:
  privacy-act-starter: 0.1.0
  approved-models: 0.1.0
`

func TestDefaultsFileAcceptsNorthwinds(t *testing.T) {
	schema := fileSchema(t, "DefaultsFile.json")
	for _, file := range []string{northwindDefaults, "schema_version: 1\ndefaults: {}\n"} {
		if err := schema.Validate(policyFileInstance(t, file)); err != nil {
			t.Errorf("DefaultsFile.json refuses %q: %v", file, err)
		}
	}
}

func TestDefaultsFileRefuses(t *testing.T) {
	tests := []struct{ name, old, new string }{
		{"an unknown field", "defaults:\n", "applies: []\ndefaults:\n"},
		{"a version that isn't semver", "approved-models: 0.1.0", "approved-models: latest"},
		{"a version YAML reads as a number", "approved-models: 0.1.0", "approved-models: 1.0"},
		{"a list, not a map", "defaults:\n  privacy-act-starter: 0.1.0\n  approved-models: 0.1.0\n", "defaults: [privacy-act-starter]\n"},
		{"no defaults", "defaults:\n  privacy-act-starter: 0.1.0\n  approved-models: 0.1.0\n", ""},
		{"schema_version 2", "schema_version: 1", "schema_version: 2"},
	}
	schema := fileSchema(t, "DefaultsFile.json")
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !strings.Contains(northwindDefaults, tt.old) {
				t.Fatalf("the file holds no %q", tt.old)
			}
			file := strings.Replace(northwindDefaults, tt.old, tt.new, 1)
			if err := schema.Validate(policyFileInstance(t, file)); err == nil {
				t.Errorf("DefaultsFile.json accepts %s", tt.name)
			}
		})
	}
}

func policyFileSchema(t *testing.T) *jsonschema.Schema {
	t.Helper()
	return fileSchema(t, "PolicyFile.json")
}

func fileSchema(t *testing.T, name string) *jsonschema.Schema {
	t.Helper()
	schema, err := jsonschema.NewCompiler().Compile(filepath.Join("..", "..", "api", "jsonschema", name))
	if err != nil {
		t.Fatalf("compile %s: %v", name, err)
	}
	return schema
}

// policyFileInstance is a YAML file as the schema validator takes it.
func policyFileInstance(t *testing.T, file string) any {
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
