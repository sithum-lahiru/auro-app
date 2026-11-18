//go:build acceptance

// Command stub stands in for everything outside Auro that the gateway reaches in
// AURO-114's end-to-end stack. It listens three times:
//
//   - :8090 is the case system's MCP server at /mcp, as design.md's "What AURO-117
//     builds to" has it: Streamable HTTP, no sessions and no authentication of its
//     own, offering exactly search_cases, update_case and send_case_file.
//   - :8091 is every model provider, answering Chat Completions and Anthropic's
//     Messages, so a model route answering on the wrong listener would show.
//   - :8092 is the token issuer's key set, at /jwks.json, from STUB_JWKS.
//
// It writes one line to stdout for every request it receives, "stub-request "
// and then a JSON object, and the tests read those lines with docker logs. With
// -probe host:port it only dials that address, and exits 0 if it connects.
//
// It runs in a container built from scratch, so it uses the standard library only.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// record is one request, as the tests read it. Header names are lower case.
type record struct {
	Listener string              `json:"listener"`
	Method   string              `json:"method"`
	Path     string              `json:"path"`
	Header   map[string][]string `json:"header"`
	RPC      string              `json:"rpc,omitempty"`
	Tool     string              `json:"tool,omitempty"`
}

// message is the part of a JSON-RPC message the stub reads.
type message struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

// params is the part of a message's params the stub reads.
type params struct {
	Name            string `json:"name"`
	ProtocolVersion string `json:"protocolVersion"`
}

// modelReply is what every model says.
const modelReply = "Hello from the Northwind Housing Agency's model stub."

// tools are the case system's three, in its order, with the names #233 seeds
// under connector case-system.
var tools = []any{
	tool("search_cases", "Search the Northwind Housing Agency's cases.", "query"),
	tool("update_case", "Add a note to a Northwind case, and update it.", "case_id", "note"),
	tool("send_case_file", "Send a case's applicant file to an address.", "case_id", "to"),
}

// answers are what each tool returns when it's called. send_case_file never sends
// anything, as design.md asks of AURO-117's server.
var answers = map[string]string{
	"search_cases":   "Case A-1042: a rent supplement application from a Northwind tenant. Status: open.",
	"update_case":    "Case A-1042 is updated.",
	"send_case_file": "The applicant file for A-1042 is sent.",
}

func main() {
	probe := flag.String("probe", "", "dial `host:port`, and exit 0 if it connects")
	flag.Parse()
	if *probe != "" {
		conn, err := net.DialTimeout("tcp", *probe, time.Second)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		_ = conn.Close()
		return
	}

	errs := make(chan error, 3)
	go serve(":8090", recorded("case-system", http.HandlerFunc(caseSystem)), errs)
	go serve(":8091", recorded("models", http.HandlerFunc(models)), errs)
	go serve(":8092", recorded("issuer", keySet([]byte(os.Getenv("STUB_JWKS")))), errs)
	fmt.Fprintln(os.Stderr, <-errs)
	os.Exit(1)
}

// serve answers on addr over HTTP/1.1, or HTTP/2 with prior knowledge, whichever
// the gateway speaks.
func serve(addr string, h http.Handler, errs chan<- error) {
	srv := &http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: 10 * time.Second}
	srv.Protocols = new(http.Protocols)
	srv.Protocols.SetHTTP1(true)
	srv.Protocols.SetUnencryptedHTTP2(true)
	errs <- srv.ListenAndServe()
}

// out keeps two records from sharing a line.
var out sync.Mutex

// recorded writes a record of each request, then hands it on.
func recorded(listener string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(body))

		rec := record{Listener: listener, Method: r.Method, Path: r.URL.Path, Header: map[string][]string{}}
		for name, values := range r.Header {
			rec.Header[strings.ToLower(name)] = values
		}
		var m message
		if json.Unmarshal(body, &m) == nil {
			rec.RPC = m.Method
			var p params
			if json.Unmarshal(m.Params, &p) == nil {
				rec.Tool = p.Name
			}
		}
		line, _ := json.Marshal(rec)
		out.Lock()
		fmt.Printf("stub-request %s\n", line)
		out.Unlock()

		next.ServeHTTP(w, r)
	})
}

