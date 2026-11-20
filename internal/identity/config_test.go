package identity

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const northwindFile = `login: northwind
issuers:
  northwind:
    url: %s
    client_id: auro-registry
    scopes: [openid, profile]
    credential: { kind: secret, env: NORTHWIND_SECRET }
    claims: { subject: sub, name: name, roles: roles, groups: groups }
`

const testSecret = "northwind-test-secret-value"

func issuerFile(url string) string { return fmt.Sprintf(northwindFile, url) }

func writeFile(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "issuers.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func getenv(vars map[string]string) func(string) string {
	return func(name string) string { return vars[name] }
}

// fixedSource answers with a fixed assertion, or fails with err, and remembers the
// env it was built with.
type fixedSource struct {
	env       string
	assertion string
	err       error
}

func (s fixedSource) Assertion(context.Context) (string, error) { return s.assertion, s.err }

// testSources is a binary with one source, northwind_vm.
var testSources = Sources{
	"northwind_vm": func(env string) AssertionSource { return fixedSource{env: env, assertion: "northwind-assertion"} },
}

func TestTheFilesInConfig(t *testing.T) {
	t.Run("the example file stays valid", func(t *testing.T) {
		c, err := Load("../../config/identity/issuers.example.yaml")
		if err != nil {
			t.Fatal(err)
		}
		if got := c.issuers["entra"].Claims.Subject; got != "oid" {
			t.Errorf("the Entra block's subject claim is %q, want oid", got)
		}
		if got := c.issuers["entra"].Credential; got.Kind != kindAssertion || got.Source != "azure_vm" {
			t.Errorf("the Entra block's credential is %+v, want an azure_vm assertion", got)
		}
		if got := c.issuers["entra"]; got.Claims.LogoutHint != "login_hint" || got.IDTokenHint {
			t.Errorf("the Entra block names logout hint %q and id_token_hint %v, want login_hint and false",
				got.Claims.LogoutHint, got.IDTokenHint)
		}
		if !c.issuers["keycloak"].IDTokenHint {
			t.Error("the Keycloak block doesn't set id_token_hint")
		}
	})

	t.Run("the Entra file in the image stays valid", func(t *testing.T) {
		const path = "../../config/identity/issuers.entra.yaml"
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		// A GUID would be a tenant or client ID, which only the env may hold.
		if id := regexp.MustCompile(`(?i)[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`).Find(raw); id != nil {
			t.Errorf("the file holds an ID, %s", id)
		}
		if bytes.Contains(raw, []byte("secret")) {
			t.Error("the file mentions a secret")
		}
		c, err := Load(path)
		if err != nil {
			t.Fatal(err)
		}
		if c.login != "entra" {
			t.Errorf("login is %q, want entra", c.login)
		}
		var built []string
		sources := Sources{"azure_vm": func(env string) AssertionSource {
			built = append(built, env)
			return fixedSource{env: env}
		}}
		err = c.Check(getenv(map[string]string{
			"ENTRA_TENANT_ID":                 "00000000-0000-4000-8000-0000000000e1",
			"ENTRA_CONSOLE_CLIENT_ID":         "00000000-0000-4000-8000-0000000000e2",
			"AURO_CONSOLE_IDENTITY_CLIENT_ID": "00000000-0000-4000-8000-0000000000e3",
		}), sources)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(built, []string{"00000000-0000-4000-8000-0000000000e3"}) {
			t.Errorf("azure_vm was built with %q, want the identity's client ID once", built)
		}
		if got := c.issuers["entra"].clientID; got != "00000000-0000-4000-8000-0000000000e2" {
			t.Errorf("the client ID expands to %s, want the console app's", got)
		}
	})

	t.Run("the laptop and DAE file", func(t *testing.T) {
		c, err := Load("../../config/identity/issuers.yaml")
		if err != nil {
			t.Fatal(err)
		}
		err = c.Check(getenv(map[string]string{
			"KEYCLOAK_PUBLIC_URL":         "http://127.0.0.1:8081",
			"KEYCLOAK_AURO_CLIENT_SECRET": testSecret,
		}), nil)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := c.issuers["keycloak"].url, "http://127.0.0.1:8081/realms/auro"; got != want {
			t.Errorf("the issuer is %s, want %s", got, want)
		}
		if _, err := c.LoginIssuer("http://127.0.0.1:8080/auth/callback"); err != nil {
			t.Error(err)
		}
	})
}

