//go:build acceptance

package agentdelegation

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// Requirement (gateway-auth, modified): The intake agent can get a token from
// Keycloak. Only "the device grant" and "a real device authorization" are this
// suite's; AURO-8's suite keeps the others.
func TestTheIntakeAgentCanGetATokenFromKeycloak(t *testing.T) {
	t.Run("the device grant", func(t *testing.T) {
		for _, file := range realmFiles {
			c := intakeClient(t, file)
			if c == nil {
				continue
			}
			attributes, ok := c["attributes"].(map[string]any)
			if !ok {
				t.Errorf("%s's intake-agent client has no attributes mapping", file)
				continue
			}
			if got := attributes["oauth2.device.authorization.grant.enabled"]; got != "true" {
				t.Errorf("%s's intake-agent client sets oauth2.device.authorization.grant.enabled %#v, want \"true\"", file, got)
			}
			for _, name := range slices.Sorted(maps.Keys(attributes)) {
				if name == "oauth2.device.authorization.grant.enabled" {
					continue
				}
				if (strings.Contains(name, "grant") || strings.Contains(name, "token.exchange")) && attributes[name] == "true" {
					t.Errorf("%s's intake-agent client sets %s \"true\", want no other grant or token exchange turned on", file, name)
				}
			}
		}
	})

	t.Run("a real device authorization", func(t *testing.T) {
		kc := startKeycloak(t)
		resp, body := postForm(t, kc.base+"/realms/auro/protocol/openid-connect/auth/device", url.Values{
			"client_id":     {keyIntakeAgent},
			"client_secret": {kc.secret},
		})
		if resp != http.StatusOK {
			t.Fatalf("the device endpoint answered HTTP %d, want 200:\n%s", resp, tail(string(body)))
		}
		answer, _ := decodeJSON(body).(map[string]any)
		for _, field := range []string{"device_code", "user_code", "verification_uri"} {
			if text(answer[field]) == "" {
				t.Errorf("the device endpoint's answer has no %s", field)
			}
		}
		deviceCode := text(answer["device_code"])
		if deviceCode == "" {
			return
		}
		_, body = postForm(t, kc.base+"/realms/auro/protocol/openid-connect/token", url.Values{
			"grant_type":    {"urn:ietf:params:oauth:grant-type:device_code"},
			"device_code":   {deviceCode},
			"client_id":     {keyIntakeAgent},
			"client_secret": {kc.secret},
		})
		if got := text(dig(decodeJSON(body), "error")); got != "authorization_pending" {
			t.Errorf("the token endpoint answered the device code with error %q, want authorization_pending", got)
		}
	})
}

// intakeClient is the one intake-agent client in a realm file, or nil, failing the
// test, when there isn't exactly one.
func intakeClient(t *testing.T, file string) map[string]any {
	t.Helper()
	var realm map[string]any
	if err := json.Unmarshal(readRepoFile(t, file), &realm); err != nil {
		t.Fatalf("parse %s: %v", file, err)
	}
	var found []map[string]any
	for _, entry := range list(realm["clients"]) {
		if c, ok := entry.(map[string]any); ok && c["clientId"] == keyIntakeAgent {
			found = append(found, c)
		}
	}
	if len(found) != 1 {
		t.Errorf("%s has %d clients with clientId %s, want one", file, len(found), keyIntakeAgent)
		return nil
	}
	return found[0]
}

// postForm posts form, and returns the status and body. The body is never logged
// whole on success, since it can hold a token.
func postForm(t *testing.T, address string, form url.Values) (int, []byte) {
	t.Helper()
	resp, err := client.PostForm(address, form)
	if err != nil {
		t.Fatalf("POST %s: %v", address, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read the answer to POST %s: %v", address, err)
	}
	return resp.StatusCode, data
}

// placeholder is a ${NAME}, or ${NAME:default}, that the realm import fills.
var placeholder = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(?::[^}]*)?\}`)

type keycloak struct {
	base   string
	secret string
}

// startKeycloak runs the Keycloak image compose.yaml pins, importing
// auro-realm.json with KC_HOSTNAME http://127.0.0.1:8081 and the test's secret,
// as AURO-8's "a real token" does. Every other placeholder gets a throwaway value.
// It's removed when the test ends.
func startKeycloak(t *testing.T) *keycloak {
	t.Helper()
	laptop := loadCompose(t, laptopEnvExample, laptopCompose)
	image := ensureImage(t, text(laptop.service(t, "keycloak")["image"]))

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
	dir := t.TempDir()
	var lines strings.Builder
	for _, name := range slices.Sorted(maps.Keys(env)) {
		fmt.Fprintf(&lines, "%s=%s\n", name, env[name])
	}
	envFile := filepath.Join(dir, "keycloak.env")
	writeFile(t, envFile, []byte(lines.String()))

	id := lastLine(mustDocker(t, "create", "--label", testLabel, "--publish", "127.0.0.1::8080",
		"--env-file", envFile, image, "start-dev", "--import-realm"))
	t.Cleanup(func() { detached("rm", "--force", "--volumes", id) })

	importDir := filepath.Join(dir, "import")
	if err := os.Mkdir(importDir, 0o755); err != nil {
		t.Fatalf("make the import folder: %v", err)
	}
	if err := os.Chmod(importDir, 0o755); err != nil {
		t.Fatalf("open the import folder: %v", err)
	}
	writeFile(t, filepath.Join(importDir, "auro-realm.json"), realm)
	mustDocker(t, "cp", importDir+"/.", id+":/opt/keycloak/data/import")
	mustDocker(t, "start", id)

	k.base = "http://" + hostPort(t, id, "8080")
	started := time.Now()
	for {
		req, _ := http.NewRequest(http.MethodGet, k.base+"/realms/auro/.well-known/openid-configuration", nil)
		if resp, err := pollClient.Do(req); err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return k
			}
		}
		if state := strings.TrimSpace(docker(t, "inspect", "--format", "{{.State.Status}}", id).stdout); state != "running" {
			t.Fatalf("Keycloak is %s while importing the realm:\n%s", state, tail(containerLogs(id)))
		}
		if time.Since(started) > 3*time.Minute {
			t.Fatalf("Keycloak didn't serve the auro realm within 3 minutes:\n%s", tail(containerLogs(id)))
		}
		time.Sleep(time.Second)
	}
}
