//go:build acceptance

package demoenvironment

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// demo-environment: the reset gives the demo its starting state.
//
// design.md's test strategy: UAT_SSH is a stub against a test server, a server
// whose postgres database lacks the marker, or a wrong answer at the prompt, must
// leave the database unchanged and record no call, and with the marker set and no
// auro database the guard must pass. "A reset" needs UAT's real services and the
// console, so it runs on UAT (task 7.2), not here.
func TestTheResetGivesTheDemoItsStartingState(t *testing.T) {
	t.Run("not UAT", func(t *testing.T) {
		for _, c := range []struct{ name, marker string }{
			{"no marker", ""},
			{"another environment's marker", "dae"},
		} {
			t.Run(c.name, func(t *testing.T) {
				t.Parallel()
				server := newUATServer(t, serverState{marker: c.marker, auro: true})
				before := server.snapshot(t)
				r := newResetStub(t, server).run(t, operatorHome(t, 0o600), "uat", refusalLimit)

				if r.stopped {
					t.Fatalf("the script was still running after %s, so it didn't stop at the guard:\n%s", refusalLimit, r.describe())
				}
				if r.code == 0 {
					t.Errorf("want a non-zero exit:\n%s", r.describe())
				}
				for _, name := range []string{"postgres", "auro.environment"} {
					if !strings.Contains(r.output(), name) {
						t.Errorf("want the output to name %s:\n%s", name, r.describe())
					}
				}
				if len(r.calls("postgres")) == 0 {
					t.Errorf("the script never asked the server's Postgres through UAT_SSH, so it can't have read the marker:\n%s", r.describe())
				}
				wantDockerOnlyThroughSSH(t, r)
				wantNoServerCall(t, r)
				if after := server.snapshot(t); after != before {
					t.Errorf("the server changed:\nbefore\n%s\nafter\n%s", before, after)
				}
			})
		}
	})

	// The stub can't run migrate, so this checks the guard passing and the work up
	// to the bootstrap. Seeding the rebuilt database is checked on UAT (task 7.2).
	t.Run("a reset that stopped halfway", func(t *testing.T) {
		t.Parallel()
		server := newUATServer(t, serverState{marker: "uat", auro: false})
		stub := newResetStub(t, server)
		r := stub.run(t, operatorHome(t, 0o600), "uat", stubLimit)

		wantDockerOnlyThroughSSH(t, r)
		stops := slices.ContainsFunc(r.calls("remote"), func(call string) bool {
			return strings.Contains(call, stub.project)
		})
		if !stops {
			t.Errorf("the script never went on to stop the compose project %s, so the guard or the prompt stopped it:\n%s", stub.project, r.describe())
		}
		if !server.has(t, "postgres", existsAuro) {
			t.Fatalf("the script didn't create auro:\n%s", r.describe())
		}
		if !server.has(t, "auro", "SELECT EXISTS (SELECT FROM pg_namespace WHERE nspname = 'goose');") {
			t.Errorf("auro has no goose schema, so the bootstrap didn't run on it:\n%s", r.describe())
		}
	})

	t.Run("no confirmation", func(t *testing.T) {
		t.Parallel()
		server := newUATServer(t, serverState{marker: "uat", auro: true})
		before := server.snapshot(t)
		for _, answer := range []string{"no", "UAT", "yes", ""} {
			t.Run(fmt.Sprintf("typing %q", answer), func(t *testing.T) {
				r := newResetStub(t, server).run(t, operatorHome(t, 0o600), answer, refusalLimit)

				if r.stopped {
					t.Fatalf("the script was still running after %s, so it didn't stop at the prompt:\n%s", refusalLimit, r.describe())
				}
				if r.code == 0 {
					t.Errorf("want a non-zero exit:\n%s", r.describe())
				}
				wantDockerOnlyThroughSSH(t, r)
				wantNoServerCall(t, r)
				if after := server.snapshot(t); after != before {
					t.Errorf("the server changed:\nbefore\n%s\nafter\n%s", before, after)
				}
			})
		}
	})

	// The run goes as far as the stub lets it, which is past the values file and
	// the first docker call on the server, and possibly further. Everything it
	// shows along the way is searched for the tenant ID and the object IDs. The
	// stub can't run migrate, so the seed step's command lines, output and shell
	// history are checked on UAT (task 7.2).
	t.Run("no tenant value in sight", func(t *testing.T) {
		t.Parallel()
		server := newUATServer(t, serverState{marker: "uat", auro: true})
		home := operatorHome(t, 0o600)
		r := newResetStub(t, server).run(t, home, "uat", stubLimit)

		wantDockerOnlyThroughSSH(t, r)
		if len(r.calls("remote")) == 0 {
			t.Fatalf("the script stopped before its first docker call on the server, so it never got past the values file and this proves nothing:\n%s", r.describe())
		}
		places := map[string]string{
			"its output":                r.output(),
			"its UAT_SSH command lines": r.ssh,
			"its docker command lines":  r.docker,
		}
		for name, text := range homeFiles(t, home) {
			places["~/"+name] = text
		}
		for place, text := range places {
			for _, value := range tenantValues {
				if containsFold(text, value) {
					t.Errorf("%s holds the tenant value %s:\n%s", place, value, text)
				}
			}
		}
	})

	// Not a scenario: design.md's step 3, which refuses a values file that others
	// can read, before anything on the server changes.
	t.Run("a values file others can read", func(t *testing.T) {
		t.Parallel()
		server := newUATServer(t, serverState{marker: "uat", auro: true})
		before := server.snapshot(t)
		r := newResetStub(t, server).run(t, operatorHome(t, 0o644), "uat", refusalLimit)

		if r.stopped {
			t.Fatalf("the script was still running after %s, so it didn't refuse the values file:\n%s", refusalLimit, r.describe())
		}
		if r.code == 0 {
			t.Errorf("want a non-zero exit:\n%s", r.describe())
		}
		wantDockerOnlyThroughSSH(t, r)
		wantNoServerCall(t, r)
		if after := server.snapshot(t); after != before {
			t.Errorf("the server changed:\nbefore\n%s\nafter\n%s", before, after)
		}
	})
}
