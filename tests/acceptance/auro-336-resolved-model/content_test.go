//go:build acceptance

package resolvedmodel

import (
	"bytes"
	"net/http"
	"strings"
	"testing"
)

// canaries are the two strings these scenarios look for: one in every prompt, and
// one in every reply.
type canaries struct {
	prompt string
	reply  string
}

func newCanaries() canaries {
	return canaries{
		prompt: "prompt-canary-" + randomHex(8),
		reply:  "reply-canary-" + randomHex(8),
	}
}

// secret is one value that must never be written, with a name to report it by, so
// a failure never prints the value itself.
type secret struct {
	name  string
	value string
}

// canaryCalls makes a plain call and a streamed call to model-x whose prompt
// carries c.prompt, with the stub's replies carrying c.reply, wants each to answer
// 200, and returns their decision ids and the tokens they carried.
func (st *stack) canaryCalls(t *testing.T, c canaries) (decisions []string, tokens []string) {
	t.Helper()
	st.stub.reset()
	st.stub.answerWith("stub-model-2026-12-01", "Hello from Northwind's stub, "+c.reply+".")
	body := prompt("model-x", "Say hello to the Northwind Housing Agency, "+c.prompt+".")
	calls := []struct {
		what string
		body map[string]any
	}{
		{"a plain call to model-x carrying the prompt canary", body},
		{"a streamed call to model-x carrying the prompt canary", streamed(body)},
	}
	for _, call := range calls {
		token := st.token()
		resp, decision := st.call(t, call.what, call.body, token, nil)
		if !st.wantStatus(t, call.what, resp, http.StatusOK) {
			t.FailNow()
		}
		if !bytes.Contains(resp.body, []byte(c.reply)) {
			t.Fatalf("setup: %s's answer doesn't carry the reply canary, so the stub's reply never reached the gateway:\n%s",
				call.what, resp.body)
		}
		decisions = append(decisions, decision.id)
		tokens = append(tokens, token)
	}
	return decisions, tokens
}

// secrets are the canaries, the test's keys and its tokens, each token whole and
// its signature alone.
func secrets(c canaries, tokens []string) []secret {
	out := []secret{
		{"the prompt canary", c.prompt},
		{"the reply canary", c.reply},
		{"the OpenAI key", openAIKey},
		{"the Anthropic key", anthropicKey},
		{"the Azure key", azureKey},
		{"the session key", sessionKey},
	}
	for i, token := range tokens {
		out = append(out, secret{"call " + string(rune('1'+i)) + "'s token", token})
		if dot := strings.LastIndex(token, "."); dot >= 0 {
			out = append(out, secret{"call " + string(rune('1'+i)) + "'s token's signature", token[dot+1:]})
		}
	}
	return out
}

// wantNoSecret wants none of secrets anywhere in data, read as bytes.
func wantNoSecret(t *testing.T, where string, data []byte, secrets []secret) {
	t.Helper()
	for _, s := range secrets {
		if bytes.Contains(data, []byte(s.value)) {
			t.Errorf("%s holds %s", where, s.name)
		}
	}
}

// Requirement: Reports hold no content.
func TestReportsHoldNoContent(t *testing.T) {
	t.Run("nothing sensitive in what the gateway sends", func(t *testing.T) {
		recv := newReceiver(t)
		st := newStack(t, stackOptions{reports: reportsTo(recv.host())})
		c := newCanaries()
		decisions, tokens := st.canaryCalls(t, c)

		for i, id := range decisions {
			if _, ok := recv.waitForRecord(t, id); !ok {
				t.Errorf("within %s the receiver held no record whose %s is call %d's decision, %s:\n%s",
					reportWait, attrDecisionID, i+1, id, st.diagnose())
			}
		}
		exports := recv.exports()
		if len(exports) == 0 {
			t.Fatalf("the receiver got no export at all:\n%s", st.diagnose())
		}
		wantNoSecret(t, "what the gateway exported", bytes.Join(exports, nil), secrets(c, tokens))
	})

	t.Run("nothing sensitive in the Authorizer's log or the rows", func(t *testing.T) {
		st := newStack(t, stackOptions{})
		c := newCanaries()
		decisions, tokens := st.canaryCalls(t, c)

		var rows []string
		for i, id := range decisions {
			row := st.mustResponse(t, "call "+string(rune('1'+i)), id)
			rows = append(rows, row.columns)
		}
		all := secrets(c, tokens)
		wantNoSecret(t, "the authorizer container's log", []byte(st.authorizer.logs()), all)
		wantNoSecret(t, "the calls' decisions.model_response rows", []byte(strings.Join(rows, "\n")), all)
	})
}
