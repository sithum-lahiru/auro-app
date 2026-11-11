//go:build acceptance

package llmroutes

import (
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Requirement: A registered name reaches whichever backend the config names.
func TestARegisteredNameReachesWhicheverBackendTheConfigNames(t *testing.T) {
	t.Run("the same request, four backends", func(t *testing.T) {
		s := newStub(t)
		body := sayHello("model-x")
		runs := []struct {
			to   backend
			path string
		}{
			{toOpenAI, "/v1/chat/completions"},
			{toAnthropic, "/v1/messages"},
			{toAzure, "/openai/v1/chat/completions"},
			{toLocal, "/v1/chat/completions"},
		}
		var got, want []string
		for _, run := range runs {
			g := stubbedGateway(t, s, &run.to)
			what := "model-x on " + run.to.provider
			if resp := g.chat(t, body, nil); g.wantStatus(t, what, resp, http.StatusOK) {
				wantContent(t, what, resp)
			}
			got = append(got, describe(s.requests())...)
			want = append(want, run.path+" "+run.to.model)
		}
		if !slices.Equal(got, want) {
			t.Errorf("the stub received, in order:\n %q\nwant:\n %q", got, want)
		}
	})

	t.Run("the shipped routes", func(t *testing.T) {
		s := newStub(t)
		g := stubbedGateway(t, s, nil)
		for _, name := range []string{"model-x", "model-y"} {
			g.wantStatus(t, name, g.chat(t, sayHello(name), nil), http.StatusOK)
		}
		want := []string{"/v1/chat/completions gpt-4o-2024-11-20", "/openai/v1/chat/completions gpt-4o"}
		if got := describe(s.requests()); !slices.Equal(got, want) {
			t.Errorf("the stub received, in order:\n %q\nwant:\n %q", got, want)
		}
	})

	t.Run("Anthropic's request and reply are translated", func(t *testing.T) {
		s := newStub(t)
		g := stubbedGateway(t, s, &toAnthropic)

		resp := g.chat(t, withSystem("model-x"), nil)
		if g.wantStatus(t, "the plain call", resp, http.StatusOK) {
			if object := dig(decodeJSON(resp.body), "object"); object != "chat.completion" {
				t.Errorf("the plain call answered object %v, want chat.completion:\n%s", object, resp.body)
			}
		}
		wantMessagesRequest(t, "the plain call", s.take(t, "the plain call"))

		resp = g.chat(t, streamed("model-x"), nil)
		if g.wantStatus(t, "the streamed call", resp, http.StatusOK) {
			wantChunks(t, "the streamed call", resp)
		}
		wantMessagesRequest(t, "the streamed call", s.take(t, "the streamed call"))

		resp = g.chat(t, forcedTool("model-x"), nil)
		if g.wantStatus(t, "the tool call", resp, http.StatusOK) {
			name := dig(decodeJSON(resp.body), "choices", 0, "message", "tool_calls", 0, "function", "name")
			if name != toolName {
				t.Errorf("the tool call answered tool_calls[0].function.name %v, want %s:\n%s", name, toolName, resp.body)
			}
		}
		req := s.take(t, "the tool call")
		wantMessagesRequest(t, "the tool call", req)
		tool := dig(req.body, "tools", 0)
		if dig(tool, "name") != toolName {
			t.Errorf("the stub received tools %v, want %s first", req.body["tools"], toolName)
		}
		if schema, ok := dig(tool, "input_schema").(map[string]any); !ok || len(schema) == 0 {
			t.Errorf("the stub received the tool as %v, want it with an input_schema", tool)
		}
	})
}

// Requirement: Only registered names answer.
func TestOnlyRegisteredNamesAnswer(t *testing.T) {
	t.Run("an unknown model", func(t *testing.T) {
		s := newStub(t)
		g := stubbedGateway(t, s, nil)
		// The second is model-x's own model at OpenAI, which isn't a registered name.
		for _, name := range []string{"not-a-model", "gpt-4o-2024-11-20"} {
			resp := g.chat(t, sayHello(name), nil)
			if !g.wantStatus(t, name, resp, http.StatusNotFound) {
				continue
			}
			if code := dig(decodeJSON(resp.body), "error", "code"); code != "model_not_found" {
				t.Errorf("%s answered error.code %v, want model_not_found:\n%s", name, code, resp.body)
			}
		}
		if got := s.requests(); len(got) != 0 {
			t.Errorf("the stub received %q, want nothing", describe(got))
		}
	})

	t.Run("the models are listed", func(t *testing.T) {
		for _, file := range configFiles {
			t.Run(filepath.Base(file), func(t *testing.T) {
				g := create(t, exampleLaunch(t, file))
				g.start(t)
				resp := g.models(t)
				if !g.wantStatus(t, "GET /v1/models", resp, http.StatusOK) {
					return
				}
				var ids []string
				for _, model := range list(dig(decodeJSON(resp.body), "data")) {
					ids = append(ids, text(dig(model, "id")))
				}
				slices.Sort(ids)
				ids = slices.Compact(ids)
				if want := []string{"model-x", "model-y"}; !slices.Equal(ids, want) {
					t.Errorf("GET /v1/models lists the set %q, want %q:\n%s", ids, want, resp.body)
				}
			})
		}
	})
}

// wantContent wants a Chat Completions reply with a non-empty
// choices[0].message.content.
func wantContent(t *testing.T, what string, resp reply) {
	t.Helper()
	content := text(dig(decodeJSON(resp.body), "choices", 0, "message", "content"))
	if strings.TrimSpace(content) == "" {
		t.Errorf("%s answered with no choices[0].message.content:\n%s", what, resp.body)
	}
}

// wantChunks wants a stream of chat.completion.chunk events ending in [DONE].
func wantChunks(t *testing.T, what string, resp reply) {
	t.Helper()
	var events []string
	for line := range strings.Lines(string(resp.body)) {
		if data, ok := strings.CutPrefix(strings.TrimRight(line, "\r\n"), "data:"); ok {
			events = append(events, strings.TrimSpace(data))
		}
	}
	if len(events) < 2 || events[len(events)-1] != "[DONE]" {
		t.Errorf("%s answered %d events, want chunks ending in [DONE]:\n%s", what, len(events), resp.body)
		return
	}
	for _, event := range events[:len(events)-1] {
		if object := dig(decodeJSON([]byte(event)), "object"); object != "chat.completion.chunk" {
			t.Errorf("%s sent an event whose object is %v, want chat.completion.chunk: %s", what, object, event)
		}
	}
}

// wantMessagesRequest wants what Anthropic's Messages API needs: its path, the system
// message's text lifted into system, and a max_tokens.
func wantMessagesRequest(t *testing.T, what string, req upstreamRequest) {
	t.Helper()
	if req.path != "/v1/messages" {
		t.Errorf("for %s the stub received %s, want /v1/messages", what, req.path)
	}
	if !strings.Contains(systemOf(req.body["system"]), systemText) {
		t.Errorf("for %s the stub received system %v, want the system message's text", what, req.body["system"])
	}
	if n, ok := req.body["max_tokens"].(float64); !ok || n <= 0 {
		t.Errorf("for %s the stub received max_tokens %v, want a positive number", what, req.body["max_tokens"])
	}
}

// systemOf is Anthropic's system field as text, whether it's a string or a list of
// text blocks.
func systemOf(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	var b strings.Builder
	for _, block := range list(v) {
		b.WriteString(text(dig(block, "text")))
	}
	return b.String()
}
