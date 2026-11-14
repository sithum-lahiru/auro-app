//go:build acceptance

package authorizerserver

import (
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
)

// Requirement: Latency is measured and logged. Each scenario runs its own
// Authorizer on one seeded database, so its stdout holds only what the scenario
// did.
func TestLatencyIsMeasuredAndLogged(t *testing.T) {
	e := newSeededEnv(t)

	t.Run("with the decision", func(t *testing.T) {
		a := e.start(t)
		resp, err := a.decide(t, scene2(t))
		wantCode(t, err, codes.OK)
		id := decisionID(t, resp)

		line := a.waitForEvent("authorizer.decided", func(entry map[string]any) bool {
			return strings.EqualFold(stringAt(entry, "decision_id"), id)
		})
		if line == nil {
			t.Fatalf("stdout holds no JSON line whose msg is authorizer.decided and whose decision_id is %s:\n%s", id, a.tail())
		}
		if _, ok := line["latency_ms"].(float64); !ok {
			t.Errorf("the authorizer.decided line's latency_ms is %v, want a number", line["latency_ms"])
		}
	})

	t.Run("the summary at shutdown", func(t *testing.T) {
		a := e.start(t)
		for i := range 20 {
			_, err := a.decide(t, scene2(t))
			if err != nil {
				t.Fatalf("scene 2 request %d of 20 was not answered: %v", i+1, err)
			}
		}

		code, exited := a.terminate(t, 15*time.Second)
		if !exited {
			t.Fatalf("the Authorizer was still running 15 s after SIGTERM:\n%s", a.tail())
		}
		if code != 0 {
			t.Errorf("the Authorizer exited %d after SIGTERM, want 0:\n%s", code, a.tail())
		}

		// The summary is logged each minute too, so the line wanted is any for the
		// hook that counts all 20.
		var summary map[string]any
		for _, line := range a.events("authorizer.latency") {
			if line["entry_point"] == "hook" && line["count"] == float64(20) {
				summary = line
			}
		}
		if summary == nil {
			t.Fatalf("stdout holds no JSON line whose msg is authorizer.latency with entry_point hook and count 20:\n%s", a.tail())
		}
		p50, ok50 := summary["p50_ms"].(float64)
		p95, ok95 := summary["p95_ms"].(float64)
		highest, okMax := summary["max_ms"].(float64)
		if !ok50 || !ok95 || !okMax {
			t.Fatalf("the summary's p50_ms, p95_ms and max_ms are %v, %v and %v, want three numbers",
				summary["p50_ms"], summary["p95_ms"], summary["max_ms"])
		}
		if p50 > p95 || p95 > highest {
			t.Errorf("the summary's p50_ms, p95_ms and max_ms are %v, %v and %v, want them in that order of size", p50, p95, highest)
		}
	})
}
