//go:build acceptance

package gatewayjwt

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// placeholder is a ${NAME}, or ${NAME:default}, that the realm import fills from
// the environment.
var placeholder = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(?::[^}]*)?\}`)

// keycloak is the Keycloak image compose.yaml pins, run as "a real token" says: it
// imports auro-realm.json with KC_HOSTNAME http://127.0.0.1:8081 and the test's
// secret for the intake agent. Every other placeholder in the realm gets a
// throwaway value.
type keycloak struct {
	*container
	base   string // where this machine reaches it
	secret string
}

func startKeycloak(t *testing.T) *keycloak {
	t.Helper()
	realm := readRepoFile(t, localRealm)
	k := &keycloak{secret: "northwind-intake-secret-" + randomHex(12)}
	env := map[string]string{
		"KC_HOSTNAME":                  "http://127.0.0.1:8081",
		"KEYCLOAK_INTAKE_AGENT_SECRET": k.secret,
	}
	for _, match := range placeholder.FindAllStringSubmatch(string(realm), -1) {
		name := match[1]
		if _, set := env[name]; set || strings.HasPrefix(name, "KC_") {
			continue
		}
		env[name] = "northwind-throwaway-" + randomHex(8)
	}
	k.container = newContainer(t, "Keycloak",
		"--publish", "127.0.0.1::8080",
		"--env-file", writeEnvFile(t, env),
		pinnedImage(t, "keycloak"), "start-dev", "--import-realm")

	// The folder is readable by Keycloak's own user, whatever the umask.
	dir := filepath.Join(t.TempDir(), "import")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatalf("make the import folder: %v", err)
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatalf("open the import folder: %v", err)
	}
	writeFile(t, filepath.Join(dir, "auro-realm.json"), realm)
	k.copyIn(t, dir+"/.", "/opt/keycloak/data/import")

	k.start(t)
	k.base = "http://" + k.published(t, "8080/tcp")
	k.waitForRealm(t)
	return k
}

// waitForRealm waits up to 3 minutes for the auro realm's discovery document.
func (k *keycloak) waitForRealm(t *testing.T) {
	t.Helper()
	started := time.Now()
	for {
		resp, err := send(pollClient, http.MethodGet, k.base+"/realms/auro/.well-known/openid-configuration", nil, nil)
		if err == nil && resp.status == http.StatusOK {
			return
		}
		k.wantRunning(t, "importing the realm")
		if time.Since(started) > 3*time.Minute {
			t.Fatalf("Keycloak didn't serve the auro realm within 3 minutes:\n%s", tail(k.logs()))
		}
		time.Sleep(time.Second)
	}
}

// token asks the realm's token endpoint for a client-credentials token as
// intake-agent, and returns its access token.
func (k *keycloak) token(t *testing.T) string {
	t.Helper()
	resp, err := client.PostForm(k.base+"/realms/auro/protocol/openid-connect/token", url.Values{
		"grant_type":    {"client_credentials"},
		"client_id":     {intakeAgent},
		"client_secret": {k.secret},
	})
	if err != nil {
		t.Fatalf("ask Keycloak for a token: %v", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read Keycloak's token response: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("Keycloak's token endpoint answered %d, want 200:\n%s", resp.StatusCode, data)
	}
	var body struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(data, &body); err != nil || body.AccessToken == "" {
		t.Fatalf("Keycloak's token response holds no access_token (%v)", err)
	}
	return body.AccessToken
}
