//go:build acceptance

package uatgateway

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// claimMap is the three claim names a deployment sets for the one issuer it trusts
// (AURO-8, decision 4).
type claimMap struct{ agent, person, delegation string }

var (
	keycloakClaims = claimMap{agent: "azp", person: "sub", delegation: "sid"}
	entraClaims    = claimMap{agent: "azp", person: "oid", delegation: "scp"}
)

// wantEnv wants a service's environment to hold name with the value want.
func wantEnv(t *testing.T, where string, env map[string]string, name, want string) {
	t.Helper()
	got, ok := env[name]
	switch {
	case !ok:
		t.Errorf("%s sets no %s, want %q", where, name, want)
	case got != want:
		t.Errorf("%s sets %s %q, want %q", where, name, got, want)
	}
}

func wantClaims(t *testing.T, envFile, file string, want claimMap) {
	t.Helper()
	env := environment(loadCompose(t, envFile, file).service(t, "agentgateway"))
	where := file + "'s agentgateway"
	wantEnv(t, where, env, "AGENTGATEWAY_AGENT_CLAIM", want.agent)
	wantEnv(t, where, env, "AGENTGATEWAY_PERSON_CLAIM", want.person)
	wantEnv(t, where, env, "AGENTGATEWAY_DELEGATION_CLAIM", want.delegation)
}

// gateway-auth: UAT trusts the demo tenant.
//
// The other requirement this change adds to gateway-auth, "The demo tenant's tokens
// pass the same check", is five walkthroughs in the demo tenant, which people run
// on a laptop (tasks 1.1 to 1.3), so it has no test here.
func TestUATTrustsTheDemoTenant(t *testing.T) {
	t.Run("on UAT", func(t *testing.T) {
		agw := loadCompose(t, uatEnv, uatCompose).service(t, "agentgateway")
		tenant := exampleValue(t, uatEnv, "ENTRA_TENANT_ID")
		audience := exampleValue(t, uatEnv, "ENTRA_GATEWAY_CLIENT_ID")

		env := environment(agw)
		where := uatCompose + "'s agentgateway"
		wantEnv(t, where, env, "AGENTGATEWAY_JWT_ISSUER", "https://login.microsoftonline.com/"+tenant+"/v2.0")
		wantEnv(t, where, env, "AGENTGATEWAY_JWKS_URL", "https://login.microsoftonline.com/"+tenant+"/discovery/v2.0/keys")
		wantEnv(t, where, env, "AGENTGATEWAY_JWT_AUDIENCE", audience)
		if dependsOn(agw, "keycloak") {
			t.Errorf("%s depends on keycloak, which UAT doesn't run: %v", where, agw["depends_on"])
		}
	})

	t.Run("a missing gateway app", func(t *testing.T) {
		const name = "ENTRA_GATEWAY_CLIENT_ID"
		// The same command as "on UAT", with the value emptied in the environment,
		// which overrides the env file's.
		r := compose(t, []string{name + "="}, "--env-file", uatEnv, "-f", uatCompose, "config", "--format", "json")
		if !r.failed() {
			t.Fatalf("want a non-zero exit with %s empty, got exit 0", name)
		}
		if !strings.Contains(r.output(), name) {
			t.Errorf("want the error to name %s, got:\n%s", name, r.output())
		}
	})
}

// gateway-auth: Each deployment names its issuer's claims. The first two scenarios
// are AURO-8's, unchanged, and run again here because only this change's suite
// runs on its final PR.
func TestEachDeploymentNamesItsIssuersClaims(t *testing.T) {
	t.Run("Keycloak's names", func(t *testing.T) {
		wantClaims(t, laptopEnv, laptopCompose, keycloakClaims)
		wantClaims(t, daeEnv, daeCompose, keycloakClaims)
	})

	t.Run("a missing name", func(t *testing.T) {
		image := pinnedGatewayImage(t)

		// Every value config.yaml reads but the person claim's name: the gateway's
		// values from coolify.env.example, with a session key of the test's own; the
		// three JWT values at a key server, so the key set loads; and Keycloak's agent
		// and delegation claim names. So the only thing missing is
		// AGENTGATEWAY_PERSON_CLAIM.
		k := newKeyServer(t)
		example := envExample(t, daeEnv)
		env := map[string]string{}
		for _, name := range daeGatewayValues {
			value, ok := example[name]
			if !ok {
				t.Fatalf("%s has no %s", daeEnv, name)
			}
			if name == "AGENTGATEWAY_SESSION_KEY" {
				// Compose passes it as SESSION_KEY, 64 hex characters.
				name, value = "SESSION_KEY", randomHex(32)
			}
			env[name] = value
		}
		env["AGENTGATEWAY_JWT_ISSUER"] = k.issuer
		env["AGENTGATEWAY_JWT_AUDIENCE"] = "auro-gateway"
		env["AGENTGATEWAY_JWKS_URL"] = k.jwksURL
		env["AGENTGATEWAY_AGENT_CLAIM"] = keycloakClaims.agent
		env["AGENTGATEWAY_DELEGATION_CLAIM"] = keycloakClaims.delegation

		c := newContainer(t, "the gateway",
			"--add-host", "host.docker.internal:host-gateway",
			"--env-file", writeEnvFile(t, env), image, "-f", "/config.yaml")
		// Anyone may read it, because the image runs as a user of its own and docker
		// cp keeps the mode.
		path := filepath.Join(t.TempDir(), "config.yaml")
		if err := os.WriteFile(path, []byte(readRepoFile(t, shippedConfig)), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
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

	t.Run("Entra's names", func(t *testing.T) {
		wantClaims(t, uatEnv, uatCompose, entraClaims)
	})
}
