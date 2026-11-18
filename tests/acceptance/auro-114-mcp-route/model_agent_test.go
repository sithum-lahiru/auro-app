//go:build acceptance

package mcproute

import (
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

// modelListenerIdentityKeys are the four keys "the config" wants the model
// listener's auro expression to build, and no others.
var modelListenerIdentityKeys = []string{"auro_issuer", "auro_subject", "auro_obo_issuer", "auro_obo_subject"}

// modelListenerAgentValues are the two of those keys that name the agent, by the
// expression each is built from, as the files hold it, before agentgateway expands
// the variable. The person's two are "The Authorizer gets the person from a user's
// token"'s, so "the config" wants only that they're built.
var modelListenerAgentValues = map[string]string{
	"auro_issuer":  `jwt.iss`,
	"auro_subject": `jwt["${AGENTGATEWAY_AGENT_CLAIM}"]`,
}

// Requirement: The Authorizer gets the agent from the token's client.
//
// This is specs/gateway-decisions/spec.md's requirement, which AURO-114 modifies
// from AURO-8's: "the config" reads the model listener's extAuthz,
// gateways.default's, and not every listener's, because the MCP listener has none.
// The MCP route's four values are checked by "The Authorizer gets the agent and the
// person from the deployment's claim map"'s "the metadata". "the decision names the
// agent" is AURO-8's scenario, unchanged, run on this change's end-to-end stack.
func TestTheAuthorizerGetsTheAgentFromTheTokensClient(t *testing.T) {
	t.Run("the config", func(t *testing.T) {
		for _, file := range configFiles {
			where := file + "'s gateways.default.extAuthz"
			doc := parseYAML(t, file)
			namespaces, ok := dig(doc, "gateways", "default", "extAuthz", "protocol", "grpc", "metadata").(map[string]any)
			if !ok {
				t.Errorf("%s sets no protocol.grpc.metadata mapping: %v", where, dig(doc, "gateways", "default", "extAuthz"))
				continue
			}
			if names := slices.Sorted(maps.Keys(namespaces)); !slices.Equal(names, []string{"auro"}) {
				t.Errorf("%s's metadata names the namespaces %q, want only auro", where, names)
			}

			expression := text(namespaces["auro"])
			built, ok := celMapLiteral(expression)
			if !ok {
				t.Errorf("%s's auro metadata is %q, want one CEL map of the four values", where, expression)
				continue
			}
			want := slices.Sorted(slices.Values(modelListenerIdentityKeys))
			if keys := slices.Sorted(maps.Keys(built)); !slices.Equal(keys, want) {
				t.Errorf("%s's auro metadata builds the keys %q, want exactly %q", where, keys, want)
			}
			for _, key := range slices.Sorted(maps.Keys(modelListenerAgentValues)) {
				from := modelListenerAgentValues[key]
				value, set := built[key]
				if !set {
					continue // the keys' check has said so
				}
				if normalised(value) != normalised(from) {
					t.Errorf("%s's auro metadata builds %s from %s, want %s", where, key, value, from)
				}
			}
		}
	})

	t.Run("the decision names the agent", func(t *testing.T) {
		s := endToEnd(t)
		token := s.intakeAgentToken()
		s.waitForModelCallsAllowed(t, token)
		mark := s.settledDecisionMark(t)

		what := "the say-hello request for model-x with a valid token"
		resp := s.postChat(t, token, helloChat("model-x"))
		if resp.status != http.StatusOK {
			t.Fatalf("%s answered %s, want HTTP 200", what, resp.show())
		}

		rows := s.decisionRowsWithin(t, mark, 5*time.Second)
		if len(rows) != 1 {
			t.Fatalf("within 5 s decisions.decision gained %d rows for %s, want one: %v", len(rows), what, rows)
		}
		if rows[0].actor != "intake-agent" {
			t.Errorf("the row's actor_id is the principal keyed %q, want intake-agent: %v", rows[0].actor, rows[0])
		}
		if rows[0].onBehalfOf != "" {
			t.Errorf("the row's on_behalf_of_id is %s, want null: %v", rows[0].onBehalfOf, rows[0])
		}
	})
}

// waitForModelCallsAllowed waits up to 20 s for the Authorizer to allow the
// say-hello request for model-x with token, as AURO-8's scenarios do, because the
// Authorizer builds its rules from the seed when it starts, and again every 5 s
// while it holds none. So the scenario's own call isn't refused by an Authorizer
// still starting.
func (s *stack) waitForModelCallsAllowed(t *testing.T, token string) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		resp := s.postChat(t, token, helloChat("model-x"))
		if resp.status == http.StatusOK {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("after 20 s the say-hello request for model-x with a valid token still answered %s\ngateway log:\n%s\nAuthorizer log:\n%s",
				resp.show(), tail(s.logs(s.gateway)), tail(s.logs(s.authorizer)))
		}
		time.Sleep(time.Second)
	}
}

