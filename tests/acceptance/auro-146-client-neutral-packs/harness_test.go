//go:build acceptance

package clientneutralpacks

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// loginRole is the login these tests create, holding auro_authorizer, as
// AURO-19's design.md says -cases needs. Each dbtest.New is its own container,
// so the name can't clash.
const loginRole = "acceptance_authorizer_login"

// northwindCasesPath is Northwind's case file, relative to the repository root.
const northwindCasesPath = "demo/northwind/cases.yaml"

// env is one migrated database loaded with the Northwind seed, and the
// DATABASE_URL of a login holding auro_authorizer on it.
type env struct {
	db    *dbtest.DB
	dbURL string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	authorizerBinary(t) // a build failure shows before a container starts
	d := dbtest.New(t)
	d.Seed(t)

	password := rand.Text()
	mustExec(t, d, "CREATE ROLE "+loginRole+" LOGIN PASSWORD '"+password+"' IN ROLE auro_authorizer")
	u, err := url.Parse(d.URL)
	if err != nil || u.Host == "" {
		t.Fatalf("dbtest's URL is not a URL with a host: %v", err)
	}
	u.User = url.UserPassword(loginRole, password)
	return &env{db: d, dbURL: u.String()}
}

// run is one exit of the binary.
type run struct {
	code   int
	stdout string
	stderr string
}

// runCases runs `authorizer -cases <path>` from dir with exactly DATABASE_URL in
// its environment, and waits for it to exit.
func (e *env) runCases(t *testing.T, dir, path string) run {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, authorizerBinary(t), "-cases", path)
	cmd.Dir = dir
	cmd.Env = []string{"DATABASE_URL=" + e.dbURL}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		t.Fatalf("authorizer -cases was still running after 2 minutes:\nstderr:\n%s", stderr.String())
	}
	out := run{stdout: stdout.String(), stderr: stderr.String()}
	var exit *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exit):
		out.code = exit.ExitCode()
	default:
		t.Fatalf("run authorizer -cases: %v", err)
	}
	return out
}

// runNorthwind runs `authorizer -cases demo/northwind/cases.yaml` from the
// repository root, as the spec's scenarios write it.
func (e *env) runNorthwind(t *testing.T) run {
	t.Helper()
	return e.runCases(t, root(t), northwindCasesPath)
}

// wantNorthwindCases runs Northwind's case file and wants exit 0 and every
// case's answer to be what the file says, as the case file is written.
func (e *env) wantNorthwindCases(t *testing.T) {
	t.Helper()
	f := readCaseFile(t, northwindCasesPath)
	out := e.runNorthwind(t)
	if out.code != 0 {
		t.Fatalf("authorizer -cases %s exited %d, want 0\nstderr:\n%s\nstdout:\n%s",
			northwindCasesPath, out.code, out.stderr, out.stdout)
	}
	answers := parseAnswers(t, out.stdout, len(f.Cases))
	for i, c := range f.Cases {
		wantAnswer(t, c, answers[i])
	}
}

// caseFile is a PolicyCaseFile, as api/jsonschema/PolicyCaseFile.json shapes it.
type caseFile struct {
	SchemaVersion int          `yaml:"schema_version"`
	Cases         []policyCase `yaml:"cases"`
}

// policyCase is a PolicyCase, as api/jsonschema/PolicyCase.json shapes it. An
// empty entry_point is the gateway, the case format's default. The unexported
// fields are what a scenario says of the answer that the case format can't
// say; YAML never sees them.
type policyCase struct {
	Name         string   `yaml:"name"`
	EntryPoint   string   `yaml:"entry_point,omitempty"`
	Principal    string   `yaml:"principal"`
	OnBehalfOf   string   `yaml:"on_behalf_of,omitempty"`
	Action       string   `yaml:"action"`
	Resource     string   `yaml:"resource"`
	Purpose      string   `yaml:"purpose,omitempty"`
	DataClasses  []string `yaml:"data_classes,omitempty"`
	Approved     bool     `yaml:"approved,omitempty"`
	Expect       string   `yaml:"expect"`
	Rule         string   `yaml:"rule,omitempty"`
	ReasonCode   string   `yaml:"reason_code,omitempty"`
	RoutedTo     string   `yaml:"routed_to,omitempty"`
	Tags         []string `yaml:"tags,omitempty"`
	KnownFailure string   `yaml:"known_failure,omitempty"`

	winningPolicy string // winning.policy, the policy the winning rule is named in
	noRoutedTo    bool   // the answer's routed_to is empty
	reason        string // the answer's reason, exactly
	reasonPrefix  string // what the answer's reason starts with
}

