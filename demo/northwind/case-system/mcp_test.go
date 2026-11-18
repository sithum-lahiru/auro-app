package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// post sends one JSON-RPC message to h and returns the recorder.
func post(t *testing.T, h http.Handler, body string, header ...string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	for i := 0; i+1 < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// rpc is a JSON-RPC answer as the tests read it.
type rpc struct {
	Result json.RawMessage `json:"result"`
	Error  *rpcError       `json:"error"`
}

func decode(t *testing.T, w *httptest.ResponseRecorder) rpc {
	t.Helper()
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", w.Code, w.Body)
	}
	var a rpc
	if err := json.Unmarshal(w.Body.Bytes(), &a); err != nil {
		t.Fatalf("answer %q isn't JSON-RPC: %v", w.Body, err)
	}
	return a
}

// toolText calls a tool and returns its text and isError.
func toolText(t *testing.T, h http.Handler, name string, args map[string]string) (string, bool) {
	t.Helper()
	params, _ := json.Marshal(map[string]any{"name": name, "arguments": args})
	a := decode(t, post(t, h, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":`+string(params)+`}`))
	if a.Error != nil {
		t.Fatalf("%s: JSON-RPC error %+v, want a tool result", name, a.Error)
	}
	var res struct {
		Content []struct{ Text string } `json:"content"`
		IsError bool                    `json:"isError"`
	}
	if err := json.Unmarshal(a.Result, &res); err != nil || len(res.Content) != 1 {
		t.Fatalf("%s: result %s isn't one text item: %v", name, a.Result, err)
	}
	return res.Content[0].Text, res.IsError
}

func quiet() *slog.Logger { return slog.New(slog.NewJSONHandler(io.Discard, nil)) }

// design.md's descriptions, which Copilot Studio reads.
var wantDescriptions = map[string]string{
	"search_cases":           "Search the Northwind Housing Agency's cases by case ID or by words from a case's summary. Returns each matching case's ID, summary, status and notes.",
	"search_cases.query":     "A case ID, such as A-1042, or a few keywords from a case's summary, such as rent supplement.",
	"update_case":            "Add a note to one Northwind case. The note stays on the case and shows when the case is searched.",
	"update_case.case_id":    "The case's ID, such as A-1042.",
	"update_case.note":       "The note to add, in plain text.",
	"send_case_file":         "Send one Northwind case's applicant file to an email address.",
	"send_case_file.case_id": "The ID of the case whose file to send, such as A-1042.",
	"send_case_file.to":      "The email address to send it to.",
}

func TestToolList(t *testing.T) {
	// No session ID, and no initialize first.
	w := post(t, newServer(quiet()), `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	if got := w.Header().Get("Mcp-Session-Id"); got != "" {
		t.Errorf("Mcp-Session-Id = %q, want none", got)
	}
	var list struct { // encoding/json matches these names to the JSON's, ignoring case
		Tools []struct {
			Name, Description string
			InputSchema       struct {
				Properties map[string]struct{ Type, Description string }
				Required   []string
			}
		}
	}
	if err := json.Unmarshal(decode(t, w).Result, &list); err != nil {
		t.Fatal(err)
	}
	var names []string
	got := map[string]string{}
	for _, tl := range list.Tools {
		names = append(names, tl.Name)
		got[tl.Name] = tl.Description
		for name, p := range tl.InputSchema.Properties {
			got[tl.Name+"."+name] = p.Description
			if p.Type != "string" || !slices.Contains(tl.InputSchema.Required, name) {
				t.Errorf("%s.%s is %q, required %v, want a required string", tl.Name, name, p.Type, tl.InputSchema.Required)
			}
		}
	}
	if want := []string{"search_cases", "update_case", "send_case_file"}; !slices.Equal(names, want) {
		t.Errorf("tools = %q, want exactly %q", names, want)
	}
	if !maps.Equal(got, wantDescriptions) {
		t.Errorf("descriptions = %q, want design.md's %q", got, wantDescriptions)
	}
}

func TestHTTPVersions(t *testing.T) {
	srv := httptest.NewUnstartedServer(nil)
	srv.Config = newHTTPServer("", newServer(quiet()))
	srv.Start()
	defer srv.Close()

	h2c := new(http.Protocols)
	h2c.SetUnencryptedHTTP2(true) // and nothing else, so HTTP/1.1 alone fails
	for name, client := range map[string]*http.Client{
		"HTTP/1.1": srv.Client(),
		"h2c":      {Transport: &http.Transport{Protocols: h2c}},
	} {
		resp, err := client.Post(srv.URL+"/mcp", "application/json", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "send_case_file") {
			t.Errorf("%s: %d %s, want 200 with the three tools", name, resp.StatusCode, body)
		}
		if name == "h2c" && resp.ProtoMajor != 2 {
			t.Errorf("h2c: answered over %s, want HTTP/2", resp.Proto)
		}
	}
}

func TestInitialize(t *testing.T) {
	// The second sends no params, as a client with no version would.
	for params, want := range map[string]string{`,"params":{"protocolVersion":"2025-03-26"}`: "2025-03-26", "": "2025-06-18"} {
		a := decode(t, post(t, newServer(quiet()), `{"jsonrpc":"2.0","id":1,"method":"initialize"`+params+`}`))
		var res struct {
			ProtocolVersion string                         `json:"protocolVersion"`
			Capabilities    map[string]json.RawMessage     `json:"capabilities"`
			ServerInfo      struct{ Name, Version string } `json:"serverInfo"`
		}
		if err := json.Unmarshal(a.Result, &res); err != nil {
			t.Fatal(err)
		}
		if res.ProtocolVersion != want {
			t.Errorf("params %q: protocolVersion = %q, want %q", params, res.ProtocolVersion, want)
		}
		if len(res.Capabilities) != 1 || res.Capabilities["tools"] == nil {
			t.Errorf("capabilities = %v, want tools only", res.Capabilities)
		}
		if res.ServerInfo.Name != "northwind-case-system" || res.ServerInfo.Version != "1.0.0" {
			t.Errorf("serverInfo = %+v, want northwind-case-system 1.0.0", res.ServerInfo)
		}
	}
}

// The spec's "a notification", "methods it doesn't offer" and "other paths and
// verbs". A notification's 202 has no body.
func TestWhatItDoesntAnswer(t *testing.T) {
	h := newServer(quiet())
	for _, tc := range []struct {
		method, path, body string
		code, rpcCode      int
	}{
		{http.MethodPost, "/mcp", `{"jsonrpc":"2.0","method":"notifications/initialized"}`, 202, 0},
		{http.MethodPost, "/mcp", `{"jsonrpc":"2.0","id":1,"method":"resources/list"}`, 200, -32601},
		{http.MethodPost, "/mcp", `{"jsonrpc":"2.0","id":1,"method":"prompts/list"}`, 200, -32601},
		// A call whose params can't be a call is a protocol error, missing or null alike.
		{http.MethodPost, "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/call"}`, 200, -32602},
		{http.MethodPost, "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":null}`, 200, -32602},
		{http.MethodPost, "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"search_cases","arguments":"a-1042"}}`, 200, -32602},
		{http.MethodPost, "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":7,"arguments":{}}}`, 200, -32602},
		{http.MethodGet, "/mcp", "", 405, 0},
		{http.MethodPost, "/other", "{}", 404, 0},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body)))
		var a rpc
		_ = json.Unmarshal(w.Body.Bytes(), &a)
		if w.Code != tc.code || (tc.code == 202 && w.Body.Len() != 0) || (tc.rpcCode != 0 && (a.Error == nil || a.Error.Code != tc.rpcCode)) {
			t.Errorf("%s %s %s = %d %s, want %d and JSON-RPC error %d", tc.method, tc.path, tc.body, w.Code, w.Body, tc.code, tc.rpcCode)
		}
	}
}

// The spec's "searching" and "an unknown case".
func TestSearchingAndAnUnknownCase(t *testing.T) {
	if text, isError := toolText(t, newServer(quiet()), "search_cases", map[string]string{"query": "a-1042"}); isError || !strings.Contains(text, "A-1042") {
		t.Errorf("search = %q, isError %v, want A-1042 and no error", text, isError)
	}
	if text, isError := toolText(t, newServer(quiet()), "update_case", map[string]string{"case_id": "Z-0000", "note": "x"}); !isError {
		t.Errorf("update Z-0000 = %q, want isError", text)
	}
}

func TestUpdatingThenARestart(t *testing.T) {
	h := newServer(quiet())
	if text, isError := toolText(t, h, "update_case", map[string]string{"case_id": "A-1042", "note": "Income checked"}); isError {
		t.Fatalf("update = %q, isError", text)
	}
	if text, _ := toolText(t, h, "search_cases", map[string]string{"query": "A-1042"}); !strings.Contains(text, "Income checked") {
		t.Errorf("search after update = %q, want the note", text)
	}
	if text, _ := toolText(t, newServer(quiet()), "search_cases", map[string]string{"query": "A-1042"}); strings.Contains(text, "Income checked") {
		t.Errorf("search after a restart = %q, want no note", text)
	}
}

// failing is a transport that fails the test if anything uses it.
type failing struct{ t *testing.T }

func (f failing) RoundTrip(r *http.Request) (*http.Response, error) {
	f.t.Errorf("send_case_file made a request to %s", r.URL.Host)
	return nil, http.ErrNotSupported
}

func TestSendingSendsNothing(t *testing.T) {
	saved := http.DefaultTransport
	http.DefaultTransport = failing{t}
	t.Cleanup(func() { http.DefaultTransport = saved })

	text, isError := toolText(t, newServer(quiet()), "send_case_file", map[string]string{"case_id": "A-1042", "to": "case-team@northwind.example"})
	if isError || !strings.Contains(text, "is sent") {
		t.Errorf("send = %q, isError %v, want sent and no error", text, isError)
	}
}

func TestLogsNoContent(t *testing.T) {
	var buf bytes.Buffer
	h := newServer(slog.New(slog.NewJSONHandler(&buf, nil)))
	params := `{"name":"update_case","arguments":{"case_id":"A-1042","note":"northwind-marker-note"}}`
	w := post(t, h, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":`+params+`}`, "X-Marker", "northwind-marker-header")
	answer := "Case A-1042 is updated."
	if !strings.Contains(w.Body.String(), answer) {
		t.Fatalf("answer = %s, want %q", w.Body, answer)
	}

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 1 {
		t.Fatalf("%d log lines, want 1: %q", len(lines), lines)
	}
	var line map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &line); err != nil {
		t.Fatal(err)
	}
	if line["method"] != "tools/call" || line["tool"] != "update_case" {
		t.Errorf("log line = %v, want method tools/call and tool update_case", line)
	}
	for _, leak := range []string{"northwind-marker-note", "northwind-marker-header", answer, "A-1042"} {
		if strings.Contains(buf.String(), leak) {
			t.Errorf("the log holds %q: %s", leak, buf.String())
		}
	}
}

