//go:build acceptance

package gatewayjwt

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

// Requirement: The intake agent can get a token from Keycloak.
func TestTheIntakeAgentCanGetATokenFromKeycloak(t *testing.T) {
	t.Run("the realm files", func(t *testing.T) {
		var clients []map[string]any
		for _, file := range realmFiles {
			c := realmClient(t, file)
			if c == nil {
				continue
			}
			wantIntakeClient(t, file, c)
			clients = append(clients, c)
		}
		if len(clients) == 2 && !reflect.DeepEqual(clients[0], clients[1]) {
			t.Errorf("the two %s clients differ.\n%s:\n%s\n%s:\n%s",
				intakeAgent, realmFiles[0], asJSON(clients[0]), realmFiles[1], asJSON(clients[1]))
		}
	})

	t.Run("a missing secret", func(t *testing.T) {
		for _, run := range []struct{ envFile, file string }{
			{laptopEnvExample, laptopCompose},
			{coolifyEnvExample, coolifyCompose},
		} {
			r := compose(t, []string{"KEYCLOAK_INTAKE_AGENT_SECRET="},
				"--env-file", run.envFile, "-f", run.file, "config", "-q")
			if !r.failed {
				t.Errorf("%s: want a non-zero exit with KEYCLOAK_INTAKE_AGENT_SECRET empty", run.file)
				continue
			}
			if !strings.Contains(r.stderr, "KEYCLOAK_INTAKE_AGENT_SECRET") {
				t.Errorf("%s: want the error to name KEYCLOAK_INTAKE_AGENT_SECRET, got:\n%s", run.file, r.stderr)
			}
		}
	})

	// The last two scenarios share one Keycloak.
	kc := startKeycloak(t)
	var token string

	t.Run("a real token", func(t *testing.T) {
		token = kc.token(t)
		claims := jwtClaims(t, token)
		if iss := claims["iss"]; iss != laptopIssuer {
			t.Errorf("the token's iss is %v, want %s", iss, laptopIssuer)
		}
		if !audienceHolds(claims["aud"], gatewayAudience) {
			t.Errorf("the token's aud is %v, want it to include %s", claims["aud"], gatewayAudience)
		}
		if azp := claims["azp"]; azp != intakeAgent {
			t.Errorf("the token's azp is %v, want %s", azp, intakeAgent)
		}
	})

	t.Run("a real token through the gateway", func(t *testing.T) {
		if token == "" {
			token = kc.token(t)
		}
		laptop := environment(loadCompose(t, laptopEnvExample, laptopCompose).service(t, "agentgateway"))
		env := map[string]string{"SESSION_KEY": sessionKey}
		for _, name := range jwtVariables {
			value, ok := laptop[name]
			if !ok {
				t.Fatalf("%s's agentgateway sets no %s", laptopCompose, name)
			}
			env[name] = value
		}
		s := newStub(t)
		g := startGateway(t, gatewayRun{
			config: callerCheckConfig(t, s),
			env:    env,
			hosts:  map[string]string{"keycloak": kc.ip(t)},
		})
		if sub := text(jwtClaims(t, token)["sub"]); sub != "" {
			g.sensitive["the Keycloak token's sub"] = sub
		}
		resp := g.chat(t, sayHello("model-x"), token, nil)
		if !g.wantStatus(t, "the Chat Completions request with Keycloak's token", resp, http.StatusOK) {
			return
		}
		lines := g.waitForLines(t, answered(http.StatusOK))
		if len(lines) == 0 {
			t.Fatalf("no log line has http.status 200, so none is the call's:\n%s", tail(g.logs()))
		}
		for _, line := range lines {
			wantField(t, line, "auro.subject", intakeAgent)
		}
	})
}

// realmClient is the one intake-agent client in a realm file, or nil, failing the
// test, when there isn't exactly one.
func realmClient(t *testing.T, file string) map[string]any {
	t.Helper()
	var realm map[string]any
	if err := json.Unmarshal(readRepoFile(t, file), &realm); err != nil {
		t.Fatalf("parse %s: %v", file, err)
	}
	var found []map[string]any
	for _, entry := range list(realm["clients"]) {
		if c, ok := entry.(map[string]any); ok && c["clientId"] == intakeAgent {
			found = append(found, c)
		}
	}
	if len(found) != 1 {
		t.Errorf("%s has %d clients with clientId %s, want one", file, len(found), intakeAgent)
		return nil
	}
	return found[0]
}

// wantIntakeClient wants a confidential client that can use only client
// credentials, with its secret from KEYCLOAK_INTAKE_AGENT_SECRET, and a mapper that
// puts auro-gateway in its access tokens' audience.
func wantIntakeClient(t *testing.T, file string, c map[string]any) {
	t.Helper()
	for _, want := range []struct {
		field string
		value any
	}{
		{"publicClient", false},
		{"serviceAccountsEnabled", true},
		{"standardFlowEnabled", false},
		{"implicitFlowEnabled", false},
		{"directAccessGrantsEnabled", false},
		{"secret", "${KEYCLOAK_INTAKE_AGENT_SECRET}"},
	} {
		if got, ok := c[want.field]; !ok || got != want.value {
			t.Errorf("%s's %s client sets %s %v, want %v", file, intakeAgent, want.field, got, want.value)
		}
	}
	mapped := false
	for _, m := range list(c["protocolMappers"]) {
		if dig(m, "protocolMapper") != "oidc-audience-mapper" ||
			dig(m, "config", "included.custom.audience") != gatewayAudience {
			continue
		}
		if claim := dig(m, "config", "access.token.claim"); claim == "true" || claim == true {
			mapped = true
		}
	}
	if !mapped {
		t.Errorf("%s's %s client has no oidc-audience-mapper that adds %s to the access token, want one",
			file, intakeAgent, gatewayAudience)
	}
}

// audienceHolds reports whether a token's aud, one string or a list, includes want.
func audienceHolds(aud any, want string) bool {
	if s, ok := aud.(string); ok {
		return s == want
	}
	for _, item := range list(aud) {
		if item == want {
			return true
		}
	}
	return false
}

// asJSON is v as indented JSON, for failure messages.
func asJSON(v any) string {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err.Error()
	}
	return string(data)
}
