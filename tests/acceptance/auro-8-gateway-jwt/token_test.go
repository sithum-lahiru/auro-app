//go:build acceptance

package gatewayjwt

import (
	"bytes"
	"net/http"
	"strings"
	"testing"
)

// Requirement: A call without a valid token is refused.
func TestACallWithoutAValidTokenIsRefused(t *testing.T) {
	t.Run("no token", func(t *testing.T) {
		s := newStub(t)
		g := startCallerCheck(t, s, newKeyServer(t))
		g.wantStatus(t, "the Chat Completions request for model-x with no Authorization header",
			g.chat(t, sayHello("model-x"), "", nil), http.StatusUnauthorized)
		g.wantStatus(t, "GET /v1/models with no Authorization header",
			g.models(t, ""), http.StatusUnauthorized)
		s.wantNone(t, "the calls with no token")
	})

	t.Run("a bad token", func(t *testing.T) {
		s := newStub(t)
		k := newKeyServer(t)
		g := startCallerCheck(t, s, k)
		for _, bad := range k.badTokens() {
			g.wantStatus(t, "the Chat Completions request with "+bad.what,
				g.chat(t, sayHello("model-x"), bad.token, nil), http.StatusUnauthorized)
		}
		s.wantNone(t, "the calls with bad tokens")
	})

	t.Run("no token, with the Authorizer behind the gateway", func(t *testing.T) {
		st := newStack(t)
		before := st.lastSeq(t)
		st.wantStatus(t, "the say-hello request for model-x with no Authorization header",
			st.gateway.chat(t, sayHello("model-x"), "", nil), http.StatusUnauthorized)
		st.stub.wantNone(t, "the call with no token")
		st.wantNoNewDecision(t, before)
	})
}

// Requirement: A valid token reaches the model, and the token doesn't.
func TestAValidTokenReachesTheModelAndTheTokenDoesnt(t *testing.T) {
	t.Run("a valid token", func(t *testing.T) {
		s := newStub(t)
		k := newKeyServer(t)
		g := startCallerCheck(t, s, k)
		token := k.valid()
		resp := g.chat(t, sayHello("model-x"), token, nil)
		if !g.wantStatus(t, "the Chat Completions request with a valid token", resp, http.StatusOK) {
			return
		}
		req := s.take(t, "the call with a valid token")
		for name, values := range req.header {
			for _, value := range values {
				if strings.Contains(value, token) {
					t.Errorf("the stub received the token's text in its %s header", name)
				}
			}
		}
		if bytes.Contains(req.raw, []byte(token)) {
			t.Error("the stub received the token's text in the request's body")
		}
	})
}

// Requirement: A token must name its client.
func TestATokenMustNameItsClient(t *testing.T) {
	t.Run("no client in the token", func(t *testing.T) {
		s := newStub(t)
		k := newKeyServer(t)
		g := startCallerCheck(t, s, k)
		for _, c := range []badToken{
			{"a valid token that has no azp", k.token(map[string]any{"azp": noClaim})},
			{"a valid token whose azp is the empty string", k.token(map[string]any{"azp": ""})},
		} {
			g.wantStatus(t, "the Chat Completions request with "+c.what,
				g.chat(t, sayHello("model-x"), c.token, nil), http.StatusForbidden)
		}
		s.wantNone(t, "the calls whose tokens name no client")
	})
}
