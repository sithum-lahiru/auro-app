//go:build acceptance

package consoleassertion

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// Requirement: Configuration fails closed. Only the scenarios this change adds or
// rewords are here; the package's doc says where the others are.
func TestConfigurationFailsClosed(t *testing.T) {
	e := newEnv(t)

	// serves wants the registry to start with vars and answer /healthz, and returns
	// it running. Each scenario first shows that its file serves when nothing is
	// missing, so that what it takes out is the only reason the binary stops.
	serves := func(t *testing.T, vars map[string]string) *registry {
		t.Helper()
		r := launch(t, vars)
		r.waitHealthy(t)
		return r
	}
	refused := func(t *testing.T, vars map[string]string) string {
		t.Helper()
		code, out := runToExit(t, vars)
		if code == 0 {
			t.Fatalf("the registry exited 0, want a non-zero exit:\n%s", out)
		}
		return out
	}
	wantNamed := func(t *testing.T, out string, names ...string) {
		t.Helper()
		for _, name := range names {
			if !strings.Contains(out, name) {
				t.Errorf("the output does not name %s:\n%s", name, out)
			}
		}
	}

	t.Run("an unset name in the file", func(t *testing.T) {
		// AURO-71's locked test covers ${NAME} in url. This is client_id.
		file := issuerFile("northwind", issuer("northwind", e.issuerURL, "${"+clientIDEnv+"}", secretCredential))

		// With the name set, the file serves, and sign-in goes to the issuer with the
		// name's value as the client ID, as design.md's rules say.
		vars := e.vars(t, file)
		vars[clientIDEnv] = consoleClientID
		r := serves(t, vars)
		status, header := r.get(t, "/auth/login")
		if status != http.StatusFound {
			t.Fatalf("/auth/login answered %d, want 302:\n%s", status, r.out.String())
		}
		authURL, err := url.Parse(header.Get("Location"))
		if err != nil {
			t.Fatalf("/auth/login's Location is not a URL: %v", err)
		}
		if got := authURL.Query().Get("client_id"); got != consoleClientID {
			t.Errorf("sign-in went to the issuer with client_id %q, want %s's value %q", got, clientIDEnv, consoleClientID)
		}
		r.stop()

		t.Run("unset", func(t *testing.T) {
			wantNamed(t, refused(t, e.vars(t, file)), clientIDEnv)
		})
		t.Run("empty", func(t *testing.T) {
			vars := e.vars(t, file)
			vars[clientIDEnv] = ""
			wantNamed(t, refused(t, vars), clientIDEnv)
		})
		t.Run("on an issuer no one signs in with", func(t *testing.T) {
			// design.md expands client_id for every issuer in the file, as url is.
			file := issuerFile("northwind",
				issuer("northwind", e.issuerURL, literalClientID, secretCredential),
				issuer("entra", otherIssuerURL, "${"+clientIDEnv+"}", secretCredential))
			vars := e.vars(t, file)
			vars[clientIDEnv] = consoleClientID
			serves(t, vars).stop()

			wantNamed(t, refused(t, e.vars(t, file)), clientIDEnv)
		})
	})

	t.Run("an unsupported credential", func(t *testing.T) {
		// The spec says "an issuer's credential", and design.md refuses a missing or
		// unknown source on every issuer, so both places are here.
		for _, place := range []struct {
			name string
			file func(credential string) string
		}{
			{"on the login issuer", func(credential string) string {
				return issuerFile("entra", issuer("entra", e.issuerURL, literalClientID, credential))
			}},
			{"on an issuer no one signs in with", func(credential string) string {
				return issuerFile("northwind",
					issuer("northwind", e.issuerURL, literalClientID, secretCredential),
					issuer("entra", otherIssuerURL, literalClientID, credential))
			}},
		} {
			t.Run(place.name, func(t *testing.T) {
				// With source azure_vm, the same file serves, so the credential is all
				// that is wrong below.
				serves(t, e.vars(t, place.file(vmCredential))).stop()

				for _, c := range []struct{ name, credential string }{
					{"no source", "{ kind: assertion }"},
					{"no source, with an identity", "{ kind: assertion, env: " + identityEnv + " }"},
					{"another source", "{ kind: assertion, source: aks_workload, env: " + identityEnv + " }"},
				} {
					t.Run(c.name, func(t *testing.T) {
						out := refused(t, e.vars(t, place.file(c.credential)))
						wantNamed(t, out, "assertion", "credential.source")
					})
				}
			})
		}
	})

	t.Run("an assertion with no identity", func(t *testing.T) {
		file := issuerFile("entra", issuer("entra", e.issuerURL, literalClientID, vmCredential))

		// With the identity's client ID set, the file serves, so it is all that is
		// missing below.
		serves(t, e.vars(t, file)).stop()

		t.Run("unset", func(t *testing.T) {
			vars := e.vars(t, file)
			delete(vars, identityEnv)
			wantNamed(t, refused(t, vars), identityEnv)
		})
		t.Run("empty", func(t *testing.T) {
			vars := e.vars(t, file)
			vars[identityEnv] = ""
			wantNamed(t, refused(t, vars), identityEnv)
		})
	})
}
