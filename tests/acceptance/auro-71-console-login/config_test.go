//go:build acceptance

package consolelogin

import (
	"strings"
	"testing"
)

// Requirement: Configuration fails closed. "the example file stays valid" is a unit
// test, so it is not here.
func TestConfigurationFailsClosed(t *testing.T) {
	e := newEnv(t)

	// complete is a configuration the registry serves with. Each scenario takes one
	// thing out of it, so that thing is the only reason the binary stops.
	complete := func(t *testing.T) map[string]string {
		t.Helper()
		return e.vars(t, e.issuer, defaultClaims, "")
	}
	wantServes := func(t *testing.T, vars map[string]string) {
		t.Helper()
		r := launch(t, vars)
		r.waitHealthy(t)
		r.stop()
	}
	refused := func(t *testing.T, vars map[string]string) string {
		t.Helper()
		code, out := runToExit(t, vars)
		if code == 0 {
			t.Fatalf("the registry exited 0, want a non-zero exit:\n%s", out)
		}
		return out
	}
	wantNamed := func(t *testing.T, out, name string) {
		t.Helper()
		if !strings.Contains(out, name) {
			t.Fatalf("the output does not name %s:\n%s", name, out)
		}
	}
	withFile := func(t *testing.T, body string) map[string]string {
		t.Helper()
		vars := complete(t)
		vars["AURO_ISSUERS_FILE"] = writeIssuerFile(t, body)
		return vars
	}

	t.Run("a missing value", func(t *testing.T) {
		wantServes(t, complete(t))
		for _, name := range []string{"AURO_PUBLIC_URL", "AURO_ISSUERS_FILE", "DATABASE_URL"} {
			t.Run(name, func(t *testing.T) {
				vars := complete(t)
				delete(vars, name)
				wantNamed(t, refused(t, vars), name)
			})
		}
	})

	t.Run("other modes need none of it", func(t *testing.T) {
		if code, out := runToExit(t, map[string]string{}, "-version"); code != 0 {
			t.Errorf("registry -version with no env exited %d:\n%s", code, out)
		}
		migrateOnly := map[string]string{"AURO_MIGRATE_DATABASE_URL": e.db.URL}
		if code, out := runToExit(t, migrateOnly, "-migrate"); code != 0 {
			t.Errorf("registry -migrate with only AURO_MIGRATE_DATABASE_URL exited %d:\n%s", code, out)
		}
	})

	t.Run("an unknown field", func(t *testing.T) {
		good := issuerYAML(e.issuer.url, defaultClaims)
		for _, c := range []struct{ where, field, file string }{
			{"at the top", "default_issuer", good + "default_issuer: northwind\n"},
			{"in an issuer", "client_secret", strings.Replace(good,
				"    client_id:", "    client_secret: northwind-inline-value\n    client_id:", 1)},
			{"in the claims", "email", strings.Replace(good,
				"groups: groups }", "groups: groups, email: email }", 1)},
		} {
			t.Run(c.where, func(t *testing.T) {
				if c.file == good {
					t.Fatal("test bug: the file has no unknown field")
				}
				wantNamed(t, refused(t, withFile(t, c.file)), c.field)
			})
		}
	})

	t.Run("an unset name in the file", func(t *testing.T) {
		const name = "NORTHWIND_ISSUER_ORIGIN"
		origin, ok := strings.CutSuffix(e.issuer.url, realmPath)
		if !ok {
			t.Fatalf("test bug: %s does not end in %s", e.issuer.url, realmPath)
		}
		file := issuerYAML("${"+name+"}"+realmPath, defaultClaims)

		// With the name set, the file serves, so the name is all that is missing below.
		vars := withFile(t, file)
		vars[name] = origin
		wantServes(t, vars)

		t.Run("unset", func(t *testing.T) {
			wantNamed(t, refused(t, withFile(t, file)), name)
		})
		t.Run("empty", func(t *testing.T) {
			vars := withFile(t, file)
			vars[name] = ""
			wantNamed(t, refused(t, vars), name)
		})
	})

	t.Run("a missing secret", func(t *testing.T) {
		wantNoSecret := func(t *testing.T, out string) {
			t.Helper()
			for what, value := range map[string]string{
				"the client secret":     e.issuer.secret,
				"the database password": e.dbPassword,
			} {
				if strings.Contains(out, value) {
					t.Errorf("the output holds %s", what)
				}
			}
		}
		t.Run("empty", func(t *testing.T) {
			vars := complete(t)
			vars[secretEnv] = ""
			out := refused(t, vars)
			wantNamed(t, out, secretEnv)
			wantNoSecret(t, out)
		})
		t.Run("unset", func(t *testing.T) {
			vars := complete(t)
			delete(vars, secretEnv)
			out := refused(t, vars)
			wantNamed(t, out, secretEnv)
			wantNoSecret(t, out)
		})
	})

	t.Run("an unsupported credential", func(t *testing.T) {
		// design.md gives an assertion credential no fields beyond its kind.
		const file = `login: entra
issuers:
  entra:
    url: https://login.northwind.test/northwind-tenant/v2.0
    client_id: auro-registry
    scopes: [openid, profile]
    credential: { kind: assertion }
    claims: { subject: oid, name: name, roles: roles, groups: groups }
`
		wantNamed(t, refused(t, withFile(t, file)), "assertion")
	})

	t.Run("plain HTTP away from this machine", func(t *testing.T) {
		vars := complete(t)
		vars["AURO_PUBLIC_URL"] = "http://auro.northwind.test"
		wantNamed(t, refused(t, vars), "AURO_PUBLIC_URL")

		wantServes(t, complete(t)) // AURO_PUBLIC_URL is http://127.0.0.1:<port>
	})

	t.Run("plain HTTP to an issuer away from this machine", func(t *testing.T) {
		const remote = "http://keycloak.northwind.test/realms/auro"
		out := refused(t, withFile(t, issuerYAML(remote, defaultClaims)))
		if !strings.Contains(out, "url") && !strings.Contains(out, remote) {
			t.Fatalf("the output names neither the issuer's url field nor its value:\n%s", out)
		}

		wantServes(t, complete(t)) // the fake issuer is at http://127.0.0.1:<port>
	})
}
