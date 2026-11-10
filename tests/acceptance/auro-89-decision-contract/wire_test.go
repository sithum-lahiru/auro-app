//go:build acceptance

package decisioncontract

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/types/descriptorpb"
)

type (
	fieldLabel = descriptorpb.FieldDescriptorProto_Label
	fieldType  = descriptorpb.FieldDescriptorProto_Type
)

// goPackageClause is the package clause go_package's name gives a generated file.
var goPackageClause = regexp.MustCompile(`(?m)^package authorizerpb\s*$`)

const (
	optional = descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL
	repeated = descriptorpb.FieldDescriptorProto_LABEL_REPEATED

	tString  = descriptorpb.FieldDescriptorProto_TYPE_STRING
	tBool    = descriptorpb.FieldDescriptorProto_TYPE_BOOL
	tEnum    = descriptorpb.FieldDescriptorProto_TYPE_ENUM
	tMessage = descriptorpb.FieldDescriptorProto_TYPE_MESSAGE
)

// wantField is one field of design.md's .proto. typeName is the fully qualified
// enum or message type, and empty for a scalar. oneof is the oneof it belongs to,
// and empty when it belongs to none.
type wantField struct {
	name     string
	number   int32
	label    fieldLabel
	typ      fieldType
	typeName string
	oneof    string
}

// wantMessages is every message of design.md's .proto, field for field, in the
// order the file declares them.
var wantMessages = []struct {
	name   string
	fields []wantField
}{
	{"DecideRequest", []wantField{
		{"entry_point", 1, optional, tEnum, pkg + "EntryPoint", ""},
		{"kind", 2, optional, tEnum, pkg + "Kind", ""},
		{"identification", 3, optional, tEnum, pkg + "Identification", ""},
		{"actor", 4, optional, tMessage, pkg + "Principal", ""},
		{"on_behalf_of", 5, optional, tMessage, pkg + "Principal", ""},
		{"action", 6, optional, tEnum, pkg + "Action", ""},
		{"resource", 7, optional, tMessage, pkg + "Resource", ""},
		{"data_classes", 8, repeated, tEnum, pkg + "DataClass", ""},
		{"labels", 9, repeated, tMessage, pkg + "Label", ""},
		{"purpose", 10, optional, tString, "", ""},
		{"approval_token", 11, optional, tString, "", ""},
		{"refs", 12, repeated, tMessage, pkg + "DecideRequest.RefsEntry", ""},
		{"findings", 13, optional, tMessage, ".google.protobuf.Struct", ""},
		{"trace_id", 14, optional, tString, "", ""},
		{"interaction_id", 15, optional, tString, "", ""},
		{"supersedes_id", 16, optional, tString, "", ""},
	}},
	{"Principal", []wantField{
		{"type", 1, optional, tEnum, pkg + "PrincipalType", ""},
		{"issuer", 2, optional, tString, "", ""},
		{"subject", 3, optional, tString, "", ""},
		{"group_claims", 4, optional, tMessage, pkg + "GroupClaims", ""},
	}},
	{"GroupClaims", []wantField{
		{"values", 1, repeated, tString, "", ""},
	}},
	{"Resource", []wantField{
		{"type", 1, optional, tEnum, pkg + "ResourceType", ""},
		{"key", 2, optional, tString, "", "ref"},
		{"tool", 3, optional, tMessage, pkg + "Tool", "ref"},
	}},
	{"Tool", []wantField{
		{"connector", 1, optional, tString, "", ""},
		{"name", 2, optional, tString, "", ""},
	}},
	{"Label", []wantField{
		{"vendor", 1, optional, tString, "", ""},
		{"account", 2, optional, tString, "", ""},
		{"id", 3, optional, tString, "", ""},
	}},
	{"DecideResponse", []wantField{
		{"decision_id", 1, optional, tString, "", ""},
		{"result", 2, optional, tEnum, pkg + "Result", ""},
		{"reason", 3, optional, tString, "", ""},
		{"reason_code", 4, optional, tString, "", ""},
		{"winning", 5, optional, tMessage, pkg + "Match", ""},
		{"matched", 6, repeated, tMessage, pkg + "Match", ""},
		{"approval_id", 7, optional, tString, "", ""},
		{"routed_to", 8, optional, tString, "", ""},
		{"apply_id", 9, optional, tString, "", ""},
	}},
	{"Match", []wantField{
		{"rule", 1, optional, tString, "", ""},
		{"policy", 2, optional, tString, "", ""},
		{"effect", 3, optional, tEnum, pkg + "Effect", ""},
		{"on_behalf_of", 4, optional, tBool, "", ""},
	}},
}

