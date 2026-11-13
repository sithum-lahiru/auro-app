package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
	"github.com/Type-B-Digital/auro/internal/policycases"
)

// northwindCases is Northwind's case file, from this folder.
var northwindCases = filepath.Join("..", "..", "demo", "northwind", "cases.yaml")

// casesRun is one runCases, and what it wrote.
type casesRun struct {
	code           int
	stdout, stderr string
}

func runCasesFor(t *testing.T, path string, args []string, databaseURL string) casesRun {
	t.Helper()
	var stdout, stderr strings.Builder
	code := runCases(t.Context(), path, args, databaseURL, &stdout, &stderr)
	return casesRun{code, stdout.String(), stderr.String()}
}

// Each of these exits 2 before reading a row, with nothing on stdout.
func TestCasesUsageAndConfiguration(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "cases.yaml")
	if err := os.WriteFile(bad, []byte("schema_version: 2\ncases: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Twice the limit: the reported size shows reading stopped a byte past it.
	big := filepath.Join(t.TempDir(), "big.yaml")
	if err := os.WriteFile(big, []byte("# "+strings.Repeat("x", 2*policycases.MaxSize)), 0o600); err != nil {
		t.Fatal(err)
	}
	const password = "kept-out-of-stderr"
	tests := []struct {
		name, path  string
		args        []string
		databaseURL string
		stderr      string
	}{
		{"no path", "", nil, "postgres://localhost/auro", "usage: authorizer -cases <path to a PolicyCaseFile>"},
		{"a second argument", northwindCases, []string{"more.yaml"}, "postgres://localhost/auro", "usage: authorizer -cases"},
		{"no such file", filepath.Join(t.TempDir(), "none.yaml"), nil, "postgres://localhost/auro", "none.yaml"},
		{"a file the format refuses", bad, nil, "postgres://localhost/auro", bad + ": schema_version 2 is not a known format"},
		{"a file over the limit", big, nil, "postgres://localhost/auro", fmt.Sprintf("is %d bytes, over the 1 MiB limit", policycases.MaxSize+1)},
		{"no DATABASE_URL", northwindCases, nil, "", "DATABASE_URL is not set"},
		{"a database that doesn't answer", northwindCases, nil,
			"postgres://nobody:" + password + "@127.0.0.1:1/auro?sslmode=disable&connect_timeout=5", "authorizer: DATABASE_URL: "},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := runCasesFor(t, tc.path, tc.args, tc.databaseURL)
			if got.code != 2 || got.stdout != "" || !strings.Contains(got.stderr, tc.stderr) || strings.Contains(got.stderr, password) {
				t.Errorf("exit %d, stdout %q, stderr %q; want 2, nothing, and a line holding %q, never the password", got.code, got.stdout, got.stderr, tc.stderr)
			}
		})
	}
}

// Against a seeded database, as a login holding auro_authorizer. Each step
// changes the registry from the last.
func TestCasesAgainstTheRegistry(t *testing.T) {
	d := dbtest.New(t)
	d.Seed(t)
	password := rand.Text()
	if _, err := d.Pool.Exec(t.Context(), "CREATE ROLE cases_login LOGIN PASSWORD '"+password+"' IN ROLE auro_authorizer"); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(d.URL)
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword("cases_login", password)
	b, err := os.ReadFile(northwindCases)
	if err != nil {
		t.Fatal(err)
	}
	calls, err := policycases.Parse(b)
	if err != nil {
		t.Fatal(err)
	}

	// Before the steps change the registry: an answer that can't be written is a
	// failure, never exit 0.
	t.Run("a failed write to stdout", func(t *testing.T) {
		var stderr strings.Builder
		code := runCases(t.Context(), northwindCases, nil, u.String(), brokenPipe{}, &stderr)
		if code != 2 || !strings.Contains(stderr.String(), "broken pipe") {
			t.Errorf("exit %d, stderr %q; want 2, naming the write error", code, stderr.String())
		}
	})

	steps := []struct {
		name, change string
		code, lines  int
		stderr       string // "" for nothing
	}{
		{"Northwind's seed", "", 0, len(calls), ""},
		{"a gate whose group has no members", `DELETE FROM registry.group_member WHERE group_id =
			(SELECT id FROM registry."group" WHERE key = 'finance-leads')`,
			0, len(calls), "authorizer: warning: policy.approvers_empty: rule case-writes-need-approval"},
		{"a refused ruleset", `UPDATE registry.resource SET residency = NULL WHERE key = 'model-x'`,
			1, 0, "resource model:model-x has no residency"},
		{"nothing applied", `UPDATE registry.apply SET status = 'failed'`, 2, 0, "registry: no applied apply"},
	}
	for _, s := range steps {
		t.Run(s.name, func(t *testing.T) {
			if s.change != "" {
				if _, err := d.Pool.Exec(t.Context(), s.change); err != nil {
					t.Fatal(err)
				}
			}
			got := runCasesFor(t, northwindCases, nil, u.String())
			lines := strings.Count(got.stdout, "\n")
			if got.code != s.code || lines != s.lines || (s.stderr == "") != (got.stderr == "") || !strings.Contains(got.stderr, s.stderr) {
				t.Errorf("exit %d, %d lines, stderr %q; want %d, %d lines, stderr holding %q", got.code, lines, got.stderr, s.code, s.lines, s.stderr)
			}
		})
	}
}

// brokenPipe is a stdout that can't be written to.
type brokenPipe struct{}

func (brokenPipe) Write([]byte) (int, error) { return 0, errors.New("broken pipe") }
