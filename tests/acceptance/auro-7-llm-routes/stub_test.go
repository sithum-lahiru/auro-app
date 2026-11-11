//go:build acceptance

package llmroutes

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"
)

// backend is where a model points: a provider's name in llm.providers, and the model
// asked of it.
type backend struct{ provider, model string }

// The four backends, with the model IDs design.md's decision 3 gives them. The local
// one asks for the model deploy/.env.example names; the stub takes any.
var (
	toOpenAI    = backend{"openai", "gpt-4o-2024-11-20"}
	toAnthropic = backend{"anthropic", "claude-sonnet-4-5-20250929"}
	toAzure     = backend{"azure", "gpt-4o"}
	toLocal     = backend{"local", "qwen2.5:0.5b"}
)

// What the calls and the replies say. Every prompt carries promptCanary, and every
// reply carries replyCanary.
var (
	prompt     = "Say hello to the Northwind Housing Agency's tenancy team. " + promptCanary
	systemText = "You answer for the Northwind Housing Agency. " + promptCanary
	replyText  = "Hello from the Northwind Housing Agency. " + replyCanary
)

// toolName is the one function the forced-tool call offers.
const toolName = "lookup_tenancy"

// Request bodies.

// sayHello is the plain Chat Completions body, for model.
func sayHello(model string) map[string]any {
	return map[string]any{
		"model":    model,
		"messages": []any{map[string]any{"role": "user", "content": prompt}},
	}
}

// withSystem is a body with a system message and a user message.
func withSystem(model string) map[string]any {
	return map[string]any{
		"model": model,
		"messages": []any{
			map[string]any{"role": "system", "content": systemText},
			map[string]any{"role": "user", "content": prompt},
		},
	}
}

// streamed is withSystem with "stream": true.
func streamed(model string) map[string]any {
	body := withSystem(model)
	body["stream"] = true
	return body
}

// forcedTool is withSystem with one function in tools and a tool_choice naming it.
func forcedTool(model string) map[string]any {
	body := withSystem(model)
	body["tools"] = []any{map[string]any{
		"type": "function",
		"function": map[string]any{
			"name":        toolName,
			"description": "Look up a Northwind Housing Agency tenancy by its case number.",
			"parameters": map[string]any{
				"type":       "object",
				"properties": map[string]any{"case_number": map[string]any{"type": "string"}},
				"required":   []any{"case_number"},
			},
		},
	}}
	body["tool_choice"] = map[string]any{"type": "function", "function": map[string]any{"name": toolName}}
	return body
}

// The stub.

// stub is one upstream for every provider, in this process. It answers by path:
// /v1/messages in the shape of Anthropic's Messages API, and any path ending
// /chat/completions in the Chat Completions shape that OpenAI, Azure OpenAI and
// Ollama share. It records every request it gets.
type stub struct {
	port string
	mu   sync.Mutex
	got  []upstreamRequest
}

// upstreamRequest is one request as the stub received it.
type upstreamRequest struct {
	path   string
	header http.Header
	body   map[string]any
}

func newStub(t *testing.T) *stub {
	t.Helper()
	ln := stubListener(t)
	_, port, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatalf("read the stub's port: %v", err)
	}
	s := &stub{port: port}
	srv := &http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second}
	// HTTP/1.1, or HTTP/2 with prior knowledge, whichever the gateway speaks.
	srv.Protocols = new(http.Protocols)
	srv.Protocols.SetHTTP1(true)
	srv.Protocols.SetUnencryptedHTTP2(true)
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return s
}

// stubListener listens where a container reaches this host as host.docker.internal,
// mapped to host-gateway. On Linux that is the default bridge's gateway address,
// which is one of this host's own, so only containers reach the stub. Docker
// Desktop instead forwards host.docker.internal to this machine's loopback, and the
// bridge's address isn't local there, so that listen fails and loopback is used.
func stubListener(t *testing.T) net.Listener {
	t.Helper()
	bridge := docker(t, "network", "inspect", "bridge", "--format", "{{range .IPAM.Config}}{{.Gateway}} {{end}}")
	if !bridge.failed {
		for _, addr := range strings.Fields(bridge.stdout) {
			if ip := net.ParseIP(addr); ip == nil || ip.To4() == nil {
				continue
			}
			if ln, err := net.Listen("tcp", net.JoinHostPort(addr, "0")); err == nil {
				return ln
			}
		}
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen for the stub: %v", err)
	}
	return ln
}

