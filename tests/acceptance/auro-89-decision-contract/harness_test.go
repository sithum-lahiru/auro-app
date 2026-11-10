//go:build acceptance

// Package decisioncontract holds the locked acceptance tests of AURO-89, written
// from the plan before any code exists (ADR-007, ADR-008). design.md's test
// strategy fixes how they reach the system. They import only what is direct on
// develop, and read only files whose format the plan or api/ shows:
//
//   - the file descriptor set that `buf build proto --as-file-descriptor-set`
//     writes, decoded with google.golang.org/protobuf
//   - api/jsonschema/ and api/openapi/openapi.yaml, with encoding/json and
//     go.yaml.in/yaml/v3
//   - packs/auro.cedarschema, as text
//   - demo/northwind/cases.yaml, decoded with go.yaml.in/yaml/v3 and unknown
//     fields refused
//
// None needs a database, Docker or a running server. They need buf on the path,
// as make check does.
//
// Each Test is one requirement of specs/decision-contract/spec.md, and each
// subtest is one of its scenarios, by name. Scenarios marked "(unit test)" are
// the implementer's, and are not here.
package decisioncontract

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

// protoFile is the one Auro-owned .proto, as buf names it in the descriptor set.
const protoFile = "auro/authorizer/v1/authorizer.proto"

// protoPackage is its package, and pkg is the prefix of its fully qualified type
// names.
const (
	protoPackage = "auro.authorizer.v1"
	pkg          = "." + protoPackage + "."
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

// bufPath is buf on the path, failing the test when it isn't there.
func bufPath(t *testing.T) string {
	t.Helper()
	path, err := exec.LookPath("buf")
	if err != nil {
		t.Fatalf("buf is not on the path, and these tests need it as make check does: %v", err)
	}
	return path
}

// runBuf runs buf from the repository's root, failing the test with buf's output
// if it exits non-zero.
func runBuf(t *testing.T, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), bufPath(t), args...)
	cmd.Dir = root(t)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("buf %q failed: %v\n%s", args, err, out)
	}
}

// descriptorSet is what `buf build proto --as-file-descriptor-set` writes,
// decoded.
func descriptorSet(t *testing.T) *descriptorpb.FileDescriptorSet {
	t.Helper()
	out := filepath.Join(t.TempDir(), "authorizer.binpb")
	runBuf(t, "build", "proto", "--as-file-descriptor-set", "-o", out)
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read the descriptor set buf wrote: %v", err)
	}
	set := &descriptorpb.FileDescriptorSet{}
	if err := proto.Unmarshal(data, set); err != nil {
		t.Fatalf("the descriptor set buf wrote is not a FileDescriptorSet: %v", err)
	}
	return set
}

// authorizerFile is the descriptor of protoFile within set, failing the test
// when set doesn't hold it.
func authorizerFile(t *testing.T, set *descriptorpb.FileDescriptorSet) *descriptorpb.FileDescriptorProto {
	t.Helper()
	for _, file := range set.GetFile() {
		if file.GetName() == protoFile {
			return file
		}
	}
	names := make([]string, 0, len(set.GetFile()))
	for _, file := range set.GetFile() {
		names = append(names, file.GetName())
	}
	t.Fatalf("the descriptor set holds %q, want %s", names, protoFile)
	return nil
}

// enumByName is file's top-level enum called name, or nil.
func enumByName(file *descriptorpb.FileDescriptorProto, name string) *descriptorpb.EnumDescriptorProto {
	for _, e := range file.GetEnumType() {
		if e.GetName() == name {
			return e
		}
	}
	return nil
}

// messageByName is file's top-level message called name, or nil.
func messageByName(file *descriptorpb.FileDescriptorProto, name string) *descriptorpb.DescriptorProto {
	for _, m := range file.GetMessageType() {
		if m.GetName() == name {
			return m
		}
	}
	return nil
}

// readFile is a file under the repository's root, failing the test when it can't
// be read.
func readFile(t *testing.T, rel string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root(t), filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return data
}

// jsonSchema is one committed file under api/jsonschema/.
func jsonSchema(t *testing.T, file string) map[string]any {
	t.Helper()
	var schema map[string]any
	if err := json.Unmarshal(readFile(t, "api/jsonschema/"+file), &schema); err != nil {
		t.Fatalf("api/jsonschema/%s is not a JSON object: %v", file, err)
	}
	return schema
}

// enumValues is the enum array of api/jsonschema/<file>, in order.
func enumValues(t *testing.T, file string) []string {
	t.Helper()
	values, ok := stringList(jsonSchema(t, file)["enum"])
	if !ok || len(values) == 0 {
		t.Fatalf("api/jsonschema/%s has no enum array of strings", file)
	}
	return values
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

// sorted is a sorted copy of values.
func sorted(values []string) []string {
	out := slices.Clone(values)
	slices.Sort(out)
	return out
}
