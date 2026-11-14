//go:build acceptance

package authorizerserver

import (
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

// Requirement: The rules are built at start and kept fresh.
func TestTheRulesAreBuiltAtStartAndKeptFresh(t *testing.T) {
	t.Run("rules that arrive after it starts", func(t *testing.T) {
		e := newEnv(t)
		a := e.launch(t)
		a.waitServing(t, healthProcess, readyWait)

		// Not the scenario's own check, which "no rules yet" makes: without it, a
		// binary that reports SERVING with no rules would pass this one unseen.
		if got, err := a.healthOf(t, healthDecide); err == nil && got == healthpb.HealthCheckResponse_SERVING {
			t.Fatalf("health for %q is SERVING before the seed is loaded, so this scenario can't show rules arriving", healthDecide)
		}

		e.seed(t)
		a.waitServing(t, healthDecide, 30*time.Second)

		// Only the status is the scenario's. A build that ran between the seed and
		// its four identities would answer scene 2 with another reason.
		_, err := a.decide(t, scene2(t))
		wantCode(t, err, codes.OK)
	})
}
