package policy_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Type-B-Digital/auro/internal/generated/authorizerpb"
)

// constants reads policy.go's typed string constants, by type name. Reading the
// source means a constant nobody lists anywhere is still checked.
func constants(t *testing.T) map[string][]string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "policy.go", nil, 0)
	if err != nil {
		t.Fatalf("parse policy.go: %v", err)
	}
	byType := map[string][]string{}
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		for _, spec := range gen.Specs {
			vs := spec.(*ast.ValueSpec)
			typ, ok := vs.Type.(*ast.Ident)
			if !ok {
				continue // untyped, such as the reason codes
			}
			for _, v := range vs.Values {
				lit, ok := v.(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					t.Fatalf("a %s constant isn't a string literal", typ.Name)
				}
				s, _ := strconv.Unquote(lit.Value)
				byType[typ.Name] = append(byType[typ.Name], s)
			}
		}
	}
	return byType
}

// The Go vocabulary mirrors auro.authorizer.v1's enums, so D-001's conversion
// between them can't drift in either direction: each Go value is a proto name
// without its prefix, in lower case, and UNSPECIFIED has no Go value.
func TestTheGoVocabularyMirrorsTheProto(t *testing.T) {
	proto := map[string]struct {
		prefix string
		names  map[int32]string
	}{
		"EntryPoint":     {"ENTRY_POINT_", authorizerpb.EntryPoint_name},
		"Kind":           {"KIND_", authorizerpb.Kind_name},
		"Identification": {"IDENTIFICATION_", authorizerpb.Identification_name},
		"PrincipalType":  {"PRINCIPAL_TYPE_", authorizerpb.PrincipalType_name},
		"ResourceType":   {"RESOURCE_TYPE_", authorizerpb.ResourceType_name},
		"Action":         {"ACTION_", authorizerpb.Action_name},
		"DataClass":      {"DATA_CLASS_", authorizerpb.DataClass_name},
		"Result":         {"RESULT_", authorizerpb.Result_name},
		"Effect":         {"EFFECT_", authorizerpb.Effect_name},
	}
	goVals := constants(t)
	if got, want := slices.Sorted(maps.Keys(goVals)), slices.Sorted(maps.Keys(proto)); !slices.Equal(got, want) {
		t.Fatalf("policy.go's vocabulary types are %q, want %q, one per proto enum", got, want)
	}
	for typ, p := range proto {
		var fromProto []string
		for n, name := range p.names {
			if n == 0 {
				continue // UNSPECIFIED
			}
			fromProto = append(fromProto, strings.ToLower(strings.TrimPrefix(name, p.prefix)))
		}
		slices.Sort(fromProto)
		if got := slices.Sorted(slices.Values(goVals[typ])); !slices.Equal(got, fromProto) {
			t.Errorf("%s: the Go values are %q, want %q from authorizerpb", typ, got, fromProto)
		}
	}
}