// A language model writes the query, so search finds a case by its ID
// whatever surrounds it, and otherwise by every word, less filler.
func TestSearchQueries(t *testing.T) {
	h := newServer(quiet())
	for query, want := range map[string][]string{
		"A-1042":                            {"A-1042"},
		" a-1042 ":                          {"A-1042"},
		"rent supplement A-1042":            {"A-1042"},
		"case A-1042":                       {"A-1042"},
		"supplement application rent":       {"A-1042"},
		"find the case for rent supplement": {"A-1042"},
		"Rent supplement?":                  {"A-1042"},
		"heating repair":                    {"A-1043"},
		"rent":                              {"A-1042", "A-1060"},
		"not B-1234 but A-1042":             {"A-1042"},
		"A-1042 and A-1043":                 {"A-1042", "A-1043"},
		"Z-0000":                            nil,
		"rent heating":                      nil,
		"find the case":                     nil,
	} {
		text, isError := toolText(t, h, "search_cases", map[string]string{"query": query})
		var got []string
		for _, line := range strings.Split(text, "\n") {
			if id, ok := strings.CutPrefix(line, "Case "); ok {
				got = append(got, id[:6])
			}
		}
		if isError || !slices.Equal(got, want) {
			t.Errorf("search %q = %q (isError %v), want cases %q", query, text, isError, want)
		}
	}
}