// wantEnums is every enum of design.md's .proto, value for value: each value's
// number is its index.
var wantEnums = []struct {
	name   string
	values []string
}{
	{"EntryPoint", []string{"ENTRY_POINT_UNSPECIFIED", "ENTRY_POINT_GATEWAY", "ENTRY_POINT_HOOK", "ENTRY_POINT_CONNECT"}},
	{"Kind", []string{"KIND_UNSPECIFIED", "KIND_DECISION", "KIND_OBSERVATION"}},
	{"Identification", []string{"IDENTIFICATION_UNSPECIFIED", "IDENTIFICATION_SIGNED", "IDENTIFICATION_ASSERTED", "IDENTIFICATION_OBSERVED"}},
	{"PrincipalType", []string{"PRINCIPAL_TYPE_UNSPECIFIED", "PRINCIPAL_TYPE_PERSON", "PRINCIPAL_TYPE_APP", "PRINCIPAL_TYPE_AGENT", "PRINCIPAL_TYPE_VENDOR_AGENT"}},
	{"ResourceType", []string{"RESOURCE_TYPE_UNSPECIFIED", "RESOURCE_TYPE_MODEL", "RESOURCE_TYPE_DATA_SOURCE", "RESOURCE_TYPE_TOOL", "RESOURCE_TYPE_SYSTEM"}},
	{"Action", []string{"ACTION_UNSPECIFIED", "ACTION_INVOKE", "ACTION_READ", "ACTION_WRITE", "ACTION_CALL", "ACTION_EXPORT"}},
	{"DataClass", []string{"DATA_CLASS_UNSPECIFIED", "DATA_CLASS_PHI", "DATA_CLASS_PII", "DATA_CLASS_PCI", "DATA_CLASS_INTERNAL", "DATA_CLASS_PUBLIC"}},
	{"Result", []string{"RESULT_UNSPECIFIED", "RESULT_ALLOW", "RESULT_DENY", "RESULT_PENDING"}},
	{"Effect", []string{"EFFECT_UNSPECIFIED", "EFFECT_ALLOW", "EFFECT_DENY", "EFFECT_REQUIRE_APPROVAL", "EFFECT_ROUTE", "EFFECT_REDACT"}},
}

