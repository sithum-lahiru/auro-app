//go:build acceptance

package testpolicyapply

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// caseFile is a PolicyCaseFile, as api/jsonschema/PolicyCaseFile.json shapes
// it. Each case is kept as the mapping it is, so a test changes the fields a
// scenario names and writes every other one back as it read it.
type caseFile struct {
	SchemaVersion int              `yaml:"schema_version"`
	Cases         []map[string]any `yaml:"cases"`
}

// northwindCasesFile is the absolute path of demo/northwind/cases.yaml.
func northwindCasesFile(t *testing.T) string {
	t.Helper()
	return filepath.Join(root(t), filepath.FromSlash(northwindCasesPath))
}

// northwindCases are Northwind's cases, in file order.
func northwindCases(t *testing.T) []map[string]any {
	t.Helper()
	data, err := os.ReadFile(northwindCasesFile(t))
	if err != nil {
		t.Fatalf("read %s: %v", northwindCasesPath, err)
	}
	var f caseFile
	if err := yaml.Unmarshal(data, &f); err != nil {
		t.Fatalf("%s doesn't decode as a case file: %v", northwindCasesPath, err)
	}
	if len(f.Cases) == 0 {
		t.Fatalf("%s holds no cases", northwindCasesPath)
	}
	for i, c := range f.Cases {
		if field(c, "name") == "" {
			t.Fatalf("case %d of %s has no name", i+1, northwindCasesPath)
		}
	}
	return f.Cases
}

// writeCases writes cases as a PolicyCaseFile in a temp folder, and returns its
// path.
func writeCases(t *testing.T, cases []map[string]any) string {
	t.Helper()
	data, err := yaml.Marshal(caseFile{SchemaVersion: 1, Cases: cases})
	if err != nil {
		t.Fatalf("encode the case file: %v", err)
	}
	path := filepath.Join(t.TempDir(), "cases.yaml")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write the case file: %v", err)
	}
	return path
}

// field is a case's field when it is a string, and "" otherwise.
func field(c map[string]any, key string) string {
	s, _ := c[key].(string)
	return s
}

func caseNames(cases []map[string]any) []string {
	names := make([]string, len(cases))
	for i, c := range cases {
		names[i] = field(c, "name")
	}
	return names
}

// withFields is a copy of a case with those fields set.
func withFields(c map[string]any, fields map[string]any) map[string]any {
	changed := maps.Clone(c)
	maps.Copy(changed, fields)
	return changed
}

// expecting is a copy of a case that expects exactly what the Authorizer
// answered: its result, and its reason code, winning rule and routed-to model
// wherever the answer has one. It carries no known_failure mark.
func expecting(c map[string]any, a answer) map[string]any {
	want := maps.Clone(c)
	delete(want, "known_failure")
	want["expect"] = strings.ToLower(strings.TrimPrefix(a.Result, "RESULT_"))
	set := func(key, value string) {
		if value == "" {
			delete(want, key)
			return
		}
		want[key] = value
	}
	set("reason_code", a.ReasonCode)
	set("rule", a.winningRule())
	if a.RoutedTo == "" {
		delete(want, "routed_to")
	} else {
		want["routed_to"] = "model:" + a.RoutedTo
	}
	return want
}

// The plan says what test-policy's output names, and not how it words it. So
// these read the output by the names it holds.

func splitLines(s string) []string {
	return strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
}

// lineCase is the case a line names: the longest of names the line contains, so
// a case whose name starts another's isn't taken for it. It is "" when the line
// names none.
func lineCase(line string, names []string) string {
	best := ""
	for _, name := range names {
		if len(name) > len(best) && strings.Contains(line, name) {
			best = name
		}
	}
	return best
}

// reports is what the run printed about each case: every line that names the
// case, and the lines after it up to the next line that names another. Lines
// before any case is named are under "".
func reports(out run, names []string) map[string]string {
	about := map[string]string{}
	for _, stream := range out.streams() {
		current := ""
		for _, line := range splitLines(stream) {
			if name := lineCase(line, names); name != "" {
				current = name
			}
			about[current] += line + "\n"
		}
	}
	return about
}

// wantCaseLines fails the test for each case the run printed no line for.
func wantCaseLines(t *testing.T, out run, names []string) {
	t.Helper()
	about := reports(out, names)
	for _, name := range names {
		if about[name] == "" {
			t.Errorf("no line of the output names the case %q, want a line for each case\n%s", name, out.show())
		}
	}
}

// wantNoCaseLines fails the test if any line of the run's output names a case.
func wantNoCaseLines(t *testing.T, out run, names []string) {
	t.Helper()
	for _, stream := range out.streams() {
		for _, line := range splitLines(stream) {
			if name := lineCase(line, names); name != "" {
				t.Errorf("the output has a line for the case %q, want no case line:\n%s", name, line)
				return
			}
		}
	}
}

// linesNaming are the lines of the run's output that contain part.
func linesNaming(out run, part string) []string {
	var found []string
	for _, stream := range out.streams() {
		for _, line := range splitLines(stream) {
			if strings.Contains(line, part) {
				found = append(found, line)
			}
		}
	}
	return found
}

// loose is text in lower case without spaces, hyphens or underscores, so a
// field reads the same as reason_code, reason code or ReasonCode.
func loose(s string) string {
	return strings.NewReplacer(" ", "", "-", "", "_", "").Replace(strings.ToLower(s))
}