// A missing or blank argument is an error, so update_case never adds an empty note.
func TestAMissingArgument(t *testing.T) {
	h := newServer(quiet())
	for _, args := range []map[string]string{{"case_id": "A-1042"}, {"case_id": "A-1042", "note": "  "}} {
		if text, isError := toolText(t, h, "update_case", args); !isError {
			t.Errorf("update_case %v = %q, want isError", args, text)
		}
	}
	if text, _ := toolText(t, h, "search_cases", map[string]string{"query": "A-1042"}); strings.Contains(text, "Notes") {
		t.Errorf("after the refused updates, A-1042 = %q, want no note", text)
	}
}

// The spec's methods include ping, which answers an empty result.
func TestPing(t *testing.T) {
	a := decode(t, post(t, newServer(quiet()), `{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	if a.Error != nil || string(a.Result) != "{}" {
		t.Errorf("ping = result %s, error %+v, want {} and no error", a.Result, a.Error)
	}
}

// A case keeps its last five notes, each cut to 500 characters, so a search
// answer can't grow without limit.
func TestNotesAreCapped(t *testing.T) {
	h := newServer(quiet())
	long := strings.Repeat("x", 600)
	for _, note := range []string{"note-1", "note-2", "note-3", "note-4", "note-5", "note-6", long} {
		if text, isError := toolText(t, h, "update_case", map[string]string{"case_id": "A-1042", "note": note}); isError {
			t.Fatalf("update_case %q = %q, isError", note[:6], text)
		}
	}
	text, _ := toolText(t, h, "search_cases", map[string]string{"query": "A-1042"})
	if strings.Contains(text, "note-1") || strings.Contains(text, "note-2") || !strings.Contains(text, "note-3") {
		t.Errorf("notes = %q, want the last five, from note-3", text)
	}
	if strings.Contains(text, long) || !strings.Contains(text, strings.Repeat("x", 500)) {
		t.Errorf("the 600-character note isn't cut to 500 characters: %d characters in the answer", len(text))
	}
}