func TestLoad(t *testing.T) {
	good := issuerFile("https://auth.northwind.test/realms/auro")
	if _, err := Load(writeFile(t, good)); err != nil {
		t.Fatalf("the good file: %v", err)
	}
	for _, c := range []struct{ name, file, want string }{
		{"an unknown field at the top", good + "default_issuer: northwind\n", "default_issuer"},
		{"an unknown field in an issuer", strings.Replace(good, "    client_id:", "    client_secret: inline\n    client_id:", 1), "client_secret"},
		{"an unknown field in the claims", strings.Replace(good, "groups: groups }", "groups: groups, email: email }", 1), "email"},
		{"no login", strings.Replace(good, "login: northwind\n", "", 1), "login"},
		{"a login that names no issuer", strings.Replace(good, "login: northwind", "login: elsewhere", 1), "elsewhere"},
		{"no url", strings.Replace(good, "    url: https://auth.northwind.test/realms/auro\n", "", 1), "url"},
		{"no openid scope", strings.Replace(good, "[openid, profile]", "[profile]", 1), "openid"},
		{"no subject claim", strings.Replace(good, "subject: sub, ", "", 1), "subject"},
		{"an unknown credential kind", strings.Replace(good, "kind: secret", "kind: certificate", 1), "certificate"},
		{"a secret with no env", strings.Replace(good, ", env: NORTHWIND_SECRET", "", 1), "env"},
		{"a secret with a source", strings.Replace(good, "kind: secret,", "kind: secret, source: azure_vm,", 1), "credential.source"},
		{"an assertion with no source", strings.Replace(good, "kind: secret, env: NORTHWIND_SECRET", "kind: assertion, env: NORTHWIND_ID", 1), "credential.source"},
		{"a bare assertion", strings.Replace(good, "kind: secret, env: NORTHWIND_SECRET", "kind: assertion", 1), "credential.source"},
		{"an assertion with no env", strings.Replace(good, "kind: secret, env: NORTHWIND_SECRET", "kind: assertion, source: azure_vm", 1), "credential.env"},
		{"an empty file", "", "empty"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if c.file == good {
				t.Fatal("test bug: the file is unchanged")
			}
			_, err := Load(writeFile(t, c.file))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("Load: %v, want an error naming %s", err, c.want)
			}
		})
	}
}