// url is where a gateway container reaches the stub.
func (s *stub) url() string { return "http://host.docker.internal:" + s.port }

func (s *stub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	s.mu.Lock()
	s.got = append(s.got, upstreamRequest{path: r.URL.Path, header: r.Header.Clone(), body: body})
	s.mu.Unlock()

	model := text(body["model"])
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/v1/messages":
		if body["stream"] == true {
			anthropicStream(w, model)
		} else {
			anthropicMessage(w, model, body)
		}
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/chat/completions"):
		chatCompletion(w, model)
	default:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"error":{"message":"the stub serves no such path"}}`)
	}
}

// requests is what the stub has received since it was last reset, in order.
func (s *stub) requests() []upstreamRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.got)
}

func (s *stub) reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.got = nil
}

// take wants exactly one request since the last reset, returns it, and resets.
func (s *stub) take(t *testing.T, what string) upstreamRequest {
	t.Helper()
	s.mu.Lock()
	got := s.got
	s.got = nil
	s.mu.Unlock()
	if len(got) != 1 {
		t.Fatalf("for %s the stub received %d requests, want 1: %q", what, len(got), describe(got))
	}
	return got[0]
}

// describe is each request's path and the model its body asks for.
func describe(requests []upstreamRequest) []string {
	out := make([]string, 0, len(requests))
	for _, r := range requests {
		out = append(out, r.path+" "+text(r.body["model"]))
	}
	return out
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// chatCompletion is a Chat Completions reply.
func chatCompletion(w http.ResponseWriter, model string) {
	writeJSON(w, map[string]any{
		"id":      "chatcmpl-northwind-1",
		"object":  "chat.completion",
		"created": 1762732800,
		"model":   model,
		"choices": []any{map[string]any{
			"index":         0,
			"message":       map[string]any{"role": "assistant", "content": replyText},
			"finish_reason": "stop",
		}},
		"usage": map[string]any{"prompt_tokens": 14, "completion_tokens": 9, "total_tokens": 23},
	})
}

// anthropicMessage is a Messages reply: a tool_use block when the request offers
// tools, naming the tool that tool_choice names, and a text block otherwise.
func anthropicMessage(w http.ResponseWriter, model string, body map[string]any) {
	content := []any{map[string]any{"type": "text", "text": replyText}}
	stop := "end_turn"
	if tools := list(body["tools"]); len(tools) > 0 {
		name := text(dig(body, "tool_choice", "name"))
		if name == "" {
			name = text(dig(tools[0], "name"))
		}
		content = []any{map[string]any{
			"type":  "tool_use",
			"id":    "toolu_northwind_1",
			"name":  name,
			"input": map[string]any{"case_number": replyCanary},
		}}
		stop = "tool_use"
	}
	writeJSON(w, map[string]any{
		"id":            "msg_northwind_1",
		"type":          "message",
		"role":          "assistant",
		"model":         model,
		"content":       content,
		"stop_reason":   stop,
		"stop_sequence": nil,
		"usage":         map[string]any{"input_tokens": 14, "output_tokens": 9},
	})
}

// anthropicStream is a streamed Messages reply, event by event.
func anthropicStream(w http.ResponseWriter, model string) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	flusher := http.NewResponseController(w)
	message := map[string]any{
		"id":            "msg_northwind_2",
		"type":          "message",
		"role":          "assistant",
		"model":         model,
		"content":       []any{},
		"stop_reason":   nil,
		"stop_sequence": nil,
		"usage":         map[string]any{"input_tokens": 14, "output_tokens": 1},
	}
	textBlock := map[string]any{"type": "text", "text": ""}
	textDelta := map[string]any{"type": "text_delta", "text": replyText}
	stopDelta := map[string]any{"stop_reason": "end_turn", "stop_sequence": nil}
	events := []struct {
		name string
		data map[string]any
	}{
		{"message_start", map[string]any{"type": "message_start", "message": message}},
		{"content_block_start", map[string]any{"type": "content_block_start", "index": 0, "content_block": textBlock}},
		{"content_block_delta", map[string]any{"type": "content_block_delta", "index": 0, "delta": textDelta}},
		{"content_block_stop", map[string]any{"type": "content_block_stop", "index": 0}},
		{"message_delta", map[string]any{"type": "message_delta", "delta": stopDelta, "usage": map[string]any{"output_tokens": 9}}},
		{"message_stop", map[string]any{"type": "message_stop"}},
	}
	for _, event := range events {
		data, _ := json.Marshal(event.data)
		_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event.name, data)
		_ = flusher.Flush()
	}
}

// The stubbed gateway.

// stubbedConfig is design.md's stubbed gateway: a copy of the shipped config.yaml
// with three changes, all in llm.providers. Each provider gets a baseUrl at the
// stub, ending /v1 for OpenAI and Anthropic and with no path for Azure. The azure
// provider gets a static key in defaults.auth, because a baseUrl drops Azure's
// default credential. And a fourth provider, local, is added at the stub ending /v1,
// as the laptop file's is. The models and the apiKey lines are left alone.
func stubbedConfig(t *testing.T, s *stub) map[string]any {
	t.Helper()
	doc := parseYAML(t, shippedConfig)
	llm, ok := doc["llm"].(map[string]any)
	if !ok {
		t.Fatalf("%s has no llm mapping", shippedConfig)
	}
	declared := list(llm["providers"])
	if len(declared) == 0 {
		t.Fatalf("%s declares no llm.providers", shippedConfig)
	}
	for _, entry := range declared {
		p, ok := entry.(map[string]any)
		if !ok {
			t.Fatalf("an entry of %s's llm.providers isn't a mapping: %v", shippedConfig, entry)
		}
		params, ok := p["params"].(map[string]any)
		if !ok {
			params = map[string]any{}
			p["params"] = params
		}
		switch p["provider"] {
		case "openAI", "anthropic":
			params["baseUrl"] = s.url() + "/v1"
		case "azure":
			params["baseUrl"] = s.url()
			defaults, ok := p["defaults"].(map[string]any)
			if !ok {
				defaults = map[string]any{}
				p["defaults"] = defaults
			}
			defaults["auth"] = map[string]any{"key": azureKey}
		default:
			t.Fatalf("%s declares provider %v of kind %v; the stubbed gateway knows openAI, anthropic and azure",
				shippedConfig, p["name"], p["provider"])
		}
	}
	llm["providers"] = append(declared, map[string]any{
		"name":     "local",
		"provider": "ollama",
		"params":   map[string]any{"baseUrl": s.url() + "/v1"},
	})
	return doc
}

// pointModel changes a model's provider.reference and params.model and nothing else,
// which is the ticket's "changing only config".
func pointModel(t *testing.T, doc map[string]any, name string, to backend) {
	t.Helper()
	for _, entry := range models(doc) {
		m, ok := entry.(map[string]any)
		if !ok || m["name"] != name {
			continue
		}
		provider, ok := m["provider"].(map[string]any)
		if !ok || provider["reference"] == nil {
			t.Fatalf("%s's %s has no provider.reference", shippedConfig, name)
		}
		params, ok := m["params"].(map[string]any)
		if !ok || params["model"] == nil {
			t.Fatalf("%s's %s has no params.model", shippedConfig, name)
		}
		provider["reference"] = to.provider
		params["model"] = to.model
		return
	}
	t.Fatalf("%s has no model named %s", shippedConfig, name)
}

// stubbedEnv is the stubbed gateway's environment: the three variables the shipped
// file names, with the test's own keys, and a session key.
func stubbedEnv() map[string]string {
	return map[string]string{
		"OPENAI_API_KEY":        openAIKey,
		"ANTHROPIC_API_KEY":     anthropicKey,
		"AZURE_OPENAI_RESOURCE": "northwind-housing-test",
		"SESSION_KEY":           sessionKey,
	}
}

// stubbedGateway starts the stubbed gateway against s, with model-x pointed at to
// when to isn't nil, and then clears what the stub has received. When the test
// ends, the gateway's log is checked for the canaries and the keys, so every
// stubbed call is a case of "nothing sensitive in the log" too.
func stubbedGateway(t *testing.T, s *stub, to *backend) *gateway {
	t.Helper()
	doc := stubbedConfig(t, s)
	if to != nil {
		pointModel(t, doc, "model-x", *to)
	}
	config, err := yaml.Marshal(doc)
	if err != nil {
		t.Fatalf("write the stubbed config: %v", err)
	}
	g := create(t, launch{image: pinnedImage(t), config: config, env: stubbedEnv()})
	// Registered after create's removal, so it runs first, while the container is there.
	t.Cleanup(func() {
		time.Sleep(time.Second) // for the last request's log line
		g.wantNothingSensitive(t)
	})
	g.start(t)
	s.reset()
	return g
}
