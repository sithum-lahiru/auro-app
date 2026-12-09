package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

func TestApplyUsageExitsTwo(t *testing.T) {
	url := func(string) string { return "postgres://localhost:1/auro" }
	for name, tc := range map[string]struct {
		args   []string
		getenv func(string) string
	}{
		"no --ref":            {[]string{"apply", "--repo", "northwind/policy"}, url},
		"no --repo":           {[]string{"apply", "--ref", "HEAD"}, url},
		"a --by that isn't":   {[]string{"apply", "--ref", "HEAD", "--repo", "northwind/policy", "--by", "jordan.blake"}, url},
		"no DATABASE_URL":     {[]string{"apply", "--ref", "HEAD", "--repo", "northwind/policy"}, func(string) string { return "" }},
		"a ref that's a flag": {[]string{"apply", "--ref=-x", "--repo", "northwind/policy"}, url},
	} {
		t.Run(name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := execute(t.Context(), tc.args, tc.getenv, &stdout, &stderr); code != 2 {
				t.Errorf("auro %q exited %d, want 2\nstdout:\n%s\nstderr:\n%s", tc.args, code, stdout.String(), stderr.String())
			}
		})
	}
}

// Neither command prints a DATABASE_URL that pgx can't parse (design.md; Piyal, #573).
func TestUnparsableDatabaseURLIsNotPrinted(t *testing.T) {
	url := func(string) string {
		return "postgres://northwind-ci:not-a-secret@db.northwind.example/auro?sslmode=bogus"
	}
	nw := filepath.Join("..", "..", "demo", "northwind")
	for _, args := range [][]string{
		{"apply", filepath.Join(nw, "policy"), "--ref", "HEAD", "--repo", "northwind/policy"},
		{"test-policy", filepath.Join(nw, "policy"), "--cases", filepath.Join(nw, "cases.yaml")},
	} {
		var out bytes.Buffer
		code := execute(t.Context(), args, url, &out, &out)
		if s := out.String(); code != 2 || !strings.Contains(s, "DATABASE_URL can't be parsed") || strings.Contains(s, "northwind-ci") || strings.Contains(s, "db.northwind") {
			t.Errorf("auro %s exited %d, want 2, saying DATABASE_URL can't be parsed and printing none of it\n%s", args[0], code, s)
		}
	}
}

// Northwind's repo with its defaults.yaml committed as a link to its pins.
// test-policy follows the link and passes. Applied as no file, it would turn off
// every Auro default, so apply refuses it, with a failed row and nothing else
// changed (Thahsan, B1 on #575).
func TestApplyRefusesALinkedDefaults(t *testing.T) {
	c := northwindCheckout(t, "pins.yaml")
	c.git(t, "add", "-A")
	sha := c.commitLink(t, "defaults.yaml", "pins.yaml")
	applyRefused(t, c, sha, `"defaults.yaml" as a link`, "defaults.yaml")
}

// Northwind's repo with its defaults.yaml committed as defaults.yml. Skipped,
// it would turn off every Auro default, as a linked one would, so apply refuses
// it the same way (Thahsan, S2 on #575).
func TestApplyRefusesDefaultsYml(t *testing.T) {
	c := northwindCheckout(t, "defaults.yml")
	sha := c.commit(t, "defaults.yaml as defaults.yml")
	applyRefused(t, c, sha, `"defaults.yml", which apply doesn't read; rename it "defaults.yaml"`, "defaults.yml")
}

// northwindCheckout is a checkout holding Northwind's policy repo, uncommitted,
// with its defaults.yaml renamed to pins.
func northwindCheckout(t *testing.T, pins string) *checkout {
	t.Helper()
	c := newCheckout(t)
	if err := os.CopyFS(c.dir, os.DirFS(filepath.Join("..", "..", "demo", "northwind", "policy"))); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(c.dir, "defaults.yaml"), filepath.Join(c.dir, pins)); err != nil {
		t.Fatal(err)
	}
	return c
}

// applyRefused applies sha, c's HEAD, to the seed as the registry's role, and
// wants it refused: exit 1 with output that says says, the apply's row failed
// with an error naming file, and every policy and rule unchanged.
func applyRefused(t *testing.T, c *checkout, sha, says, file string) {
	t.Helper()
	d := dbtest.New(t)
	d.Seed(t)
	rows := func() string {
		var s string
		if err := d.Pool.QueryRow(t.Context(), `SELECT
			(SELECT string_agg(key || ' ' || status || ' ' || content_hash, ', ' ORDER BY key) FROM registry.policy) || '; ' ||
			(SELECT string_agg(key || ' ' || status || ' ' || content_hash, ', ' ORDER BY key) FROM registry.rule)`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	before := rows()
	var out bytes.Buffer
	getenv := func(key string) string {
		// As the registry's role, which apply runs as.
		return map[string]string{"DATABASE_URL": d.URL + "&options=-c%20role%3Dauro_registry"}[key]
	}
	code := execute(t.Context(), []string{"apply", c.dir, "--ref", "HEAD", "--repo", "northwind/policy", "--by", "person:jordan.blake"}, getenv, &out, &out)
	if code != 1 || !strings.Contains(out.String(), says) {
		t.Fatalf("auro apply exited %d, want 1, saying %s\n%s", code, says, out.String())
	}
	var status, errText string
	err := d.Pool.QueryRow(t.Context(), `SELECT status, error FROM registry.apply WHERE commit_sha = $1`, sha).Scan(&status, &errText)
	if err != nil || status != "failed" || !strings.Contains(errText, file) {
		t.Errorf("the apply's row is %q with error %q (%v), want failed, naming %s", status, errText, err, file)
	}
	if after := rows(); after != before {
		t.Errorf("the policies and rules went from\n%s\nto\n%s\nwant them unchanged", before, after)
	}
}

func TestPersonKey(t *testing.T) {
	for by, want := range map[string]string{"": "", "person:jordan.blake": "jordan.blake"} {
		if key, err := personKey(by); err != nil || key != want {
			t.Errorf("personKey(%q) = %q, %v, want %q", by, key, err, want)
		}
	}
	for _, by := range []string{"jordan.blake", "person:", "group:finance-leads"} {
		if _, err := personKey(by); err == nil {
			t.Errorf("personKey(%q) gave no error", by)
		}
	}
}

func TestVersionWarning(t *testing.T) {
	none, same, other := "", "0.6.0", "0.5.0"
	if w := versionWarning(nil, "0.6.0"); w != "" {
		t.Errorf("with no apply before, the warning is %q, want none", w)
	}
	if w := versionWarning(&same, "0.6.0"); w != "" {
		t.Errorf("after the same version, the warning is %q, want none", w)
	}
	for _, previous := range []*string{&none, &other} {
		w := versionWarning(previous, "0.6.0")
		if !strings.Contains(w, "0.6.0") || !strings.Contains(w, *previous) {
			t.Errorf("after %q, the warning is %q, want it to name both versions", *previous, w)
		}
	}
}