// Requirement: The Authorizer's wire contract is auro.authorizer.v1.
func TestTheWireContractIsAuroAuthorizerV1(t *testing.T) {
	t.Run("the descriptor", func(t *testing.T) {
		set := descriptorSet(t)

		var owned []string
		for _, file := range set.GetFile() {
			if !strings.HasPrefix(file.GetName(), "google/protobuf/") {
				owned = append(owned, file.GetName())
			}
		}
		if !slices.Equal(owned, []string{protoFile}) {
			t.Errorf("proto/ builds %q, want exactly one Auro-owned file, %s", owned, protoFile)
		}

		file := authorizerFile(t, set)
		if got := file.GetPackage(); got != protoPackage {
			t.Errorf("%s's package is %q, want %q", protoFile, got, protoPackage)
		}
		if got := file.GetSyntax(); got != "proto3" {
			t.Errorf("%s's syntax is %q, want proto3", protoFile, got)
		}
		if got := file.GetDependency(); !slices.Equal(got, []string{"google/protobuf/struct.proto"}) {
			t.Errorf("%s imports %q, want only google/protobuf/struct.proto", protoFile, got)
		}
		wantGoPackage := "github.com/Type-B-Digital/auro/internal/generated/authorizerpb;authorizerpb"
		if got := file.GetOptions().GetGoPackage(); got != wantGoPackage {
			t.Errorf("%s's go_package is %q, want %q", protoFile, got, wantGoPackage)
		}

		t.Run("the service", func(t *testing.T) {
			services := file.GetService()
			if len(services) != 1 {
				t.Fatalf("%s declares %d services, want one, AuthorizerService", protoFile, len(services))
			}
			svc := services[0]
			if svc.GetName() != "AuthorizerService" {
				t.Errorf("the service is %q, want AuthorizerService", svc.GetName())
			}
			methods := svc.GetMethod()
			if len(methods) != 1 {
				t.Fatalf("AuthorizerService has %d methods, want one, Decide", len(methods))
			}
			m := methods[0]
			if m.GetName() != "Decide" {
				t.Errorf("AuthorizerService's method is %q, want Decide", m.GetName())
			}
			if m.GetInputType() != pkg+"DecideRequest" || m.GetOutputType() != pkg+"DecideResponse" {
				t.Errorf("Decide goes from %q to %q, want %sDecideRequest to %sDecideResponse",
					m.GetInputType(), m.GetOutputType(), pkg, pkg)
			}
			if m.GetClientStreaming() || m.GetServerStreaming() {
				t.Errorf("Decide streams (client %t, server %t), want a unary method",
					m.GetClientStreaming(), m.GetServerStreaming())
			}
		})

		t.Run("the messages", func(t *testing.T) {
			var gotNames, wantNames []string
			for _, m := range file.GetMessageType() {
				gotNames = append(gotNames, m.GetName())
			}
			for _, m := range wantMessages {
				wantNames = append(wantNames, m.name)
			}
			if !slices.Equal(sorted(gotNames), sorted(wantNames)) {
				t.Errorf("%s declares the messages %q, want exactly %q", protoFile, gotNames, wantNames)
			}

			for _, want := range wantMessages {
				msg := messageByName(file, want.name)
				if msg == nil {
					t.Errorf("%s has no message %s", protoFile, want.name)
					continue
				}
				wantMessageFields(t, msg, want.name, want.fields)

				wantNested := []string(nil)
				if want.name == "DecideRequest" {
					wantNested = []string{"RefsEntry"}
				}
				var nested []string
				for _, n := range msg.GetNestedType() {
					nested = append(nested, n.GetName())
				}
				if !slices.Equal(nested, wantNested) {
					t.Errorf("%s nests the messages %q, want %q", want.name, nested, wantNested)
				}
				if n := len(msg.GetEnumType()); n != 0 {
					t.Errorf("%s nests %d enums, want none", want.name, n)
				}
			}
		})

		t.Run("refs is a map of strings", func(t *testing.T) {
			req := messageByName(file, "DecideRequest")
			if req == nil {
				t.Fatalf("%s has no message DecideRequest", protoFile)
			}
			var entry *descriptorpb.DescriptorProto
			for _, n := range req.GetNestedType() {
				if n.GetName() == "RefsEntry" {
					entry = n
				}
			}
			if entry == nil {
				t.Fatal("DecideRequest has no RefsEntry, so refs is not a map")
			}
			if !entry.GetOptions().GetMapEntry() {
				t.Error("DecideRequest.RefsEntry is not a map entry, want refs as map<string, string>")
			}
			wantMessageFields(t, entry, "DecideRequest.RefsEntry", []wantField{
				{"key", 1, optional, tString, "", ""},
				{"value", 2, optional, tString, "", ""},
			})
		})

		t.Run("only approval_token is debug_redact", func(t *testing.T) {
			var redacted []string
			var walk func(prefix string, msgs []*descriptorpb.DescriptorProto)
			walk = func(prefix string, msgs []*descriptorpb.DescriptorProto) {
				for _, m := range msgs {
					name := prefix + m.GetName()
					for _, f := range m.GetField() {
						if f.GetOptions().GetDebugRedact() {
							redacted = append(redacted, name+"."+f.GetName())
						}
					}
					walk(name+".", m.GetNestedType())
				}
			}
			walk("", file.GetMessageType())
			if !slices.Equal(redacted, []string{"DecideRequest.approval_token"}) {
				t.Errorf("the fields with debug_redact are %q, want only DecideRequest.approval_token", redacted)
			}
		})

		t.Run("the enums", func(t *testing.T) {
			var gotNames, wantNames []string
			for _, e := range file.GetEnumType() {
				gotNames = append(gotNames, e.GetName())
			}
			for _, e := range wantEnums {
				wantNames = append(wantNames, e.name)
			}
			if !slices.Equal(sorted(gotNames), sorted(wantNames)) {
				t.Errorf("%s declares the enums %q, want exactly the nine %q", protoFile, gotNames, wantNames)
			}

			for _, want := range wantEnums {
				e := enumByName(file, want.name)
				if e == nil {
					t.Errorf("%s has no enum %s", protoFile, want.name)
					continue
				}
				values := e.GetValue()
				if len(values) != len(want.values) {
					var got []string
					for _, v := range values {
						got = append(got, v.GetName())
					}
					t.Errorf("%s has the values %q, want %q", want.name, got, want.values)
					continue
				}
				for i, v := range values {
					if v.GetName() != want.values[i] || v.GetNumber() != int32(i) {
						t.Errorf("%s's value %d is %s = %d, want %s = %d",
							want.name, i, v.GetName(), v.GetNumber(), want.values[i], i)
					}
				}
			}
		})
	})

	t.Run("the old package is gone", func(t *testing.T) {
		base := root(t)
		for _, gone := range []string{"proto/auro/hook", "internal/generated/hookpb"} {
			if _, err := os.Stat(filepath.Join(base, filepath.FromSlash(gone))); err == nil {
				t.Errorf("%s/ still exists, want it removed", gone)
			} else if !os.IsNotExist(err) {
				t.Errorf("stat %s: %v", gone, err)
			}
		}
		for _, generated := range []string{"authorizer.pb.go", "authorizer_grpc.pb.go"} {
			rel := "internal/generated/authorizerpb/" + generated
			info, err := os.Stat(filepath.Join(base, filepath.FromSlash(rel)))
			if err != nil {
				t.Errorf("%s: %v, want make generate to have written it", rel, err)
				continue
			}
			if !info.Mode().IsRegular() || info.Size() == 0 {
				t.Errorf("%s is not a non-empty file", rel)
				continue
			}
			if !goPackageClause.Match(readFile(t, rel)) {
				t.Errorf("%s doesn't declare package authorizerpb, as go_package names it", rel)
			}
		}
	})

	t.Run("lint passes", func(t *testing.T) {
		runBuf(t, "lint", "proto")
	})
}

