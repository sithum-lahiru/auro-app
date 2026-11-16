package api

import (
	"slices"
	"strings"
	"testing"
)

// The mux sends connectPath and what's under it to Connect's gate, and every other
// API path to the session's. So every operation tagged Connect must live there,
// and nothing else may.
func TestConnectsOperationsAreUnderItsGate(t *testing.T) {
	var n int
	for path, item := range embeddedContract().Paths.Map() {
		under := path == connectPath || strings.HasPrefix(path, connectPath+"/")
		for method, op := range item.Operations() {
			if tagged := slices.Contains(op.Tags, "Connect"); tagged != under {
				t.Errorf("%s %s: tagged Connect %v, but under %s %v", method, path, tagged, connectPath, under)
			}
			if under {
				n++
			}
		}
	}
	if n != 5 {
		t.Errorf("%d operations under %s, want Connect's 5", n, connectPath)
	}
}
