//go:build acceptance

package gatewayjwt

import (
	"net/http"
	"slices"
	"testing"
	"time"
)

// agentClaimExpr is how the shipped files read the agent claim, the one
// AGENTGATEWAY_AGENT_CLAIM names (design.md, decision 4).
const agentClaimExpr = `jwt["${AGENTGATEWAY_AGENT_CLAIM}"]`

// Requirement: Log lines name the agent, never the subject.
//
// Every gateway these tests start also checks its own log when its test ends, so
// the calls of every scenario are cases of this one. "what the log holds" makes each
// kind of call the caller-check scenarios make, on purpose, then a user's call, and
// reads the log itself.
func TestLogLinesNameTheAgentNeverTheSubject(t *testing.T) {
	t.Run("what the log holds", func(t *testing.T) {
		s := newStub(t)
		k := newKeyServer(t)
		g := startCallerCheck(t, s, k)

		// The caller-check scenarios' calls, none of which answers 200.
		g.chat(t, sayHello("model-x"), "", nil)
		g.models(t, "")
		for _, bad := range k.badTokens() {
			g.chat(t, sayHello("model-x"), bad.token, nil)
		}
		g.chat(t, sayHello("model-x"), k.token(map[string]any{"azp": noClaim}), nil)
		g.chat(t, sayHello("model-x"), k.token(map[string]any{"azp": ""}), nil)

		// The valid call is the first to answer 200, so its line is the first with
		// http.status 200.
		if !g.wantStatus(t, "the valid call", g.chat(t, sayHello("model-x"), k.valid(), nil), http.StatusOK) {
			return
		}
		lines := g.waitForLines(t, answered(http.StatusOK))
		if len(lines) == 0 {
			t.Fatalf("no log line has http.status 200, so none is the valid call's:\n%s", tail(g.logs()))
		}
		for _, line := range lines {
			wantField(t, line, "auro.issuer", k.issuer)
			wantField(t, line, "auro.subject", intakeAgent)
		}

		// A user's token, as Entra shapes one: a valid token that also carries scp
		// and oid. It has to pass the check, and be logged, or its oid's absence
		// from the log shows nothing.
		user := k.token(map[string]any{"scp": delegatedScope, "oid": oidCanary})
		if !g.wantStatus(t, "the call with a valid token that carries scp "+delegatedScope+" and oid "+oidCanary,
			g.chat(t, sayHello("model-x"), user, nil), http.StatusOK) {
			return
		}
		if got := g.waitForAtLeast(t, answered(http.StatusOK), len(lines)+1); len(got) <= len(lines) {
			t.Fatalf("within 5 s no log line had http.status 200 for the call with scp and oid, so its line can't be read:\n%s",
				tail(g.logs()))
		}

		time.Sleep(time.Second) // for any line still to come
		g.wantNothingSensitive(t)
	})

	t.Run("the logging block", func(t *testing.T) {
		for _, file := range configFiles {
			logging := dig(parseYAML(t, file), "frontendPolicies", "logging")
			remove := list(dig(logging, "remove"))
			for _, field := range personFields {
				if !slices.Contains(remove, any(field)) {
					t.Errorf("%s's frontendPolicies.logging.remove is %v, want it to hold %s",
						file, dig(logging, "remove"), field)
				}
			}
			for _, want := range [][2]string{{"auro.issuer", "jwt.iss"}, {"auro.subject", agentClaimExpr}} {
				got := text(dig(logging, "add", want[0]))
				if got == "" || normalCEL(got) != normalCEL(want[1]) {
					t.Errorf("%s's frontendPolicies.logging.add maps %s to %v, want %s",
						file, want[0], dig(logging, "add", want[0]), want[1])
				}
			}
		}
	})
}

// Requirement: Traces name the agent, never the subject.
//
// Only the laptop's file has a tracing block (design.md, "The config's shape"), so
// only it is read. The span's subject reads the agent claim's variable, as the log
// line's does, and the span drops both person claims the claim maps use.
func TestTracesNameTheAgentNeverTheSubject(t *testing.T) {
	t.Run("the tracing block", func(t *testing.T) {
		tracing := dig(parseYAML(t, laptopConfig), "frontendPolicies", "tracing")
		if tracing == nil {
			t.Fatalf("%s has no frontendPolicies.tracing", laptopConfig)
		}
		for _, want := range [][2]string{{"auro.issuer", "jwt.iss"}, {"auro.subject", agentClaimExpr}} {
			got := text(dig(tracing, "attributes", want[0]))
			if got == "" || normalCEL(got) != normalCEL(want[1]) {
				t.Errorf("%s's frontendPolicies.tracing.attributes maps %s to %v, want %s",
					laptopConfig, want[0], dig(tracing, "attributes", want[0]), want[1])
			}
		}
		remove := list(dig(tracing, "remove"))
		for _, field := range personFields {
			if !slices.Contains(remove, any(field)) {
				t.Errorf("%s's frontendPolicies.tracing.remove is %v, want it to hold %s",
					laptopConfig, dig(tracing, "remove"), field)
			}
		}
	})
}
