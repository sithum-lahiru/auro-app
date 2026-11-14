//go:build acceptance

package authorizerserver

import (
	"testing"
	"time"
)

// Requirement: The binary reports its own health.
//
// A check against a running Authorizer gets that Authorizer's whole environment,
// ADDR and DATABASE_URL, as the container's own healthcheck does. design.md says
// a missing DATABASE_URL stops the binary, and doesn't say whether a check reads
// it, so a check may or may not.
func TestTheBinaryReportsItsOwnHealth(t *testing.T) {
	t.Run("serving, with rules", func(t *testing.T) {
		e := newSeededEnv(t)
		a := e.start(t)

		for _, flag := range []string{"-healthcheck", "-readycheck"} {
			if got := runToExit(t, checkWait, a.vars, flag); got.code != 0 {
				t.Errorf("authorizer %s exited %d against an Authorizer that serves and holds rules, want 0:\n%s%s",
					flag, got.code, got.stdout, got.stderr)
			}
		}
	})

	t.Run("serving, without rules", func(t *testing.T) {
		// "Started 3 seconds ago" is the scenario's given, as in "no rules yet".
		e := newEnv(t)
		a := e.launch(t)
		a.waitServing(t, healthProcess, readyWait)
		a.waitSinceStart(3 * time.Second)

		if got := runToExit(t, checkWait, a.vars, "-healthcheck"); got.code != 0 {
			t.Errorf("authorizer -healthcheck exited %d against an Authorizer that serves, want 0:\n%s%s",
				got.code, got.stdout, got.stderr)
		}
		if got := runToExit(t, checkWait, a.vars, "-readycheck"); got.code == 0 {
			t.Error("authorizer -readycheck exited 0 against an Authorizer with no rules, want a non-zero exit")
		}
	})

	t.Run("nothing listening", func(t *testing.T) {
		got := runToExit(t, 5*time.Second, map[string]string{"ADDR": freeAddr(t)}, "-healthcheck")
		if got.code == 0 {
			t.Error("authorizer -healthcheck exited 0 with nothing listening on ADDR, want a non-zero exit")
		}
	})
}