// settledDecisionMark waits, for at most 5 s, until the decision log stops growing,
// and returns its last seq, so the rows after it are the scenario's own.
func (s *stack) settledDecisionMark(t *testing.T) int64 {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	last := s.decisionMark(t)
	for time.Now().Before(deadline) {
		time.Sleep(500 * time.Millisecond)
		seq := s.decisionMark(t)
		if seq == last {
			break
		}
		last = seq
	}
	return last
}

// decisionRowsWithin waits up to limit for a row after mark, and returns the rows
// there are then.
func (s *stack) decisionRowsWithin(t *testing.T, mark int64, limit time.Duration) []decisionRow {
	t.Helper()
	deadline := time.Now().Add(limit)
	for {
		rows := s.rowsAfter(t, mark)
		if len(rows) > 0 || time.Now().After(deadline) {
			return rows
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// CEL. A copy of AURO-8's celMap, celString and splitTopLevel, under names of their
// own, because this package has no reader for one CEL map literal.

// celMapLiteral reads a flat CEL map literal with string keys, as the identity
// values are written: {"key": value, ...}. Each entry splits at its first colon
// outside quotes and brackets, so a value may be a conditional, cond ? a : b. Each
// value comes back without whitespace, and a string literal comes back
// double-quoted. It reports false for anything else, a key written twice included.
func celMapLiteral(expr string) (map[string]string, bool) {
	s := strings.TrimSpace(expr)
	if len(s) < 2 || s[0] != '{' || s[len(s)-1] != '}' {
		return nil, false
	}
	out := map[string]string{}
	for _, entry := range splitAtTopLevel(s[1:len(s)-1], ',') {
		if strings.TrimSpace(entry) == "" {
			continue
		}
		parts := splitAtTopLevel(entry, ':')
		if len(parts) < 2 {
			return nil, false
		}
		key, ok := celStringLiteral(strings.TrimSpace(parts[0]))
		if !ok {
			return nil, false
		}
		if _, twice := out[key]; twice {
			return nil, false
		}
		value := strings.TrimSpace(strings.Join(parts[1:], ":"))
		if quoted, ok := celStringLiteral(value); ok {
			value = `"` + quoted + `"`
		} else {
			value = strings.Join(strings.Fields(value), "")
		}
		out[key] = value
	}
	return out, true
}

// celStringLiteral is a CEL string literal's text, in single or double quotes, when
// s is one literal and nothing else. So "a" in jwt ? b : "" is not one.
func celStringLiteral(s string) (string, bool) {
	if len(s) < 2 || (s[0] != '"' && s[0] != '\'') {
		return "", false
	}
	for i := 1; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case s[0]:
			if i != len(s)-1 {
				return "", false
			}
			return s[1:i], true
		}
	}
	return "", false
}

// splitAtTopLevel splits s at each sep outside quotes and brackets.
func splitAtTopLevel(s string, sep byte) []string {
	var parts []string
	depth, start := 0, 0
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '(' || c == '[' || c == '{':
			depth++
		case c == ')' || c == ']' || c == '}':
			depth--
		case c == sep && depth == 0:
			parts = append(parts, s[start:i])
			start = i + 1
		}
	}
	return append(parts, s[start:])
}
