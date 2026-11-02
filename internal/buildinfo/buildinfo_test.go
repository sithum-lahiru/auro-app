package buildinfo

import (
	"strings"
	"testing"
)

func TestString(t *testing.T) {
	got := String("registry")
	if !strings.HasPrefix(got, "registry "+Version+" (") || !strings.HasSuffix(got, ")") {
		t.Fatalf("String() = %q, want name, version and a commit in brackets", got)
	}
	if commit := got[strings.Index(got, "(")+1 : len(got)-1]; len(commit) > 12 {
		t.Fatalf("commit %q is longer than 12 characters", commit)
	}
}