func TestCheck(t *testing.T) {
	check := func(t *testing.T, file string, vars map[string]string) (Config, error) {
		t.Helper()
		c, err := Load(writeFile(t, file))
		if err != nil {
			t.Fatal(err)
		}
		err = c.Check(getenv(vars), testSources)
		if err != nil && strings.Contains(err.Error(), testSecret) {
			t.Errorf("the error holds the secret: %v", err)
		}
		return c, err
	}
	refused := func(t *testing.T, err error, want string) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("Check: %v, want an error naming %s", err, want)
		}
	}

	t.Run("a name in the url", func(t *testing.T) {
		file := issuerFile("${NORTHWIND_ORIGIN}/realms/auro")
		c, err := check(t, file, map[string]string{"NORTHWIND_ORIGIN": "https://auth.northwind.test", "NORTHWIND_SECRET": testSecret})
		if err != nil {
			t.Fatal(err)
		}
		if got, want := c.issuers["northwind"].url, "https://auth.northwind.test/realms/auro"; got != want {
			t.Errorf("the url expands to %s, want %s", got, want)
		}
		_, err = check(t, file, map[string]string{"NORTHWIND_SECRET": testSecret})
		refused(t, err, "NORTHWIND_ORIGIN")
		_, err = check(t, file, map[string]string{"NORTHWIND_ORIGIN": "", "NORTHWIND_SECRET": testSecret})
		refused(t, err, "NORTHWIND_ORIGIN")
	})

	t.Run("plain HTTP only on this machine", func(t *testing.T) {
		for _, c := range []struct {
			url  string
			good bool
		}{
			{"https://auth.northwind.test/realms/auro", true},
			{"http://127.0.0.1:8081/realms/auro", true},
			{"http://localhost:8081/realms/auro", true},
			{"http://keycloak.northwind.test/realms/auro", false},
			{"ftp://auth.northwind.test/realms/auro", false},
			{"/realms/auro", false},
		} {
			t.Run(c.url, func(t *testing.T) {
				_, err := check(t, issuerFile(c.url), map[string]string{"NORTHWIND_SECRET": testSecret})
				if c.good && err != nil {
					t.Fatal(err)
				}
				if !c.good {
					refused(t, err, "url")
				}
			})
		}
	})

	t.Run("a missing secret", func(t *testing.T) {
		file := issuerFile("https://auth.northwind.test/realms/auro")
		_, err := check(t, file, map[string]string{})
		refused(t, err, "NORTHWIND_SECRET")
		_, err = check(t, file, map[string]string{"NORTHWIND_SECRET": ""})
		refused(t, err, "NORTHWIND_SECRET")
	})

	t.Run("a name in the client_id", func(t *testing.T) {
		file := strings.Replace(issuerFile("https://auth.northwind.test/realms/auro"), "client_id: auro-registry", "client_id: ${NORTHWIND_CLIENT}", 1)
		c, err := check(t, file, map[string]string{"NORTHWIND_CLIENT": "northwind-console", "NORTHWIND_SECRET": testSecret})
		if err != nil {
			t.Fatal(err)
		}
		if got := c.issuers["northwind"].clientID; got != "northwind-console" {
			t.Errorf("the client_id expands to %s, want northwind-console", got)
		}
		_, err = check(t, file, map[string]string{"NORTHWIND_SECRET": testSecret})
		refused(t, err, "NORTHWIND_CLIENT")
		_, err = check(t, file, map[string]string{"NORTHWIND_CLIENT": "", "NORTHWIND_SECRET": testSecret})
		refused(t, err, "NORTHWIND_CLIENT")
	})

	t.Run("an assertion", func(t *testing.T) {
		entra := func(source string) string {
			return "  entra:\n    url: https://login.northwind.test/tenant/v2.0\n    client_id: auro-registry\n" +
				"    scopes: [openid]\n    credential: { kind: assertion, source: " + source + ", env: NORTHWIND_ID }\n    claims: { subject: oid }\n"
		}
		beside := issuerFile("https://auth.northwind.test/realms/auro") + entra("northwind_vm")
		login := strings.Replace(beside, "login: northwind", "login: entra", 1)

		t.Run("beside the login issuer, needing no env", func(t *testing.T) {
			c, err := check(t, beside, map[string]string{"NORTHWIND_SECRET": testSecret})
			if err != nil {
				t.Fatal(err)
			}
			if c.issuers["entra"].assertion != nil {
				t.Error("a source was built for an issuer no one signs in with")
			}
		})
		t.Run("as the login issuer", func(t *testing.T) {
			c, err := check(t, login, map[string]string{"NORTHWIND_SECRET": testSecret, "NORTHWIND_ID": "northwind-identity"})
			if err != nil {
				t.Fatal(err)
			}
			src, ok := c.issuers["entra"].assertion.(fixedSource)
			if !ok || src.env != "northwind-identity" {
				t.Errorf("the login issuer's source is %#v, want northwind_vm built with NORTHWIND_ID's value", c.issuers["entra"].assertion)
			}
			iss, err := c.LoginIssuer(testRedirect)
			if err != nil {
				t.Fatal(err)
			}
			if iss.assertion == nil || iss.secret != "" {
				t.Error("the login issuer doesn't hold the source alone")
			}
		})
		t.Run("with no identity", func(t *testing.T) {
			_, err := check(t, login, map[string]string{"NORTHWIND_SECRET": testSecret})
			refused(t, err, "NORTHWIND_ID")
			_, err = check(t, login, map[string]string{"NORTHWIND_SECRET": testSecret, "NORTHWIND_ID": ""})
			refused(t, err, "NORTHWIND_ID")
		})
		t.Run("from a source this binary doesn't have", func(t *testing.T) {
			for _, file := range []string{
				strings.Replace(beside, "northwind_vm", "northwind_cluster", 1),
				strings.Replace(login, "northwind_vm", "northwind_cluster", 1),
			} {
				_, err := check(t, file, map[string]string{"NORTHWIND_SECRET": testSecret, "NORTHWIND_ID": "northwind-identity"})
				refused(t, err, "credential.source")
				refused(t, err, "northwind_cluster")
			}
		})
	})

	t.Run("LoginIssuer needs Check", func(t *testing.T) {
		c, err := Load(writeFile(t, issuerFile("https://auth.northwind.test/realms/auro")))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.LoginIssuer("https://auro.northwind.test/auth/callback"); err == nil {
			t.Error("LoginIssuer before Check succeeded")
		}
	})
}