// writeCaseFile writes cases as a PolicyCaseFile in a temp folder, and returns
// its path.
func writeCaseFile(t *testing.T, cases []policyCase) string {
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

// readCaseFile decodes a case file under the repository root with unknown
// fields refused.
func readCaseFile(t *testing.T, rel string) caseFile {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root(t), filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var f caseFile
	if err := dec.Decode(&f); err != nil {
		t.Fatalf("%s doesn't decode as a case file: %v", rel, err)
	}
	if len(f.Cases) == 0 {
		t.Fatalf("%s holds no cases", rel)
	}
	return f
}

// answer is one DecideResponse as protojson writes it with proto field names
// and enum names. Unset fields are left out, so they decode as zero.
type answer struct {
	DecisionID string  `json:"decision_id"`
	Result     string  `json:"result"`
	Reason     string  `json:"reason"`
	ReasonCode string  `json:"reason_code"`
	Winning    *match  `json:"winning"`
	Matched    []match `json:"matched"`
	ApprovalID string  `json:"approval_id"`
	RoutedTo   string  `json:"routed_to"`
	ApplyID    string  `json:"apply_id"`

	line string // the line as the binary wrote it
}

type match struct {
	Rule       string `json:"rule"`
	Policy     string `json:"policy"`
	Effect     string `json:"effect"`
	OnBehalfOf bool   `json:"on_behalf_of"`
}

func (a answer) winningRule() string {
	if a.Winning == nil {
		return ""
	}
	return a.Winning.Rule
}

func (a answer) winningPolicy() string {
	if a.Winning == nil {
		return ""
	}
	return a.Winning.Policy
}

// parseAnswers reads stdout as exactly n lines, each one JSON object holding
// only DecideResponse's fields by their proto names.
func parseAnswers(t *testing.T, stdout string, n int) []answer {
	t.Helper()
	var lines []string
	if stdout != "" {
		lines = strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
	}
	if len(lines) != n {
		t.Fatalf("stdout holds %d lines, want one per case, %d:\n%s", len(lines), n, stdout)
	}
	answers := make([]answer, n)
	for i, line := range lines {
		dec := json.NewDecoder(strings.NewReader(line))
		dec.DisallowUnknownFields()
		var a answer
		if err := dec.Decode(&a); err != nil {
			t.Fatalf("line %d is not one DecideResponse in protojson with proto field names: %v\n%s", i+1, err, line)
		}
		if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
			t.Fatalf("line %d holds more than one JSON object:\n%s", i+1, line)
		}
		a.line = line
		answers[i] = a
	}
	return answers
}

// decide runs cases through the binary, wants exit 0, and returns one answer
// per case, in file order.
func (e *env) decide(t *testing.T, cases ...policyCase) []answer {
	t.Helper()
	out := e.runCases(t, root(t), writeCaseFile(t, cases))
	if out.code != 0 {
		t.Fatalf("authorizer -cases exited %d, want 0 when every case was answered\nstderr:\n%s\nstdout:\n%s",
			out.code, out.stderr, out.stdout)
	}
	return parseAnswers(t, out.stdout, len(cases))
}

// wantCases runs cases through the binary and wants each answer to be what its
// case expects.
func (e *env) wantCases(t *testing.T, cases ...policyCase) {
	t.Helper()
	answers := e.decide(t, cases...)
	for i, c := range cases {
		wantAnswer(t, c, answers[i])
	}
}

// wantAnswer compares an answer with its case: result with expect, and
// reason_code, winning.rule, winning.policy, routed_to and reason with the
// case's reason_code, rule, winning policy, the key in routed_to and reason,
// wherever the case sets them.
func wantAnswer(t *testing.T, c policyCase, a answer) {
	t.Helper()
	label := c.Name
	if c.KnownFailure != "" {
		label += " (marked known_failure: " + c.KnownFailure + ")"
	}
	if want := "RESULT_" + strings.ToUpper(c.Expect); a.Result != want {
		t.Errorf("%q: result is %q, want %q\n%s", label, a.Result, want, a.line)
	}
	if c.ReasonCode != "" && a.ReasonCode != c.ReasonCode {
		t.Errorf("%q: reason_code is %q, want %q\n%s", label, a.ReasonCode, c.ReasonCode, a.line)
	}
	if c.Rule != "" && a.winningRule() != c.Rule {
		t.Errorf("%q: winning.rule is %q, want %q\n%s", label, a.winningRule(), c.Rule, a.line)
	}
	if c.winningPolicy != "" && a.winningPolicy() != c.winningPolicy {
		t.Errorf("%q: winning.policy is %q, want %q\n%s", label, a.winningPolicy(), c.winningPolicy, a.line)
	}
	if c.RoutedTo != "" {
		if want := strings.TrimPrefix(c.RoutedTo, "model:"); a.RoutedTo != want {
			t.Errorf("%q: routed_to is %q, want %q\n%s", label, a.RoutedTo, want, a.line)
		}
	}
	if c.noRoutedTo && a.RoutedTo != "" {
		t.Errorf("%q: routed_to is %q, want it empty\n%s", label, a.RoutedTo, a.line)
	}
	if c.reason != "" && a.Reason != c.reason {
		t.Errorf("%q: reason is %q, want %q\n%s", label, a.Reason, c.reason, a.line)
	}
	if c.reasonPrefix != "" && !strings.HasPrefix(a.Reason, c.reasonPrefix) {
		t.Errorf("%q: reason is %q, want it to start %q\n%s", label, a.Reason, c.reasonPrefix, a.line)
	}
}
