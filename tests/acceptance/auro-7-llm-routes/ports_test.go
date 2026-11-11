//go:build acceptance

package llmroutes

import (
	"fmt"
	"testing"
)

// Requirement: Only the model port is reachable.
func TestOnlyTheModelPortIsReachable(t *testing.T) {
	t.Run("a laptop's ports", func(t *testing.T) {
		service := loadCompose(t, laptopEnvExample, laptopCompose).service(t, "agentgateway")
		ports := list(service["ports"])
		if len(ports) != 1 {
			t.Fatalf("agentgateway publishes %d ports, want one, 127.0.0.1:4000 to 4000: %v", len(ports), service["ports"])
		}
		// Compose prints the long form. The short one is read too, in case it doesn't.
		switch port := ports[0].(type) {
		case string:
			if port != "127.0.0.1:4000:4000" {
				t.Errorf("agentgateway publishes %q, want 127.0.0.1:4000 to 4000", port)
			}
		default:
			hostIP := text(dig(port, "host_ip"))
			published := fmt.Sprint(dig(port, "published"))
			target := fmt.Sprint(dig(port, "target"))
			if hostIP != "127.0.0.1" || published != "4000" || target != "4000" {
				t.Errorf("agentgateway publishes %s:%s to %s, want 127.0.0.1:4000 to 4000", hostIP, published, target)
			}
		}
	})
}
