//go:build acceptance

package mcproute

import (
	"slices"
	"testing"
)

// Requirement: The route has one target, named for the connector.
func TestTheRouteHasOneTargetNamedForTheConnector(t *testing.T) {
	t.Run("the target", func(t *testing.T) {
		for _, file := range configFiles {
			doc := parseYAML(t, file)
			if got := text(dig(doc, "mcp", "statefulMode")); got != "stateless" {
				t.Errorf("%s's mcp.statefulMode is %q, want stateless", file, got)
			}

			targets := list(dig(doc, "mcp", "targets"))
			if len(targets) != 1 {
				t.Errorf("%s's mcp.targets holds %d entries, want one: %v", file, len(targets), dig(doc, "mcp", "targets"))
				continue
			}
			target := targets[0]
			if got := text(dig(target, "name")); got != "case-system" {
				t.Errorf("%s's target is named %q, want case-system", file, got)
			}
			if got := text(dig(target, "mcp", "host")); got != "http://case-system:8090/mcp" {
				t.Errorf("%s's target's mcp.host is %q, want http://case-system:8090/mcp", file, got)
			}
			remove := dig(target, "policies", "requestHeaderModifier", "remove")
			if !slices.Equal(stringList(remove), []string{"x-auro-approval-token"}) {
				t.Errorf("%s's target's policies.requestHeaderModifier.remove is %v, want exactly [x-auro-approval-token]", file, remove)
			}
		}
	})
}
