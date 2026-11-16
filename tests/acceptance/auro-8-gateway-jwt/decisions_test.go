//go:build acceptance

package gatewayjwt

import (
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// registeredKeys are the seed's model keys: the names callers ask for, and the
// routes the Authorizer answers with.
var registeredKeys = []string{"model-x", "model-y"}

// Where the end-to-end stack's two targets reach the stub, as path and model:
// AURO-7's model IDs on the paths its providers use with a baseUrl at the stub.
// target-model-x is OpenAI's, and target-model-y is Azure's.
const (
	modelXTarget = "/v1/chat/completions gpt-4o-2024-11-20"
	modelYTarget = "/openai/v1/chat/completions gpt-4o"
)

// identityValueKeys are the four keys design.md's metadata expression builds, and
// no others.
var identityValueKeys = []string{"auro_issuer", "auro_subject", "auro_obo_issuer", "auro_obo_subject"}

// agentIdentityValues are the two of them that name the agent, by what each is
// built from: the token's iss, and the claim AGENTGATEWAY_AGENT_CLAIM names, which
// agentgateway expands to a string literal when it loads the file. The person's two
// are "The Authorizer gets the person from a user's token"'s.
var agentIdentityValues = map[string]string{
	"auro_issuer":  "jwt.iss",
	"auro_subject": agentClaimExpr,
}

// Requirement: Every model call asks the Authorizer, and fails closed.
func TestEveryModelCallAsksTheAuthorizerAndFailsClosed(t *testing.T) {
	t.Run("the block", func(t *testing.T) {
		for _, file := range configFiles {
			doc := parseYAML(t, file)
			for _, name := range gatewayNames(t, file, doc) {
				wantTheBlock(t, file+"'s gateways."+name, dig(doc, "gateways", name))
			}
			if size := fmt.Sprint(dig(doc, "frontendPolicies", "http", "maxBufferSize")); size != "16777216" {
				t.Errorf("%s sets frontendPolicies.http.maxBufferSize %s, want 16777216", file, size)
			}
		}
	})

	t.Run("the Authorizer is stopped", func(t *testing.T) {
		st := newStack(t)
		mustDocker(t, "stop", st.authorizer.id)
		what := "the Chat Completions request for model-x with the Authorizer stopped"
		resp := st.gateway.chat(t, sayHello("model-x"), st.keys.valid(), nil)
		if st.wantStatus(t, what, resp, http.StatusForbidden) {
			if body := strings.TrimSpace(string(resp.body)); body != "authorization failed" {
				t.Errorf("%s answered the body %q, want the plain text \"authorization failed\"", what, body)
			}
		}
		if resp.elapsed > time.Second {
			t.Errorf("%s took %s, want 1 second at most", what, resp.elapsed)
		}
		st.stub.wantNone(t, what)
	})
}

// wantTheBlock wants design.md's extAuthz block on a gateway.
func wantTheBlock(t *testing.T, where string, gw any) {
	t.Helper()
	ext, ok := dig(gw, "extAuthz").(map[string]any)
	if !ok {
		t.Errorf("%s sets no extAuthz", where)
		return
	}
	if host := ext["host"]; host != "authorizer:9090" {
		t.Errorf("%s's extAuthz.host is %v, want authorizer:9090", where, host)
	}
	protocol, _ := ext["protocol"].(map[string]any)
	if _, grpc := protocol["grpc"]; !grpc || len(protocol) != 1 {
		t.Errorf("%s's extAuthz.protocol is %v, want gRPC", where, ext["protocol"])
	}
	if mode := ext["failureMode"]; mode != "deny" {
		t.Errorf("%s's extAuthz.failureMode is %v, want deny", where, mode)
	}
	if size := fmt.Sprint(dig(ext, "includeRequestBody", "maxRequestBytes")); size != "8388608" {
		t.Errorf("%s's extAuthz.includeRequestBody.maxRequestBytes is %s, want 8388608", where, size)
	}
	if timeout := dig(ext, "policies", "http", "requestTimeout"); timeout != "500ms" {
		t.Errorf("%s's extAuthz.policies.http.requestTimeout is %v, want 500ms", where, timeout)
	}
	if cache, set := ext["cache"]; set {
		t.Errorf("%s's extAuthz sets cache %v, want none", where, cache)
	}
}

// Requirement: The Authorizer gets the agent from the token's client.
func TestTheAuthorizerGetsTheAgentFromTheTokensClient(t *testing.T) {
	t.Run("the config", func(t *testing.T) {
		for _, file := range configFiles {
			doc := parseYAML(t, file)
			for _, name := range gatewayNames(t, file, doc) {
				where := file + "'s gateways." + name
				metadata, ok := dig(doc, "gateways", name, "extAuthz", "protocol", "grpc", "metadata").(map[string]any)
				if !ok {
					t.Errorf("%s sets no extAuthz.protocol.grpc.metadata", where)
					continue
				}
				if namespaces := slices.Sorted(maps.Keys(metadata)); !slices.Equal(namespaces, []string{"auro"}) {
					t.Errorf("%s's extAuthz metadata names the namespaces %q, want only auro", where, namespaces)
				}
				expr := text(metadata["auro"])
				got, ok := celMap(expr)
				if !ok {
					t.Errorf("%s's auro metadata is %q, want one CEL map of the four values", where, expr)
					continue
				}
				want := slices.Sorted(slices.Values(identityValueKeys))
				if keys := slices.Sorted(maps.Keys(got)); !slices.Equal(keys, want) {
					t.Errorf("%s's auro metadata builds the keys %q, want exactly %q", where, keys, want)
				}
				for _, key := range slices.Sorted(maps.Keys(agentIdentityValues)) {
					from := agentIdentityValues[key]
					if value, set := got[key]; set && normalCEL(value) != normalCEL(from) {
						t.Errorf("%s's auro metadata builds %s from %s, want %s", where, key, value, from)
					}
				}
			}
		}
	})

	t.Run("the decision names the agent", func(t *testing.T) {
		st := newStack(t)
		st.ready(t)
		before := st.lastSeq(t)
		what := "the say-hello request for model-x with a valid token"
		if !st.wantStatus(t, what, st.gateway.chat(t, sayHello("model-x"), st.keys.valid(), nil), http.StatusOK) {
			return
		}
		rows := st.waitForDecisions(t, before)
		if len(rows) != 1 {
			t.Fatalf("within 5 s decisions.decision gained %d rows for %s, want one: %+v", len(rows), what, rows)
		}
		if want := principalID(t, st.db, intakeAgent); rows[0].actorID != want {
			t.Errorf("the row's actor_id is %s, want %s, the principal keyed %s", rows[0].actorID, want, intakeAgent)
		}
		if rows[0].onBehalfOfID != "" {
			t.Errorf("the row's on_behalf_of_id is %s, want null", rows[0].onBehalfOfID)
		}
	})
}

// Requirement: Only an allow lets a call through.
func TestOnlyAnAllowLetsACallThrough(t *testing.T) {
	st := newStack(t)
	st.ready(t)

	t.Run("an unknown agent", func(t *testing.T) {
		st.stub.reset()
		what := "the say-hello request with a valid token whose azp is unknown-agent"
		resp := st.gateway.chat(t, sayHello("model-x"), st.keys.token(map[string]any{"azp": "unknown-agent"}), nil)
		if st.wantRefusal(t, what, resp, "unknown_principal") {
			if kind := errorField(resp.body, "type"); kind != "auro_denied" {
				t.Errorf("%s answered error.type %v, want auro_denied:\n%s", what, kind, resp.body)
			}
		}
		st.stub.wantNone(t, what)
	})

	t.Run("a token without a client", func(t *testing.T) {
		st.stub.reset()
		before := st.lastSeq(t)
		what := "the say-hello request with a valid token that has no azp"
		st.wantStatus(t, what, st.gateway.chat(t, sayHello("model-x"), st.keys.token(map[string]any{"azp": noClaim}), nil),
			http.StatusForbidden)
		st.stub.wantNone(t, what)
		st.wantNoNewDecision(t, before)
	})

	t.Run("no model named", func(t *testing.T) {
		st.stub.reset()
		what := "GET /v1/models with a valid token"
		st.wantRefusal(t, what, st.gateway.models(t, st.keys.valid()), "invalid_request")
		st.stub.wantNone(t, what)
	})
}

// Requirement: The Authorizer's route picks the model.
func TestTheAuthorizersRoutePicksTheModel(t *testing.T) {
	t.Run("the routes", func(t *testing.T) {
		for _, file := range configFiles {
			wantTheRoutes(t, file, parseYAML(t, file))
		}
	})

	st := newStack(t)
	st.ready(t)

	t.Run("a call is moved", func(t *testing.T) {
		st.stub.reset()
		before := st.lastSeq(t)
		what := "the Chat Completions request for model-x with x-auro-data-classes: pii"
		resp := st.gateway.chat(t, sayHello("model-x"), st.keys.valid(), http.Header{"X-Auro-Data-Classes": {"pii"}})
		if !st.wantStatus(t, what, resp, http.StatusOK) {
			return
		}
		if got := st.stub.take(t, what).route(); got != modelYTarget {
			t.Errorf("the stub received %s as %q, want model-y's target, %q, not model-x's, %q",
				what, got, modelYTarget, modelXTarget)
		}
		rows := st.waitForDecisions(t, before)
		if len(rows) != 1 {
			t.Fatalf("within 5 s decisions.decision gained %d rows for %s, want one: %+v", len(rows), what, rows)
		}
		if want := resourceID(t, st.db, "model-y"); rows[0].routedToID != want {
			t.Errorf("the row's routed_to_id is %q, want %s, the resource keyed model-y", rows[0].routedToID, want)
		}
	})

	t.Run("a target by name", func(t *testing.T) {
		st.stub.reset()
		what := "a request for target-model-x with a valid token"
		st.wantRefusal(t, what, st.gateway.chat(t, sayHello("target-model-x"), st.keys.valid(), nil), "unknown_resource")
		st.stub.wantNone(t, what)
	})
}

// wantTheRoutes wants llm.virtualModels to be exactly the registered keys, each with
// one conditional target per registered key, every target with a when on
// extauthz.route and named target-<key>, and every model under llm.models internal.
func wantTheRoutes(t *testing.T, file string, doc map[string]any) {
	t.Helper()
	declared := map[string]bool{}
	targets := list(dig(doc, "llm", "models"))
	if len(targets) == 0 {
		t.Errorf("%s has no llm.models", file)
	}
	for _, m := range targets {
		name := text(dig(m, "name"))
		declared[name] = true
		if visibility := dig(m, "visibility"); visibility != "internal" {
			t.Errorf("%s's model %s has visibility %v, want internal", file, name, visibility)
		}
	}

	var names []string
	for _, vm := range list(dig(doc, "llm", "virtualModels")) {
		name := text(dig(vm, "name"))
		names = append(names, name)
		var routes []string
		for i, target := range list(dig(vm, "routing", "conditional", "targets")) {
			when := text(dig(target, "when"))
			key, ok := routeKey(when)
			if !ok {
				t.Errorf("%s's virtual model %s has target %d with when %q, want extauthz.route == \"<registry key>\"",
					file, name, i, when)
				continue
			}
			routes = append(routes, key)
			model := text(dig(target, "model"))
			if model != "target-"+key {
				t.Errorf("%s's virtual model %s sends route %s to %q, want target-%s", file, name, key, model, key)
			}
			if !declared[model] {
				t.Errorf("%s's virtual model %s sends route %s to %q, which isn't under llm.models", file, name, key, model)
			}
		}
		slices.Sort(routes)
		if !slices.Equal(routes, registeredKeys) {
			t.Errorf("%s's virtual model %s routes on %q, want one conditional target per registered key, %q",
				file, name, routes, registeredKeys)
		}
	}
	slices.Sort(names)
	if !slices.Equal(names, registeredKeys) {
		t.Errorf("%s's llm.virtualModels are %q, want exactly %q", file, names, registeredKeys)
	}
}

// Requirement: Auro's headers never reach a model.
func TestAurosHeadersNeverReachAModel(t *testing.T) {
	st := newStack(t)
	st.ready(t)

	t.Run("the caller's declarations", func(t *testing.T) {
		st.stub.reset()
		// The purpose is a key in lower snake case, as the decision contract takes it.
		what := "the say-hello request for model-x with x-auro-data-classes: internal and x-auro-purpose: case_intake"
		resp := st.gateway.chat(t, sayHello("model-x"), st.keys.valid(), http.Header{
			"X-Auro-Data-Classes": {"internal"},
			"X-Auro-Purpose":      {"case_intake"},
		})
		// The scenario's call is an allowed one.
		if !st.wantStatus(t, what, resp, http.StatusOK) {
			return
		}
		req := st.stub.take(t, what)
		for _, name := range []string{"X-Auro-Data-Classes", "X-Auro-Purpose"} {
			if values := req.header.Values(name); len(values) != 0 {
				t.Errorf("the stub received %s: %q, want no such header", name, values)
			}
		}
	})

	t.Run("an approval token, before approvals exist", func(t *testing.T) {
		st.stub.reset()
		what := "the say-hello request with a valid token and x-auro-approval-token"
		resp := st.gateway.chat(t, sayHello("model-x"), st.keys.valid(), http.Header{"X-Auro-Approval-Token": {approvalCanary}})
		st.wantRefusal(t, what, resp, "unavailable")
		st.stub.wantNone(t, what)
	})
}

// CEL.

// routeWhen is a target's when, as normalCEL writes it.
var routeWhen = regexp.MustCompile(`^extauthz\.route=="([^"]+)"$`)

// routeKey is the registry key a target's when matches extauthz.route against.
func routeKey(when string) (string, bool) {
	m := routeWhen.FindStringSubmatch(normalCEL(when))
	if m == nil {
		return "", false
	}
	return m[1], true
}

// celMap reads a flat CEL map literal with string keys, as the identity values are
// written: {"key": value, ...}. Each entry splits at its first colon outside quotes
// and brackets, so a value may be a conditional, cond ? a : b. Each value comes back
// without spaces, and a string literal comes back double-quoted. It reports false
// for anything else, a key written twice included.
func celMap(expr string) (map[string]string, bool) {
	s := strings.TrimSpace(expr)
	if len(s) < 2 || s[0] != '{' || s[len(s)-1] != '}' {
		return nil, false
	}
	out := map[string]string{}
	for _, entry := range splitTopLevel(s[1:len(s)-1], ',') {
		if strings.TrimSpace(entry) == "" {
			continue
		}
		parts := splitTopLevel(entry, ':')
		if len(parts) < 2 {
			return nil, false
		}
		key, ok := celString(strings.TrimSpace(parts[0]))
		if !ok {
			return nil, false
		}
		if _, twice := out[key]; twice {
			return nil, false
		}
		value := strings.TrimSpace(strings.Join(parts[1:], ":"))
		if literal, ok := celString(value); ok {
			value = `"` + literal + `"`
		} else {
			value = strings.Join(strings.Fields(value), "")
		}
		out[key] = value
	}
	return out, true
}

// celString is a CEL string literal's text, in single or double quotes, when s is
// one literal and nothing else. So "a" in jwt ? b : "" is not one.
func celString(s string) (string, bool) {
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

// splitTopLevel splits s at each sep outside quotes and brackets.
func splitTopLevel(s string, sep byte) []string {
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
