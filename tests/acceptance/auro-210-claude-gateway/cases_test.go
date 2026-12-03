//go:build acceptance

package claudegateway

import (
	"bytes"
	"context"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// seeded is one migrated database loaded with the Northwind seed, and the
// DATABASE_URL of a login holding auro_authorizer on it.
type seeded struct {
	db    *dbtest.DB
	dbURL string
}

// seedNorthwind seeds a new database, and creates a login holding auro_authorizer,
// as AURO-19's locked tests do.
func seedNorthwind(t *testing.T) seeded {
	t.Helper()
	d := dbtest.New(t)
	d.Seed(t)

	login := "acceptance_authorizer_" + randomHex(4)
	password := randomHex(16)
	mustExec(t, d, "CREATE ROLE "+login+" LOGIN PASSWORD '"+password+"' IN ROLE auro_authorizer")
	u, err := url.Parse(d.URL)
	if err != nil || u.Host == "" {
		t.Fatalf("dbtest's URL is not a URL with a host: %v", err)
	}
	u.User = url.UserPassword(login, password)
	return seeded{db: d, dbURL: u.String()}
}

// buildAuthorizer builds ./cmd/authorizer into the test's temp folder, and returns
// the binary's path.
func buildAuthorizer(t *testing.T) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "authorizer")
	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", out, "./cmd/authorizer")
	cmd.Dir = repoRoot(t)
	cmd.Env = os.Environ()
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/authorizer: %v\n%s", err, tail(string(output)))
	}
	return out
}

// policyCase is a PolicyCase, as api/jsonschema/PolicyCase.json shapes it, with the
// fields these scenarios use.
type policyCase struct {
	Name        string   `yaml:"name"`
	EntryPoint  string   `yaml:"entry_point,omitempty"`
	Principal   string   `yaml:"principal"`
	OnBehalfOf  string   `yaml:"on_behalf_of,omitempty"`
	Action      string   `yaml:"action"`
	Resource    string   `yaml:"resource"`
	DataClasses []string `yaml:"data_classes,omitempty"`
	Expect      string   `yaml:"expect"`
	Rule        string   `yaml:"rule,omitempty"`
	RoutedTo    string   `yaml:"routed_to,omitempty"`
}

// caseFile is a PolicyCaseFile, as api/jsonschema/PolicyCaseFile.json shapes it.
type caseFile struct {
	SchemaVersion int          `yaml:"schema_version"`
	Cases         []policyCase `yaml:"cases"`
}

// answer is the parts of one DecideResponse, as protojson writes it with proto
// field names and enum names, that the scenarios read.
type answer struct {
	result   string // RESULT_ALLOW and so on
	routedTo string // the model key a route rule sent the request to, or ""
	rule     string // winning.rule, or ""
	line     string // the line as the binary wrote it
}

// decide writes c as a case file of its own, runs `authorizer -cases <file>` from
// the repository root with exactly DATABASE_URL in its environment, wants exit 0
// and one line, and returns that line's answer.
func (s seeded) decide(t *testing.T, binary string, c policyCase) answer {
	t.Helper()
	path := filepath.Join(t.TempDir(), "cases.yaml")
	if err := os.WriteFile(path, marshalYAML(t, caseFile{SchemaVersion: 1, Cases: []policyCase{c}}), 0o600); err != nil {
		t.Fatalf("write the case file: %v", err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, "-cases", path)
	cmd.Dir = repoRoot(t)
	cmd.Env = []string{"DATABASE_URL=" + s.dbURL}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		t.Fatalf("authorizer -cases was still running after 2 minutes:\nstderr:\n%s", tail(stderr.String()))
	}
	var exit *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exit):
		t.Fatalf("authorizer -cases exited %d, want 0 once the case is answered\nstderr:\n%s\nstdout:\n%s",
			exit.ExitCode(), tail(stderr.String()), tail(stdout.String()))
	default:
		t.Fatalf("run authorizer -cases: %v", err)
	}

	lines := strings.Split(strings.TrimSuffix(stdout.String(), "\n"), "\n")
	if len(lines) != 1 || lines[0] == "" {
		t.Fatalf("authorizer -cases printed %d lines, want one for the one case:\n%s", len(lines), stdout.String())
	}
	line := lines[0]
	decoded := decodeJSON([]byte(line))
	if decoded == nil {
		t.Fatalf("authorizer -cases printed a line that isn't JSON:\n%s", line)
	}
	return answer{
		result:   text(dig(decoded, "result")),
		routedTo: text(dig(decoded, "routed_to")),
		rule:     text(dig(decoded, "winning", "rule")),
		line:     line,
	}
}
