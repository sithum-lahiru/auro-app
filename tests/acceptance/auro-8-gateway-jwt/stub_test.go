//go:build acceptance

package gatewayjwt

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// stubModel is the model the caller-check gateway's model-x asks the stub for.
const stubModel = "northwind-stub-model"

// stub is the stub upstream: one server in this process for every provider. It
// answers any path ending /chat/completions in the Chat Completions shape, which
// OpenAI, Azure OpenAI and Ollama share, and records every request it gets.
type stub struct {
	port string
	mu   sync.Mutex
	got  []upstreamRequest
}

// upstreamRequest is one request as the stub received it.
type upstreamRequest struct {
	path   string
	header http.Header
	raw    []byte
	body   map[string]any
}

// route is where the request went: its path and the model its body asks for.
func (r upstreamRequest) route() string { return r.path + " " + text(r.body["model"]) }

func newStub(t *testing.T) *stub {
	t.Helper()
	ln := hostListener(t)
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

// url is where a gateway container reaches the stub.
func (s *stub) url() string { return "http://host.docker.internal:" + s.port }

func (s *stub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	s.mu.Lock()
	s.got = append(s.got, upstreamRequest{path: r.URL.Path, header: r.Header.Clone(), raw: raw, body: body})
	s.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	if r.Method != http.MethodPost || !strings.HasSuffix(r.URL.Path, "/chat/completions") {
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"error":{"message":"the stub serves no such path"}}`)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"id":      "chatcmpl-northwind-1",
		"object":  "chat.completion",
		"created": 1762732800,
		"model":   text(body["model"]),
		"choices": []any{map[string]any{
			"index":         0,
			"message":       map[string]any{"role": "assistant", "content": "Hello from the Northwind Housing Agency."},
			"finish_reason": "stop",
		}},
		"usage": map[string]any{"prompt_tokens": 9, "completion_tokens": 8, "total_tokens": 17},
	})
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

// wantNone is "the stub upstream receives no request".
func (s *stub) wantNone(t *testing.T, what string) {
	t.Helper()
	if got := s.requests(); len(got) != 0 {
		t.Errorf("for %s the stub received %q, want no request", what, describe(got))
	}
}

// describe is each request's route.
func describe(requests []upstreamRequest) []string {
	out := make([]string, 0, len(requests))
	for _, r := range requests {
		out = append(out, r.route())
	}
	return out
}
