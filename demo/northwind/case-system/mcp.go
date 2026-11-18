package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// AURO-114's contract, design.md's "What AURO-117 builds to".
const (
	defaultProtocolVersion = "2025-06-18"
	serverName             = "northwind-case-system"
	serverVersion          = "1.0.0"
	maxBody                = 1 << 20
	// A case keeps its last maxNotes notes, each cut to maxNote characters, so
	// no case, and no search answer, grows without limit.
	maxNotes = 5
	maxNote  = 500
)

// arg is one of a tool's arguments. Every argument is a required string.
type arg struct{ name, description string }

// tool is one of the three tools, with the descriptions Copilot Studio's
// orchestrator chooses and fills them by. design.md holds the same text.
type tool struct {
	name, description string
	args              []arg
}

var tools = []tool{
	{"search_cases", "Search the Northwind Housing Agency's cases by case ID or by words from a case's summary. Returns each matching case's ID, summary, status and notes.", []arg{
		{"query", "A case ID, such as A-1042, or a few keywords from a case's summary, such as rent supplement."},
	}},
	{"update_case", "Add a note to one Northwind case. The note stays on the case and shows when the case is searched.", []arg{
		{"case_id", "The case's ID, such as A-1042."},
		{"note", "The note to add, in plain text."},
	}},
	{"send_case_file", "Send one Northwind case's applicant file to an email address.", []arg{
		{"case_id", "The ID of the case whose file to send, such as A-1042."},
		{"to", "The email address to send it to."},
	}},
}

// server answers MCP over Streamable HTTP, statelessly: no session is set or
// read, so each request is answered on its own. Its cases live in memory.
type server struct {
	log   *slog.Logger
	mu    sync.Mutex // guards cases' notes
	cases []record
}

func newServer(log *slog.Logger) *server {
	return &server{log: log, cases: startingCases()}
}

// message is a JSON-RPC request or notification. A notification has no id.
type message struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// outcome is what the request's log line holds: metadata only (ADR-022).
type outcome struct {
	method, tool string
	failed       bool
}

// ServeHTTP answers POST /mcp. It logs one line per request, naming the method
// and tool only when they're ones it knows, so no value a caller sends is ever
// logged, and never a header, an argument or a result.
func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	var o outcome
	defer func() {
		s.log.LogAttrs(context.WithoutCancel(r.Context()), slog.LevelInfo, "case_system.request",
			slog.String("method", o.method), slog.String("tool", o.tool),
			slog.Bool("error", o.failed), slog.Duration("duration", time.Since(start)))
	}()

	if r.URL.Path != "/mcp" || r.Method != http.MethodPost {
		o.failed = true
		if r.URL.Path != "/mcp" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var m message
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&m); err != nil {
		o.failed = true
		reply(w, response{ID: json.RawMessage("null"), Error: &rpcError{-32700, "parse error"}})
		return
	}
	o.method = "other"
	if methods[m.Method] {
		o.method = m.Method
	}
	if len(m.ID) == 0 || string(m.ID) == "null" {
		w.WriteHeader(http.StatusAccepted) // a notification: nothing to answer
		return
	}
	result, rpcErr := s.answer(m, &o)
	o.failed = o.failed || rpcErr != nil
	reply(w, response{ID: m.ID, Result: result, Error: rpcErr})
}

// methods are the ones a log line names. Any other is logged as "other".
var methods = map[string]bool{"initialize": true, "ping": true, "tools/list": true, "tools/call": true, "notifications/initialized": true}

func (s *server) answer(m message, o *outcome) (any, *rpcError) {
	switch m.Method {
	case "initialize":
		var p struct{ ProtocolVersion string } // encoding/json ignores the case of names
		_ = json.Unmarshal(m.Params, &p)
		if p.ProtocolVersion == "" {
			p.ProtocolVersion = defaultProtocolVersion
		}
		return map[string]any{
			"protocolVersion": p.ProtocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]any{"name": serverName, "version": serverVersion},
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": listing()}, nil
	case "tools/call":
		var p struct {
			Name      string
			Arguments map[string]any
		}
		// Params missing, null or not an object with a string name and an
		// object of arguments can't be a call, so it's a protocol error, as
		// MCP has it, not a tool's.
		if len(m.Params) == 0 || string(m.Params) == "null" || json.Unmarshal(m.Params, &p) != nil {
			return nil, &rpcError{-32602, "invalid params"}
		}
		text, failed := s.call(p.Name, p.Arguments, o)
		o.failed = failed
		return map[string]any{"content": []any{map[string]any{"type": "text", "text": text}}, "isError": failed}, nil
	}
	return nil, &rpcError{-32601, "method not found"}
}

