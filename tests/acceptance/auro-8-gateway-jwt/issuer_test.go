//go:build acceptance

package gatewayjwt

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// agentClaimRule is the authorization rule design.md's config gives every gateway:
// a non-empty agent claim, the one AGENTGATEWAY_AGENT_CLAIM names, with no default
// (decisions 4 and 6). agentgateway expands the variable when it loads the file, so
// the rule reads the deployment's claim as a string literal.
const agentClaimRule = `"${AGENTGATEWAY_AGENT_CLAIM}" in jwt && jwt["${AGENTGATEWAY_AGENT_CLAIM}"] != ""`

// Requirement: Every gateway checks tokens from one configured issuer.
func TestEveryGatewayChecksTokensFromOneConfiguredIssuer(t *testing.T) {
	t.Run("the files set the check", func(t *testing.T) {
		for _, file := range configFiles {
			doc := parseYAML(t, file)
			for _, name := range gatewayNames(t, file, doc) {
				wantTheCheck(t, file+"'s gateways."+name, dig(doc, "gateways", name))
			}
			for _, path := range ownPolicies(doc) {
				t.Errorf("%s sets %s, want jwtAuth and authorization set only on each gateway", file, path)
			}
			walk(doc, nil, func(path []string, value any) {
				if path[len(path)-1] == "preserveToken" && value == true {
					t.Errorf("%s sets %s true, want the token never kept", file, strings.Join(path, "."))
				}
			})
		}
	})
}

// wantTheCheck wants a gateway's jwtAuth strict, with one provider from the three
// variables, and an authorization rule that requires a non-empty agent claim, the
// one AGENTGATEWAY_AGENT_CLAIM names.
func wantTheCheck(t *testing.T, where string, gw any) {
	t.Helper()
	if mode := dig(gw, "jwtAuth", "mode"); mode != "strict" {
		t.Errorf("%s sets jwtAuth.mode %v, want strict", where, mode)
	}
	providers := list(dig(gw, "jwtAuth", "providers"))
	if len(providers) != 1 {
		t.Errorf("%s lists %d jwtAuth providers, want one", where, len(providers))
	}
	for i, p := range providers {
		if issuer := dig(p, "issuer"); issuer != "${AGENTGATEWAY_JWT_ISSUER}" {
			t.Errorf("%s's jwtAuth provider %d has issuer %v, want ${AGENTGATEWAY_JWT_ISSUER}", where, i, issuer)
		}
		audiences := list(dig(p, "audiences"))
		if len(audiences) != 1 || audiences[0] != "${AGENTGATEWAY_JWT_AUDIENCE}" {
			t.Errorf("%s's jwtAuth provider %d has audiences %v, want exactly [${AGENTGATEWAY_JWT_AUDIENCE}]", where, i, dig(p, "audiences"))
		}
		if keys := dig(p, "jwks", "url"); keys != "${AGENTGATEWAY_JWKS_URL}" {
			t.Errorf("%s's jwtAuth provider %d has jwks.url %v, want ${AGENTGATEWAY_JWKS_URL}", where, i, keys)
		}
	}
	required := false
	for _, rule := range list(dig(gw, "authorization", "rules")) {
		if expr := text(dig(rule, "require")); expr != "" && normalCEL(expr) == normalCEL(agentClaimRule) {
			required = true
		}
	}
	if !required {
		t.Errorf("%s has authorization %v, want a rule that requires %s", where, dig(gw, "authorization"), agentClaimRule)
	}
}

// ownPolicies are the paths of every jwtAuth and authorization in a config file
// other than those set directly on a gateway.
func ownPolicies(doc map[string]any) []string {
	var found []string
	walk(doc, nil, func(path []string, _ any) {
		key := path[len(path)-1]
		if key != "jwtAuth" && key != "authorization" {
			return
		}
		if len(path) == 3 && path[0] == "gateways" {
			return
		}
		found = append(found, strings.Join(path, "."))
	})
	return found
}

// normalCEL is a CEL expression without spaces, and with single quotes made double.
func normalCEL(expr string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(expr, "'", `"`)), "")
}

// Requirement: Each deployment trusts its own Keycloak.
func TestEachDeploymentTrustsItsOwnKeycloak(t *testing.T) {
	t.Run("on a laptop", func(t *testing.T) {
		gw := loadCompose(t, laptopEnvExample, laptopCompose).service(t, "agentgateway")
		wantJWTValues(t, laptopCompose, gw, laptopIssuer)
	})

	t.Run("on DAE", func(t *testing.T) {
		gw := loadCompose(t, coolifyEnvExample, coolifyCompose).service(t, "agentgateway")
		wantJWTValues(t, coolifyCompose, gw, daeIssuer(t))
	})

	t.Run("the keys can't be fetched", func(t *testing.T) {
		// Every value the shipped file reads: the gateway's from coolify.env.example,
		// the issuer and audience, and the laptop's claim map, which the shipped file
		// needs too (decision 4). So the only thing that can stop the start is the
		// key set.
		env := laptopClaims.set(daeValues(t))
		env["AGENTGATEWAY_JWT_ISSUER"] = daeIssuer(t)
		env["AGENTGATEWAY_JWT_AUDIENCE"] = gatewayAudience
		// Port 9 on the container's own loopback, where nothing listens.
		env["AGENTGATEWAY_JWKS_URL"] = "http://127.0.0.1:9/realms/auro/protocol/openid-connect/certs"
		c := newContainer(t, "the gateway",
			"--env-file", writeEnvFile(t, env), pinnedImage(t, "agentgateway"), "-f", "/config.yaml")
		path := filepath.Join(t.TempDir(), "config.yaml")
		writeFile(t, path, readRepoFile(t, shippedConfig))
		c.copyIn(t, path, "/config.yaml")
		c.start(t)
		if code := c.exitCode(t, 30*time.Second); code == 0 {
			t.Error("the gateway exited 0 with no key set to fetch, want non-zero")
		}
		if logs := c.logs(); !strings.Contains(logs, "failed to load JWKS") {
			t.Errorf("the gateway's log doesn't hold \"failed to load JWKS\":\n%s", tail(logs))
		}
	})
}

// wantJWTValues wants the gateway service's three JWT values, with issuer and the
// key set URL and audience both compose files share, and the gateway waiting for a
// healthy keycloak.
func wantJWTValues(t *testing.T, file string, gw map[string]any, issuer string) {
	t.Helper()
	env := environment(gw)
	for _, want := range [][2]string{
		{"AGENTGATEWAY_JWT_ISSUER", issuer},
		{"AGENTGATEWAY_JWKS_URL", composeJWKSURL},
		{"AGENTGATEWAY_JWT_AUDIENCE", gatewayAudience},
	} {
		if got, ok := env[want[0]]; !ok || got != want[1] {
			t.Errorf("%s's agentgateway sets %s %q, want %q", file, want[0], got, want[1])
		}
	}
	if condition := dig(gw, "depends_on", "keycloak", "condition"); condition != "service_healthy" {
		t.Errorf("%s's agentgateway waits for keycloak with condition %v, want service_healthy", file, condition)
	}
}
