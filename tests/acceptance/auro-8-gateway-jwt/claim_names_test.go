//go:build acceptance

package gatewayjwt

import (
	"maps"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Requirement: Each deployment names its issuer's claims.
func TestEachDeploymentNamesItsIssuersClaims(t *testing.T) {
	t.Run("Keycloak's names", func(t *testing.T) {
		// Keycloak's names, as design.md's decision 4 gives them for laptops and DAE.
		want := [][2]string{
			{"AGENTGATEWAY_AGENT_CLAIM", "azp"},
			{"AGENTGATEWAY_PERSON_CLAIM", "sub"},
			{"AGENTGATEWAY_DELEGATION_CLAIM", "sid"},
		}
		for _, run := range []struct{ envFile, file string }{
			{laptopEnvExample, laptopCompose},
			{coolifyEnvExample, coolifyCompose},
		} {
			env := environment(loadCompose(t, run.envFile, run.file).service(t, "agentgateway"))
			for _, w := range want {
				got, ok := env[w[0]]
				switch {
				case !ok:
					t.Errorf("%s's agentgateway sets no %s, want %q", run.file, w[0], w[1])
				case got != w[1]:
					t.Errorf("%s's agentgateway sets %s %q, want %q", run.file, w[0], got, w[1])
				}
			}
		}
	})

	t.Run("a missing name", func(t *testing.T) {
		// Every value config.yaml reads but the person claim's name: the gateway's
		// values from coolify.env.example, as "the keys can't be fetched" starts it;
		// the three JWT values at the key server, so the key set loads; and the
		// laptop's agent and delegation claim names. So the only thing missing is
		// AGENTGATEWAY_PERSON_CLAIM.
		k := newKeyServer(t)
		env := daeValues(t)
		maps.Copy(env, jwtEnv(k))
		delete(env, "AGENTGATEWAY_PERSON_CLAIM")

		c := newContainer(t, "the gateway",
			"--add-host", "host.docker.internal:host-gateway",
			"--env-file", writeEnvFile(t, env), pinnedImage(t, "agentgateway"), "-f", "/config.yaml")
		path := filepath.Join(t.TempDir(), "config.yaml")
		writeFile(t, path, readRepoFile(t, shippedConfig))
		c.copyIn(t, path, "/config.yaml")
		c.start(t)

		// exitCode fails the test if the gateway is still running after 30 s.
		if code := c.exitCode(t, 30*time.Second); code == 0 {
			t.Error("the gateway exited 0 without AGENTGATEWAY_PERSON_CLAIM, want non-zero")
		}
		if logs := c.logs(); !strings.Contains(logs, "AGENTGATEWAY_PERSON_CLAIM") {
			t.Errorf("the gateway's log doesn't name AGENTGATEWAY_PERSON_CLAIM:\n%s", tail(logs))
		}
	})
}