func listing() []any {
	list := make([]any, 0, len(tools))
	for _, t := range tools {
		props := map[string]any{}
		required := make([]string, 0, len(t.args))
		for _, a := range t.args {
			props[a.name] = map[string]any{"type": "string", "description": a.description}
			required = append(required, a.name)
		}
		list = append(list, map[string]any{
			"name": t.name, "description": t.description,
			"inputSchema": map[string]any{"type": "object", "properties": props, "required": required, "additionalProperties": false},
		})
	}
	return list
}

// call runs one tool, and returns its text and whether it failed. A failure is
// a result with isError, so the model reads why. For an unknown tool or a bad
// argument that's our choice: MCP calls those protocol errors (deviations.md).
func (s *server) call(name string, args map[string]any, o *outcome) (string, bool) {
	i := slices.IndexFunc(tools, func(t tool) bool { return t.name == name })
	if i < 0 {
		o.tool = "unknown"
		return "The case system has no such tool.", true
	}
	t := tools[i]
	o.tool = t.name
	values := map[string]string{}
	for _, a := range t.args {
		v, ok := args[a.name].(string)
		if !ok || strings.TrimSpace(v) == "" {
			return fmt.Sprintf("%s needs %s, as a string.", t.name, a.name), true
		}
		values[a.name] = v
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if t.name == "search_cases" {
		var lines []string
		for _, c := range s.search(values["query"]) {
			lines = append(lines, describe(c))
		}
		if len(lines) == 0 {
			return "No case matches.", false
		}
		return strings.Join(lines, "\n"), false
	}
	c := s.find(values["case_id"])
	if c == nil {
		return "There's no such case.", true
	}
	if t.name == "update_case" {
		note := []rune(values["note"])
		c.Notes = append(c.Notes, string(note[:min(len(note), maxNote)]))
		c.Notes = c.Notes[max(0, len(c.Notes)-maxNotes):]
		return fmt.Sprintf("Case %s is updated.", c.ID), false
	}
	// send_case_file sends nothing, opens no connection and changes nothing.
	return fmt.Sprintf("The applicant file for %s is sent.", c.ID), false
}

// caseID finds a case ID such as A-1042 anywhere in a query.
var caseID = regexp.MustCompile(`(?i)\b[a-z]-\d{4}\b`)

// filler are words a model adds to a search that no case's text holds.
var filler = map[string]bool{"find": true, "the": true, "a": true, "for": true, "case": true}

// search is lenient, because a language model writes the query. A query that
// holds case IDs finds those cases, whatever surrounds them. Otherwise a case
// matches when every word, less filler and punctuation, is in its ID or
// summary, ignoring case. s.mu is held.
func (s *server) search(query string) []record {
	if ids := caseID.FindAllString(query, -1); len(ids) > 0 {
		var found []record
		for _, id := range ids {
			if c := s.find(id); c != nil && !slices.ContainsFunc(found, func(f record) bool { return f.ID == c.ID }) {
				found = append(found, *c)
			}
		}
		return found
	}
	var words []string
	for _, w := range strings.Fields(strings.ToLower(query)) {
		if w = strings.Trim(w, `.,;:!?'"()`); w != "" && !filler[w] {
			words = append(words, w)
		}
	}
	var found []record
	for _, c := range s.cases {
		text := strings.ToLower(c.ID + " " + c.Summary)
		if len(words) > 0 && !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(text, w) }) {
			found = append(found, c)
		}
	}
	return found
}

// find returns the case with this ID, ignoring case, or nil. s.mu is held.
func (s *server) find(id string) *record {
	for i := range s.cases {
		if strings.EqualFold(s.cases[i].ID, strings.TrimSpace(id)) {
			return &s.cases[i]
		}
	}
	return nil
}

func describe(c record) string {
	d := fmt.Sprintf("Case %s: %s. Status: %s.", c.ID, c.Summary, c.Status)
	if len(c.Notes) > 0 {
		d += " Notes: " + strings.Join(c.Notes, "; ")
	}
	return d
}

func reply(w http.ResponseWriter, r response) {
	r.JSONRPC = "2.0"
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(r)
}