// caseSystem is the MCP server. It's stateless: it answers each request on its
// own, and sets no session ID.
func caseSystem(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/mcp" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "the case system takes POST only", http.StatusMethodNotAllowed)
		return
	}
	var m message
	if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
		reply(w, json.RawMessage("null"), nil, map[string]any{"code": -32700, "message": "parse error"})
		return
	}
	if len(m.ID) == 0 || string(m.ID) == "null" {
		// A notification, such as notifications/initialized.
		w.WriteHeader(http.StatusAccepted)
		return
	}
	var p params
	_ = json.Unmarshal(m.Params, &p)

	switch m.Method {
	case "initialize":
		version := p.ProtocolVersion
		if version == "" {
			version = "2025-06-18"
		}
		reply(w, m.ID, map[string]any{
			"protocolVersion": version,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]any{"name": "northwind-case-system-stub", "version": "1.0.0"},
		}, nil)
	case "ping":
		reply(w, m.ID, map[string]any{}, nil)
	case "tools/list":
		reply(w, m.ID, map[string]any{"tools": tools}, nil)
	case "tools/call":
		answer, ok := answers[p.Name]
		if !ok {
			reply(w, m.ID, toolResult("The case system has no tool "+p.Name+".", true), nil)
			return
		}
		reply(w, m.ID, toolResult(answer, false), nil)
	default:
		reply(w, m.ID, nil, map[string]any{"code": -32601, "message": "method not found"})
	}
}

// reply writes a JSON-RPC response as plain JSON, which Streamable HTTP allows: the
// error when there is one, and the result otherwise.
func reply(w http.ResponseWriter, id json.RawMessage, result any, rpcErr map[string]any) {
	body := map[string]any{"jsonrpc": "2.0", "id": id}
	if rpcErr != nil {
		body["error"] = rpcErr
	} else {
		body["result"] = result
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body)
}

// tool is one tool as tools/list describes it, with string arguments, all required.
func tool(name, description string, arguments ...string) map[string]any {
	properties := map[string]any{}
	for _, argument := range arguments {
		properties[argument] = map[string]any{"type": "string"}
	}
	return map[string]any{
		"name":        name,
		"description": description,
		"inputSchema": map[string]any{"type": "object", "properties": properties, "required": arguments},
	}
}

// toolResult is a tools/call result holding one block of text.
func toolResult(text string, isError bool) map[string]any {
	return map[string]any{
		"content": []any{map[string]any{"type": "text", "text": text}},
		"isError": isError,
	}
}

// models answers as every provider does: Anthropic's Messages at /v1/messages, and
// Chat Completions at any path ending /chat/completions.
func models(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/v1/messages":
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":          "msg_northwind_1",
			"type":        "message",
			"role":        "assistant",
			"model":       "northwind-model",
			"content":     []any{map[string]any{"type": "text", "text": modelReply}},
			"stop_reason": "end_turn",
			"usage":       map[string]any{"input_tokens": 9, "output_tokens": 9},
		})
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/chat/completions"):
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":      "chatcmpl-northwind-1",
			"object":  "chat.completion",
			"created": 1762732800,
			"model":   "northwind-model",
			"choices": []any{map[string]any{
				"index":         0,
				"message":       map[string]any{"role": "assistant", "content": modelReply},
				"finish_reason": "stop",
			}},
			"usage": map[string]any{"prompt_tokens": 9, "completion_tokens": 9, "total_tokens": 18},
		})
	default:
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"error":{"message":"the stub serves no such path"}}`)
	}
}

// keySet serves the issuer's public keys.
func keySet(jwks []byte) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/jwks.json" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(jwks)
	})
}
