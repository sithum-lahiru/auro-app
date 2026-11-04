package identity

import (
	"fmt"
	"os"
	"path/filepath"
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

func TestTheFilesInConfig(t *testing.T) {
	t.Run("the example file stays valid", func(t *testing.T) {
		c, err := Load("../../config/identity/issuers.example.yaml")
		if err != nil {
			t.Fatal(err)
		}
		if got := c.issuers["entra"].Claims.Subject; got != "oid" {
			t.Errorf("the Entra block's subject claim is %q, want oid", got)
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
		}))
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
		err = c.Check(getenv(vars))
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

	t.Run("an assertion", func(t *testing.T) {
		entra := "  entra:\n    url: https://login.northwind.test/tenant/v2.0\n    client_id: auro-registry\n" +
			"    scopes: [openid]\n    credential: { kind: assertion }\n    claims: { subject: oid }\n"
		both := issuerFile("https://auth.northwind.test/realms/auro") + entra
		if _, err := check(t, both, map[string]string{"NORTHWIND_SECRET": testSecret}); err != nil {
			t.Errorf("an assertion issuer beside the login issuer: %v", err)
		}
		_, err := check(t, strings.Replace(both, "login: northwind", "login: entra", 1), map[string]string{"NORTHWIND_SECRET": testSecret})
		refused(t, err, "assertion")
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
