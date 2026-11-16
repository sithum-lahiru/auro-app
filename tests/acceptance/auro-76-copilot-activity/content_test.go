//go:build acceptance

package copilotactivity

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// Requirement: No content reaches the registry.
func TestNoContentReachesTheRegistry(t *testing.T) {
	e := newEnv(t, nil)
	s := e.serve(t)

	t.Run("an unknown field", func(t *testing.T) {
		const content = "Summarise NW-2026-0042"
		sent := prompt("nw-thread-51", "nw-msg-51", newPerson("content"), at(0), atCheck("a5a5", labelPI))
		data, err := json.Marshal(sent)
		if err != nil {
			t.Fatalf("encode the interaction: %v", err)
		}
		var withBody map[string]any
		if err := json.Unmarshal(data, &withBody); err != nil {
			t.Fatalf("decode the interaction: %v", err)
		}
		withBody["body"] = content

		mark := e.authz.mark()
		resp := s.batchBody(t, kindExport, tenant, map[string]any{"interactions": []any{withBody}}, 1)
		switch resp.status {
		case http.StatusBadRequest:
			wantProblem(t, resp, http.StatusBadRequest, "invalid-request")
			if _, ok := e.interaction(t, tenant, sent.ThreadRef, sent.MessageRef); ok {
				t.Error("the batch was refused, but the interaction was recorded")
			}
		case http.StatusOK:
		default:
			t.Fatalf("the batch answered %d, want 400 or 200:\n%s\n%s", resp.status, resp.body, e.authz.unseenReport())
		}

		// Wait for the run's three api.request lines (api-conventions): open, the
		// batch, and closing the run.
		eventually(func() bool { return len(s.r.events("api.request")) >= 3 })

		if strings.Contains(databaseText(t, e.db), content) {
			t.Error("the database holds the prompt's text")
		}
		for _, call := range e.authz.since(mark) {
			if strings.Contains(requestText(t, call.req), content) {
				t.Error("a request to the fake Authorizer holds the prompt's text")
			}
		}
		if strings.Contains(s.r.output(), content) {
			t.Error("the registry's log holds the prompt's text")
		}
	})
}
