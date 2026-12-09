package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// Northwind's gate (AURO-44, AURO-22): make check-go, and so CI's go job, runs
// test-policy on Northwind's repo against the seed, so a PR whose rule change
// breaks a case fails.
func TestNorthwindGate(t *testing.T) {
	d := dbtest.New(t)
	d.Seed(t)
	// As the Authorizer's role, which reads the registry and writes no rule:
	// options is "-c role=auro_authorizer".
	databaseURL := d.URL + "&options=-c%20role%3Dauro_authorizer"
	northwind := filepath.Join("..", "..", "demo", "northwind")
	testPolicy := func(t *testing.T, dir string) (int, string) {
		t.Helper()
		var out bytes.Buffer
		getenv := func(key string) string { return map[string]string{"DATABASE_URL": databaseURL}[key] }
		code := execute(t.Context(), []string{"test-policy", dir, "--cases", filepath.Join(northwind, "cases.yaml")}, getenv, &out, &out)
		return code, out.String()
	}

	t.Run("Northwind's repo passes", func(t *testing.T) {
		if code, out := testPolicy(t, filepath.Join(northwind, "policy")); code != 0 {
			t.Fatalf("auro test-policy on Northwind's repo exited %d, want 0\n%s", code, out)
		}
	})

	// case-files-stay-in-the-agency now permits what its cases expect denied.
	t.Run("a copy that breaks a case fails", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.CopyFS(dir, os.DirFS(filepath.Join(northwind, "policy"))); err != nil {
			t.Fatal(err)
		}
		rule := filepath.Join(dir, "rules", "case-files-stay-in-the-agency.cedar")
		b, err := os.ReadFile(rule)
		if err != nil {
			t.Fatal(err)
		}
		broken := strings.Replace(string(b), "forbid (", "permit (", 1)
		if broken == string(b) {
			t.Fatal("setup: the rule has no forbid to break")
		}
		if err := os.WriteFile(rule, []byte(broken), 0o600); err != nil {
			t.Fatal(err)
		}
		if code, out := testPolicy(t, dir); code != 1 || !strings.Contains(out, `expect: want "deny"`) {
			t.Errorf("auro test-policy on the broken copy exited %d, want 1 with a case that expected deny\n%s", code, out)
		}
	})
}
