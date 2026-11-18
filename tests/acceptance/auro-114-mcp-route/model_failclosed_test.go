//go:build acceptance

package mcproute

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// Requirement: Every model call asks the Authorizer, and fails closed.
//
// This is specs/gateway-decisions/spec.md's requirement, which AURO-114 modifies
// from AURO-8's: the block is now the model listener's, gateways.default, and the
// MCP listener asks the Authorizer through ExtMcp instead, which "Tool lists and
// calls are decided by the Authorizer, and fail closed" covers.
func TestEveryModelCallAsksTheAuthorizerAndFailsClosed(t *testing.T) {
	t.Run("the block", func(t *testing.T) {
		for _, file := range configFiles {
			doc := parseYAML(t, file)
			if ext, ok := dig(doc, "gateways", "default", "extAuthz").(map[string]any); ok {
				wantTheModelListenersBlock(t, file, ext)
			} else {
				t.Errorf("%s's gateways.default sets no extAuthz mapping: %v", file, dig(doc, "gateways", "default", "extAuthz"))
			}
			if size := fmt.Sprint(dig(doc, "frontendPolicies", "http", "maxBufferSize")); size != "16777216" {
				t.Errorf("%s sets frontendPolicies.http.maxBufferSize %s, want 16777216", file, size)
			}
		}
	})

	t.Run("the Authorizer is stopped", func(t *testing.T) {
		s := freshStack(t)
		token := s.intakeAgentToken()

		// The same request with the same token goes through first, so a refusal
		// after the stop is down to the Authorizer's absence, and isn't an answer
		// the gateway kept.
		before := s.postChat(t, token, helloChat("model-x"))
		if before.status != http.StatusOK {
			t.Fatalf("before stopping the Authorizer, the Chat Completions request for model-x with a valid token "+
				"answered %s, want HTTP 200, so a refusal after the stop would prove nothing", before.show())
		}

		mustDocker(t, "stop", "--time", "5", s.authorizer)
		mark := s.providerMark(t)

		what := "the Chat Completions request for model-x with a valid token and the Authorizer stopped"
		resp := s.postChat(t, token, helloChat("model-x"))
		if resp.status != http.StatusForbidden {
			t.Errorf("%s answered %s, want HTTP 403", what, resp.show())
		}
		if body := strings.TrimSpace(string(resp.body)); body != "authorization failed" {
			t.Errorf("%s answered the body %q, want the plain text \"authorization failed\"", what, body)
		}
		if resp.elapsed > time.Second {
			t.Errorf("%s took %v, want 1 second at most", what, resp.elapsed.Round(time.Millisecond))
		}
		if got := s.providerRequestsSince(t, mark); len(got) > 0 {
			t.Errorf("for %s the stub upstream received %s, want no request", what, describe(got))
		}
	})
}

// wantTheModelListenersBlock wants "the block"'s extAuthz, ext, on file's
// gateways.default: host authorizer:9090, gRPC, failureMode deny,
// includeRequestBody.maxRequestBytes 8388608, policies.http.requestTimeout 500ms,
// and no cache.
func wantTheModelListenersBlock(t *testing.T, file string, ext map[string]any) {
	t.Helper()
	where := file + "'s gateways.default.extAuthz"
	if host := text(ext["host"]); host != "authorizer:9090" {
		t.Errorf("%s.host is %v, want authorizer:9090", where, ext["host"])
	}
	protocol, _ := ext["protocol"].(map[string]any)
	if _, grpc := protocol["grpc"]; !grpc || len(protocol) != 1 {
		t.Errorf("%s.protocol is %v, want gRPC", where, ext["protocol"])
	}
	if mode := text(ext["failureMode"]); mode != "deny" {
		t.Errorf("%s.failureMode is %v, want deny", where, ext["failureMode"])
	}
	if size := fmt.Sprint(dig(ext, "includeRequestBody", "maxRequestBytes")); size != "8388608" {
		t.Errorf("%s.includeRequestBody.maxRequestBytes is %s, want 8388608", where, size)
	}
	if timeout := text(dig(ext, "policies", "http", "requestTimeout")); timeout != "500ms" {
		t.Errorf("%s.policies.http.requestTimeout is %v, want 500ms", where, dig(ext, "policies", "http", "requestTimeout"))
	}
	if cache, set := ext["cache"]; set {
		t.Errorf("%s sets cache %v, want none", where, cache)
	}
}

// helloChat is a Chat Completions body for model that says hello, as AURO-8's
// say-hello request does.
func helloChat(model string) map[string]any {
	return map[string]any{
		"model":    model,
		"messages": []any{map[string]any{"role": "user", "content": "Say hello"}},
	}
}

// postChat sends body to the model listener's /v1/chat/completions with token as
// a bearer token, and times the answer.
func (s *stack) postChat(t *testing.T, token string, body map[string]any) reply {
	t.Helper()
	return s.post(t, s.modelBase+"/v1/chat/completions", body, bearer(token))
}

// providerRequests is every request the stub's model providers, models:8091, have
// received, in order. The harness's caseSystem reads only the case system's.
func (s *stack) providerRequests(t *testing.T) []stubRequest {
	t.Helper()
	var got []stubRequest
	for line := range strings.Lines(detached("logs", s.stub).stdout) {
		record, ok := strings.CutPrefix(line, "stub-request ")
		if !ok {
			continue
		}
		var r stubRequest
		if err := json.Unmarshal([]byte(record), &r); err != nil {
			t.Fatalf("the stub wrote a record that isn't JSON: %v\n%s", err, line)
		}
		if r.Listener == "models" {
			got = append(got, r)
		}
	}
	return got
}

// providerMark is how many requests the stub's model providers have received so far.
func (s *stack) providerMark(t *testing.T) int {
	t.Helper()
	return len(s.providerRequests(t))
}

// providerRequestsSince is what the stub's model providers have received since
// mark, once a request still in flight has had half a second to land.
func (s *stack) providerRequestsSince(t *testing.T, mark int) []stubRequest {
	t.Helper()
	time.Sleep(500 * time.Millisecond)
	got := s.providerRequests(t)
	return got[min(mark, len(got)):]
}
