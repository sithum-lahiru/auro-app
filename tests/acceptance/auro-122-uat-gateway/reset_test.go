//go:build acceptance

package uatgateway

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
)

// demo-environment: The reset gives the demo its starting state.
//
// design.md's test strategy: the stub answers migrate, so the reset goes on to the
// seed, which then fails on the bootstrap-only database. The scenarios assert only
// what was sent and printed up to there. "a reset" needs UAT's real services and
// the console, so it's a walkthrough on UAT (task 5.1), not here.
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
				r := newResetStub(t, server).run(t, operatorHome(t, uatValues()...), "uat", refusalLimit)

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
				wantNothingStoppedOrDropped(t, r)
				if after := server.snapshot(t); after != before {
					t.Errorf("the server changed:\nbefore\n%s\nafter\n%s", before, after)
				}
			})
		}
	})

	t.Run("a reset that stopped halfway", func(t *testing.T) {
		t.Parallel()
		server := newUATServer(t, serverState{marker: "uat", auro: false})
		stub := newResetStub(t, server)
		r := stub.run(t, operatorHome(t, uatValues()...), "uat", stubLimit)

		wantDockerOnlyThroughSSH(t, r)
		stops := slices.ContainsFunc(r.calls("remote"), func(call string) bool {
			return strings.Contains(call, stub.project)
		})
		if !stops {
			t.Errorf("the script never went on to the compose project %s, so the guard or the prompt stopped it:\n%s", stub.project, r.describe())
		}
		if !server.has(t, "postgres", existsAuro) {
			t.Fatalf("the script didn't create auro:\n%s", r.describe())
		}
		if !server.has(t, "auro", "SELECT EXISTS (SELECT FROM pg_namespace WHERE nspname = 'goose');") {
			t.Errorf("auro has no goose schema, so the bootstrap didn't run on it:\n%s", r.describe())
		}
		call, _, found := r.seedCall(t)
		switch {
		case !found:
			t.Errorf("no psql was sent %s, so the script didn't seed auro:\n%s", seedFile, r.describe())
		case !targetsDatabase(call.args, "auro"):
			t.Errorf("the seed went to psql with %q, not to the auro database:\n%s", call.args, r.describe())
		}
	})

	t.Run("no confirmation", func(t *testing.T) {
		t.Parallel()
		server := newUATServer(t, serverState{marker: "uat", auro: true})
		before := server.snapshot(t)
		for _, answer := range []string{"no", "UAT", "yes", ""} {
			t.Run(fmt.Sprintf("typing %q", answer), func(t *testing.T) {
				r := newResetStub(t, server).run(t, operatorHome(t, uatValues()...), answer, refusalLimit)

				if r.stopped {
					t.Fatalf("the script was still running after %s, so it didn't stop at the prompt:\n%s", refusalLimit, r.describe())
				}
				if r.code == 0 {
					t.Errorf("want a non-zero exit:\n%s", r.describe())
				}
				wantDockerOnlyThroughSSH(t, r)
				wantNothingStoppedOrDropped(t, r)
				if after := server.snapshot(t); after != before {
					t.Errorf("the server changed:\nbefore\n%s\nafter\n%s", before, after)
				}
			})
		}
	})

	// The run goes on to the seed, with UAT's values file once task 5.1 adds the
	// agents' lines and with the four settings alone, and everything it shows along
	// the way is searched for the tenant ID and the object IDs. The seed fails on
	// the bootstrap-only database, so its error, which can quote a value, is
	// searched too.
	t.Run("no tenant value in sight", func(t *testing.T) {
		for _, c := range []struct {
			name  string
			lines []string
		}{
			{"with the agents' client IDs", uatValues()},
			{"with only the four settings", fourSettings()},
		} {
			t.Run(c.name, func(t *testing.T) {
				t.Parallel()
				server := newUATServer(t, serverState{marker: "uat", auro: true})
				home := operatorHome(t, c.lines...)
				r := newResetStub(t, server).run(t, home, "uat", stubLimit)

				wantDockerOnlyThroughSSH(t, r)
				if _, _, found := r.seedCall(t); !found {
					t.Fatalf("the script never sent the seed, so its seed step went unchecked and this proves too little:\n%s", r.describe())
				}
				for place, seen := range places(t, r, home) {
					for _, value := range tenantValues {
						if containsFold(seen, value) {
							t.Errorf("%s holds the tenant value %s:\n%s", place, value, seen)
						}
					}
				}
			})
		}
	})

	t.Run("the agents' client IDs", func(t *testing.T) {
		t.Parallel()
		server := newUATServer(t, serverState{marker: "uat", auro: true})
		home := operatorHome(t, uatValues()...)
		r := newResetStub(t, server).run(t, home, "uat", stubLimit)

		wantDockerOnlyThroughSSH(t, r)
		_, before, found := r.seedCall(t)
		if !found {
			t.Fatalf("no psql was sent %s, so the reset never reached the seed:\n%s", seedFile, r.describe())
		}
		for _, w := range []struct{ setting, want string }{
			{intakeAgentGUC, intakeAgentClientID},
			{applicantHelperGUC, applicantHelperClientID},
		} {
			got, ok := settingValue(before, w.setting)
			switch {
			case !ok:
				t.Errorf("the SQL sent before the seed doesn't set %s:\n%s", w.setting, before)
			case got != w.want:
				t.Errorf("the SQL sent before the seed sets %s to %q, want %q:\n%s", w.setting, got, w.want, before)
			}
		}
		for place, seen := range places(t, r, home) {
			for _, value := range []string{intakeAgentClientID, applicantHelperClientID} {
				if containsFold(seen, value) {
					t.Errorf("%s holds the client ID %s:\n%s", place, value, seen)
				}
			}
		}
	})

	t.Run("without the agents' client IDs", func(t *testing.T) {
		t.Parallel()
		server := newUATServer(t, serverState{marker: "uat", auro: true})
		r := newResetStub(t, server).run(t, operatorHome(t, fourSettings()...), "uat", stubLimit)

		wantDockerOnlyThroughSSH(t, r)
		line, found, early := r.lineWith(intakeAgentSetting, applicantHelperSetting, "unknown_principal")
		switch {
		case !found:
			t.Errorf("no line of the output names %s, %s and unknown_principal:\n%s",
				intakeAgentSetting, applicantHelperSetting, r.describe())
		case !early:
			t.Errorf("the line came only after the script had stopped or dropped something: %s\n%s", line, r.describe())
		}
		_, before, ok := r.seedCall(t)
		if !ok {
			t.Fatalf("no psql was sent %s, so the reset never reached the seed:\n%s", seedFile, r.describe())
		}
		for _, setting := range []string{intakeAgentGUC, applicantHelperGUC} {
			if setsAtAll(before, setting) {
				t.Errorf("the SQL sent before the seed sets %s, with no value for it in the values file:\n%s", setting, before)
			}
		}
	})

	t.Run("only one agent's client ID", func(t *testing.T) {
		t.Parallel()
		server := newUATServer(t, serverState{marker: "uat", auro: true})
		before := server.snapshot(t)
		for _, c := range []struct{ name, line, missing string }{
			{"the intake agent's alone", intakeAgentSetting + "=" + intakeAgentClientID, applicantHelperSetting},
			{"the Applicant helper's alone", applicantHelperSetting + "=" + applicantHelperClientID, intakeAgentSetting},
		} {
			t.Run(c.name, func(t *testing.T) {
				r := newResetStub(t, server).run(t, operatorHome(t, append(fourSettings(), c.line)...), "uat", refusalLimit)

				if r.stopped {
					t.Fatalf("the script was still running after %s, so it didn't refuse the values file:\n%s", refusalLimit, r.describe())
				}
				if r.code == 0 {
					t.Errorf("want a non-zero exit:\n%s", r.describe())
				}
				if !strings.Contains(r.output(), c.missing) {
					t.Errorf("want the output to name the missing setting %s:\n%s", c.missing, r.describe())
				}
				wantDockerOnlyThroughSSH(t, r)
				wantNothingStoppedOrDropped(t, r)
				if after := server.snapshot(t); after != before {
					t.Errorf("the server changed:\nbefore\n%s\nafter\n%s", before, after)
				}
			})
		}
	})

	t.Run("a client ID that isn't a GUID", func(t *testing.T) {
		t.Parallel()
		server := newUATServer(t, serverState{marker: "uat", auro: true})
		before := server.snapshot(t)
		for _, bad := range []struct{ setting, guid string }{
			{intakeAgentSetting, intakeAgentClientID},
			{applicantHelperSetting, applicantHelperClientID},
		} {
			for _, form := range []struct{ name, value string }{
				{"in double quotes", `"` + bad.guid + `"`},
				{"in single quotes", `'` + bad.guid + `'`},
				{"in upper case", strings.ToUpper(bad.guid)},
			} {
				t.Run(bad.setting+" "+form.name, func(t *testing.T) {
					// The other setting keeps its good value, so only this one is wrong.
					values := map[string]string{
						intakeAgentSetting:     intakeAgentClientID,
						applicantHelperSetting: applicantHelperClientID,
					}
					values[bad.setting] = form.value
					lines := append(fourSettings(), agentSettings(values[intakeAgentSetting], values[applicantHelperSetting])...)
					r := newResetStub(t, server).run(t, operatorHome(t, lines...), "uat", refusalLimit)

					if r.stopped {
						t.Fatalf("the script was still running after %s, so it didn't refuse the values file:\n%s", refusalLimit, r.describe())
					}
					if r.code == 0 {
						t.Errorf("want a non-zero exit:\n%s", r.describe())
					}
					if !strings.Contains(r.output(), bad.setting) {
						t.Errorf("want the output to name %s:\n%s", bad.setting, r.describe())
					}
					// Case-blind, so neither the value as written nor the GUID inside it.
					if containsFold(r.output(), bad.guid) {
						t.Errorf("the output holds %s's value:\n%s", bad.setting, r.describe())
					}
					wantDockerOnlyThroughSSH(t, r)
					wantNothingStoppedOrDropped(t, r)
					if after := server.snapshot(t); after != before {
						t.Errorf("the server changed:\nbefore\n%s\nafter\n%s", before, after)
					}
				})
			}
		}
	})
}

// places are where a value must not be seen: the script's output, its command
// lines through UAT_SSH and to docker, and every file it left in the home
// directory, its shell history among them.
func places(t *testing.T, r resetRun, home string) map[string]string {
	t.Helper()
	out := map[string]string{
		"its output":                r.output(),
		"its UAT_SSH command lines": r.ssh,
		"its docker command lines":  r.docker,
	}
	files := homeFiles(t, home)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		out["~/"+name] = files[name]
	}
	return out
}