// wantMessageFields wants msg to have exactly want's fields, in order, each with
// its name, number, label, type, type name and oneof.
func wantMessageFields(t *testing.T, msg *descriptorpb.DescriptorProto, name string, want []wantField) {
	t.Helper()
	fields := msg.GetField()
	if len(fields) != len(want) {
		var got []string
		for _, f := range fields {
			got = append(got, f.GetName())
		}
		t.Errorf("%s has the fields %q, want %d fields", name, got, len(want))
		return
	}

	oneofs := msg.GetOneofDecl()
	var wantOneofs []string
	for _, w := range want {
		if w.oneof != "" && !slices.Contains(wantOneofs, w.oneof) {
			wantOneofs = append(wantOneofs, w.oneof)
		}
	}
	var gotOneofs []string
	for _, o := range oneofs {
		gotOneofs = append(gotOneofs, o.GetName())
	}
	if !slices.Equal(gotOneofs, wantOneofs) {
		t.Errorf("%s declares the oneofs %q, want %q", name, gotOneofs, wantOneofs)
	}

	for i, f := range fields {
		w := want[i]
		where := name + "." + w.name
		if f.GetName() != w.name {
			t.Errorf("%s's field %d is %q, want %q", name, i+1, f.GetName(), w.name)
			continue
		}
		if f.GetNumber() != w.number {
			t.Errorf("%s is number %d, want %d", where, f.GetNumber(), w.number)
		}
		if f.GetLabel() != w.label {
			t.Errorf("%s is %s, want %s", where, f.GetLabel(), w.label)
		}
		if f.GetProto3Optional() {
			t.Errorf("%s is marked optional, want a plain proto3 field", where)
		}
		if f.GetType() != w.typ {
			t.Errorf("%s is %s, want %s", where, f.GetType(), w.typ)
		}
		if f.GetTypeName() != w.typeName {
			t.Errorf("%s is of type %q, want %q", where, f.GetTypeName(), w.typeName)
		}
		switch {
		case w.oneof == "" && f.OneofIndex != nil:
			t.Errorf("%s is in a oneof, want it outside any", where)
		case w.oneof != "":
			idx := int(f.GetOneofIndex())
			if f.OneofIndex == nil || idx >= len(oneofs) || oneofs[idx].GetName() != w.oneof {
				t.Errorf("%s is not in the oneof %s", where, w.oneof)
			}
		}
	}
}
