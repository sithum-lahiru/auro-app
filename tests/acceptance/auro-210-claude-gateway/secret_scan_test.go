//go:build acceptance

package claudegateway

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// secretFinding is one secret the scan found: the file, relative to the repository
// root, the rule that matched, and the line. The matched text is never kept.
type secretFinding struct {
	target string
	rule   string
	line   int
}

// secretScan runs `trivy fs --scanners secret --secret-config trivy-secret.yaml .`
// from the repository root, as CI's secret-scan job does, with --format json so the
// findings can be read by path, and returns every finding.
func secretScan(t *testing.T) []secretFinding {
	t.Helper()
	trivy, err := exec.LookPath("trivy")
	if err != nil {
		t.Fatalf("trivy isn't on the path. .mise.toml pins the version the secret scan runs, so install it, with mise install, and run the tests again: %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, trivy, "fs", "--scanners", "secret", "--secret-config", secretConfig, "--format", "json", ".")
	cmd.Dir = repoRoot(t)
	cmd.Env = os.Environ()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		// stdout isn't printed: its findings hold the matched text.
		t.Fatalf("trivy fs --scanners secret failed: %v\n%s", err, tail(stderr.String()))
	}

	var report struct {
		Results []struct {
			Target  string `json:"Target"`
			Secrets []struct {
				RuleID    string `json:"RuleID"`
				StartLine int    `json:"StartLine"`
			} `json:"Secrets"`
		} `json:"Results"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("trivy's report isn't the JSON --format json writes: %v", err)
	}
	var findings []secretFinding
	for _, r := range report.Results {
		target := strings.TrimPrefix(filepath.ToSlash(r.Target), "./")
		for _, s := range r.Secrets {
			findings = append(findings, secretFinding{target: target, rule: s.RuleID, line: s.StartLine})
		}
	}
	return findings
}
