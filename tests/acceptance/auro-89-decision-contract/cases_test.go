//go:build acceptance

package decisioncontract

import (
	"bytes"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// Requirement: The case file has one published shape.
func TestTheCaseFileHasOnePublishedShape(t *testing.T) {
	t.Run("the schemas", func(t *testing.T) {
		file := jsonSchema(t, "PolicyCaseFile.json")
		if got := requiredOf(t, "PolicyCaseFile.json", file); !slices.Equal(got, []string{"cases", "schema_version"}) {
			t.Errorf("PolicyCaseFile requires %q, want exactly schema_version and cases", got)
		}
		props, ok := file["properties"].(map[string]any)
		if !ok {
			t.Fatal("PolicyCaseFile.json has no properties")
		}
		version, ok := props["schema_version"].(map[string]any)
		if !ok {
			t.Fatal("PolicyCaseFile.json has no schema_version property")
		}
		if c, ok := version["const"].(float64); !ok || c != 1 {
			t.Errorf("PolicyCaseFile's schema_version has const %v, want 1", version["const"])
		}
		wantSealed(t, "PolicyCaseFile.json", file)

		policyCase := jsonSchema(t, "PolicyCase.json")
		caseProps, ok := policyCase["properties"].(map[string]any)
		if !ok {
			t.Fatal("PolicyCase.json has no properties")
		}
		wantProps := []string{
			"name", "entry_point", "principal", "on_behalf_of", "action", "resource", "purpose",
			"data_classes", "approved", "expect", "rule", "reason_code", "routed_to", "tags", "known_failure",
		}
		if got := slices.Sorted(maps.Keys(caseProps)); !slices.Equal(got, sorted(wantProps)) {
			t.Errorf("PolicyCase's properties are %q, want exactly %q", got, sorted(wantProps))
		}
		wantRequired := sorted([]string{"name", "principal", "action", "resource", "expect"})
		if got := requiredOf(t, "PolicyCase.json", policyCase); !slices.Equal(got, wantRequired) {
			t.Errorf("PolicyCase requires %q, want exactly %q", got, wantRequired)
		}
		wantSealed(t, "PolicyCase.json", policyCase)
	})

	t.Run("they stay out of the API", func(t *testing.T) {
		openapi := string(readFile(t, "api/openapi/openapi.yaml"))
		for _, name := range []string{"PolicyCaseFile", "PolicyCase"} {
			if strings.Contains(openapi, name) {
				t.Errorf("api/openapi/openapi.yaml names %s, want the case file kept out of the API", name)
			}
		}
	})
}

// requiredOf is a schema's required list, sorted. A schema with none requires
// nothing.
func requiredOf(t *testing.T, file string, schema map[string]any) []string {
	t.Helper()
	raw, present := schema["required"]
	if !present {
		return nil
	}
	list, ok := stringList(raw)
	if !ok {
		t.Fatalf("%s's required is %v, want a list of strings", file, raw)
	}
	return sorted(list)
}

// wantSealed wants unevaluatedProperties: {"not": {}}, which refuses any
// property the schema doesn't name.
func wantSealed(t *testing.T, file string, schema map[string]any) {
	t.Helper()
	sealed, ok := schema["unevaluatedProperties"].(map[string]any)
	if !ok || len(sealed) != 1 {
		t.Errorf(`%s's unevaluatedProperties is %v, want {"not": {}}`, file, schema["unevaluatedProperties"])
		return
	}
	if not, ok := sealed["not"].(map[string]any); !ok || len(not) != 0 {
		t.Errorf(`%s's unevaluatedProperties is %v, want {"not": {}}`, file, sealed)
	}
}

// caseFile is demo/northwind/cases.yaml as design.md's TypeSpec shapes it.
type caseFile struct {
	SchemaVersion int          `yaml:"schema_version"`
	Cases         []policyCase `yaml:"cases"`
}

type policyCase struct {
	Name         string   `yaml:"name"`
	EntryPoint   string   `yaml:"entry_point"`
	Principal    string   `yaml:"principal"`
	OnBehalfOf   string   `yaml:"on_behalf_of"`
	Action       string   `yaml:"action"`
	Resource     string   `yaml:"resource"`
	Purpose      string   `yaml:"purpose"`
	DataClasses  []string `yaml:"data_classes"`
	Approved     *bool    `yaml:"approved"`
	Expect       string   `yaml:"expect"`
	Rule         string   `yaml:"rule"`
	ReasonCode   string   `yaml:"reason_code"`
	RoutedTo     string   `yaml:"routed_to"`
	Tags         []string `yaml:"tags"`
	KnownFailure string   `yaml:"known_failure"`
}

// gateway reports whether c runs through the gateway, which an absent
// entry_point means.
func (c policyCase) gateway() bool {
	return c.EntryPoint == "" || c.EntryPoint == "gateway"
}

// seedKeys are the keys of demo/northwind/seed.sql that design.md's test
// strategy lists, copied as it asks.
var seedKeys = []string{
	"person:maya.chen",
	"person:jordan.blake",
	"person:priya.nair",
	"agent:intake-agent",
	"vendor_agent:applicant-helper",
	"vendor_agent:m365-copilot",
	"model:model-x",
	"model:model-y",
	"data_source:applicant-files",
	"system:case-system",
}

// northwindCases is demo/northwind/cases.yaml, decoded with unknown fields
// refused.
func northwindCases(t *testing.T) caseFile {
	t.Helper()
	dec := yaml.NewDecoder(bytes.NewReader(readFile(t, "demo/northwind/cases.yaml")))
	dec.KnownFields(true)
	var f caseFile
	if err := dec.Decode(&f); err != nil {
		t.Fatalf("demo/northwind/cases.yaml doesn't decode as a case file: %v", err)
	}
	return f
}

// Requirement: Northwind's demo cases match the demo registry.
func TestNorthwindsDemoCasesMatchTheDemoRegistry(t *testing.T) {
	t.Run("the file decodes", func(t *testing.T) {
		f := northwindCases(t)
		if f.SchemaVersion != 1 {
			t.Errorf("schema_version is %d, want 1", f.SchemaVersion)
		}
		if len(f.Cases) < 8 {
			t.Errorf("the file has %d cases, want at least 8", len(f.Cases))
		}

		entryPoints := enumValues(t, "EntryPoint.json")
		actions := enumValues(t, "Action.json")
		dataClasses := enumValues(t, "DataClass.json")
		results := enumValues(t, "Result.json")

		seen := map[string]bool{}
		for i, c := range f.Cases {
			label := c.Name
			if label == "" {
				label = fmt.Sprintf("case %d", i+1)
				t.Errorf("%s has no name", label)
			}
			if seen[c.Name] {
				t.Errorf("the name %q is used twice, want names unique", c.Name)
			}
			seen[c.Name] = true

			if c.EntryPoint != "" && !slices.Contains(entryPoints, c.EntryPoint) {
				t.Errorf("%q has entry_point %q, want one of %q", label, c.EntryPoint, entryPoints)
			}
			if !slices.Contains(actions, c.Action) {
				t.Errorf("%q has action %q, want one of %q", label, c.Action, actions)
			}
			for _, dc := range c.DataClasses {
				if !slices.Contains(dataClasses, dc) {
					t.Errorf("%q has the data class %q, want one of %q", label, dc, dataClasses)
				}
			}
			if !slices.Contains(results, c.Expect) {
				t.Errorf("%q expects %q, want one of %q", label, c.Expect, results)
			}
		}
	})

	t.Run("every name is the seed's", func(t *testing.T) {
		f := northwindCases(t)
		checked := 0
		for _, c := range f.Cases {
			if c.ReasonCode == "unknown_principal" || c.ReasonCode == "unknown_resource" {
				continue
			}
			checked++
			for _, field := range []struct{ name, value string }{
				{"principal", c.Principal},
				{"on_behalf_of", c.OnBehalfOf},
				{"resource", c.Resource},
				{"routed_to", c.RoutedTo},
			} {
				if field.value == "" && (field.name == "on_behalf_of" || field.name == "routed_to") {
					continue
				}
				if !slices.Contains(seedKeys, field.value) {
					t.Errorf("%q's %s is %q, want one of the seed's keys %q", c.Name, field.name, field.value, seedKeys)
				}
			}
		}
		if checked == 0 {
			t.Fatal("every case is about an unknown name, so this scenario checked nothing")
		}
	})

	t.Run("every scene is covered", func(t *testing.T) {
		f := northwindCases(t)
		scenes := []struct {
			want  string
			found func(policyCase) bool
		}{
			{"a gateway allow with routed_to: model:model-y", func(c policyCase) bool {
				return c.gateway() && c.Expect == "allow" && c.RoutedTo == "model:model-y"
			}},
			{"a gateway pending", func(c policyCase) bool {
				return c.gateway() && c.Expect == "pending"
			}},
			{"a hook deny", func(c policyCase) bool {
				return c.EntryPoint == "hook" && c.Expect == "deny"
			}},
			{"a connect deny", func(c policyCase) bool {
				return c.EntryPoint == "connect" && c.Expect == "deny"
			}},
			{"a deny with reason_code: unknown_principal", func(c policyCase) bool {
				return c.Expect == "deny" && c.ReasonCode == "unknown_principal"
			}},
			{"a deny with reason_code: unknown_resource", func(c policyCase) bool {
				return c.Expect == "deny" && c.ReasonCode == "unknown_resource"
			}},
		}
		for _, scene := range scenes {
			if !slices.ContainsFunc(f.Cases, scene.found) {
				t.Errorf("no case is %s", scene.want)
			}
		}
	})
}
