//go:build acceptance

package mcproute

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// Requirement: Only the model and MCP ports are published on a laptop.
func TestOnlyTheModelAndMCPPortsArePublishedOnALaptop(t *testing.T) {
	t.Run("a laptop's ports", func(t *testing.T) {
		service := loadCompose(t, laptopEnvExample, laptopCompose).service(t, "agentgateway")
		var got []string
		for _, port := range list(service["ports"]) {
			got = append(got, portMapping(port))
		}
		slices.Sort(got)
		want := []string{"127.0.0.1:4000->4000", "127.0.0.1:4002->4002"}
		if !slices.Equal(got, want) {
			t.Errorf("agentgateway publishes %q, want exactly %q", got, want)
		}
	})

	t.Run("DAE's ports", func(t *testing.T) {
		service := loadCompose(t, coolifyEnvExample, coolifyCompose).service(t, "agentgateway")
		if !absent(service["ports"]) {
			t.Errorf("agentgateway publishes %v on DAE, want no ports", service["ports"])
		}
	})
}

// portMapping is one entry of a service's ports as host_ip:published->target. It
// reads the long form compose prints, and the short one in case it doesn't.
func portMapping(port any) string {
	if short, ok := port.(string); ok {
		if parts := strings.Split(short, ":"); len(parts) == 3 {
			return parts[0] + ":" + parts[1] + "->" + parts[2]
		}
		return short
	}
	return fmt.Sprintf("%s:%v->%v", text(dig(port, "host_ip")), dig(port, "published"), dig(port, "target"))
}
