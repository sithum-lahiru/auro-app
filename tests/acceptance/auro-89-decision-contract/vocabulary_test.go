//go:build acceptance

package decisioncontract

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// vocabEnums are the eight vocabulary enums of the .proto that have a JSON
// Schema, with the prefix each value carries. Kind has none (design.md's test
// strategy).
var vocabEnums = []struct {
	name   string
	prefix string
}{
	{"EntryPoint", "ENTRY_POINT_"},
	{"Identification", "IDENTIFICATION_"},
	{"PrincipalType", "PRINCIPAL_TYPE_"},
	{"ResourceType", "RESOURCE_TYPE_"},
	{"Action", "ACTION_"},
	{"DataClass", "DATA_CLASS_"},
	{"Result", "RESULT_"},
	{"Effect", "EFFECT_"},
}

// Requirement: The vocabulary is the same everywhere.
func TestTheVocabularyIsTheSameEverywhere(t *testing.T) {
	t.Run("the proto enums", func(t *testing.T) {
		file := authorizerFile(t, descriptorSet(t))
		for _, v := range vocabEnums {
			e := enumByName(file, v.name)
			if e == nil {
				t.Errorf("%s has no enum %s", protoFile, v.name)
				continue
			}
			var got []string
			for _, value := range e.GetValue() {
				name := value.GetName()
				if name == v.prefix+"UNSPECIFIED" {
					continue
				}
				if !strings.HasPrefix(name, v.prefix) {
					t.Errorf("%s's value %s doesn't start with %s", v.name, name, v.prefix)
					continue
				}
				got = append(got, strings.ToLower(strings.TrimPrefix(name, v.prefix)))
			}
			want := enumValues(t, v.name+".json")
			if !slices.Equal(got, want) {
				t.Errorf("%s's values are %q, want api/jsonschema/%s.json's %q", v.name, got, v.name, want)
			}
		}
	})

	t.Run("the Cedar schema's types and actions", func(t *testing.T) {
		schema := cedarSchemaText(t)

		entities := cedarEntities(schema)
		wantEntities := append([]string{"group", "data_class"}, enumValues(t, "PrincipalType.json")...)
		wantEntities = append(wantEntities, enumValues(t, "ResourceType.json")...)
		if got, want := sorted(entities), sorted(wantEntities); !slices.Equal(got, want) {
			t.Errorf("packs/auro.cedarschema declares the entity types %q, want exactly %q", got, want)
		}

		members, ok := cedarDataClassMembers(schema)
		if !ok {
			t.Error(`packs/auro.cedarschema has no "entity data_class enum [...]"`)
		} else if got, want := sorted(members), sorted(enumValues(t, "DataClass.json")); !slices.Equal(got, want) {
			t.Errorf("data_class's members are %q, want exactly api/jsonschema/DataClass.json's %q", got, want)
		}

		if got, want := sorted(cedarActions(schema)), sorted(enumValues(t, "Action.json")); !slices.Equal(got, want) {
			t.Errorf("packs/auro.cedarschema declares the actions %q, want exactly api/jsonschema/Action.json's %q", got, want)
		}
	})
}

// cedarComment is a line comment.
var cedarComment = regexp.MustCompile(`//[^\n]*`)

// cedarEntity is an entity declaration. Its names run from "entity" to the
// first "in", "enum", "{", "=" or ";".
var cedarEntity = regexp.MustCompile(`\bentity\s+([^{};=]*?)\s*(?:\bin\b|\benum\b|[{;=])`)

// cedarDataClassEnum is the data_class enum entity. Its members are the quoted
// strings in its brackets.
var cedarDataClassEnum = regexp.MustCompile(`\bentity\s+data_class\s+enum\s*\[([^\]]*)\]`)

// cedarQuoted is one quoted string.
var cedarQuoted = regexp.MustCompile(`"([^"]*)"`)

// cedarAction is an action declaration, with its names before "appliesTo".
var cedarAction = regexp.MustCompile(`\baction\s+([^{};]*?)\s+appliesTo\b`)

// cedarSchemaText is packs/auro.cedarschema without its comments.
func cedarSchemaText(t *testing.T) string {
	t.Helper()
	return cedarComment.ReplaceAllString(string(readFile(t, "packs/auro.cedarschema")), "")
}

// cedarEntities is the name of every entity type the schema declares, once per
// declaration.
func cedarEntities(schema string) []string {
	var names []string
	for _, m := range cedarEntity.FindAllStringSubmatch(schema, -1) {
		names = append(names, cedarNames(m[1])...)
	}
	return names
}

// cedarDataClassMembers is the quoted members of "entity data_class enum [...]".
func cedarDataClassMembers(schema string) ([]string, bool) {
	m := cedarDataClassEnum.FindStringSubmatch(schema)
	if m == nil {
		return nil, false
	}
	var members []string
	for _, q := range cedarQuoted.FindAllStringSubmatch(m[1], -1) {
		members = append(members, q[1])
	}
	return members, true
}

// cedarActions is each name between "action" and "appliesTo".
func cedarActions(schema string) []string {
	var names []string
	for _, m := range cedarAction.FindAllStringSubmatch(schema, -1) {
		names = append(names, cedarNames(m[1])...)
	}
	return names
}

// cedarNames splits a comma-separated list of names, unquoting any that are
// quoted.
func cedarNames(list string) []string {
	var names []string
	for part := range strings.SplitSeq(list, ",") {
		name := strings.Trim(strings.TrimSpace(part), `"`)
		if name != "" {
			names = append(names, name)
		}
	}
	return names
}
