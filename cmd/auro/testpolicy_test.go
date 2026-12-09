package main

import (
	"bytes"
	"slices"
	"testing"

	"github.com/Type-B-Digital/auro/internal/policy"
)

// A rule two policies share has a row for each, and is named once (ADR-029,
// AURO-74).
func TestUnmatched(t *testing.T) {
	rules := []policy.RuleRow{
		{Key: "staff-use-models", Policy: "northwind-access"},
		{Key: "finance-reads", Policy: "northwind-access"},
		{Key: "finance-reads", Policy: "finance-only"},
		{Key: "model-approval", Policy: "approved-models"},
	}
	got := unmatched(rules, map[string]bool{"staff-use-models": true})
	if want := []string{"finance-reads", "model-approval"}; !slices.Equal(got, want) {
		t.Errorf("unmatched = %q, want %q, each once and sorted", got, want)
	}
	if got := unmatched(rules, map[string]bool{"staff-use-models": true, "finance-reads": true, "model-approval": true}); got != nil {
		t.Errorf("unmatched = %q with every rule matched, want none", got)
	}
}

func TestUsageExitsTwo(t *testing.T) {
	for name, args := range map[string][]string{
		"an unknown flag":     {"test-policy", "--no-such-flag"},
		"two folders":         {"test-policy", "one", "two"},
		"an unknown command":  {"no-such-command"},
		"a folder that isn't": {"test-policy", "no-such-folder"},
	} {
		t.Run(name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := execute(t.Context(), args, func(string) string { return "" }, &stdout, &stderr); code != 2 {
				t.Errorf("auro %q exited %d, want 2\nstdout:\n%s\nstderr:\n%s", args, code, stdout.String(), stderr.String())
			}
		})
	}
}
