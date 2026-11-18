//go:build acceptance

package mcproute

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// Tokens.

// jwtSigner signs the tests' tokens with RS256, and publishes its key as a key set.
type jwtSigner struct {
	key *rsa.PrivateKey
	kid string
}

// signer is the one signer of a run, made the first time it's asked for.
var signer = sync.OnceValue(func() *jwtSigner {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err) // crypto/rand doesn't fail
	}
	return &jwtSigner{key: key, kid: "northwind-test-" + randomHex(4)}
})

// jwks is the signer's public key as a JSON Web Key Set.
func (j *jwtSigner) jwks() []byte {
	data, _ := json.Marshal(map[string]any{"keys": []any{map[string]any{
		"kty": "RSA",
		"use": "sig",
		"alg": "RS256",
		"kid": j.kid,
		"n":   b64(j.key.N.Bytes()),
		"e":   b64(big.NewInt(int64(j.key.E)).Bytes()),
	}}})
	return data
}

// sign is a compact JWT holding claims.
func (j *jwtSigner) sign(claims map[string]any) string {
	header, _ := json.Marshal(map[string]any{"alg": "RS256", "typ": "JWT", "kid": j.kid})
	payload, _ := json.Marshal(claims)
	signed := b64(header) + "." + b64(payload)
	digest := sha256.Sum256([]byte(signed))
	signature, err := rsa.SignPKCS1v15(rand.Reader, j.key, crypto.SHA256, digest[:])
	if err != nil {
		panic(err) // a 2048-bit key signs any digest
	}
	return signed + "." + b64(signature)
}

func b64(data []byte) string { return base64.RawURLEncoding.EncodeToString(data) }

// claims are what every token of the stack's carries: its issuer and audience, and
// an hour to run.
func (s *stack) claims() map[string]any {
	now := time.Now().Add(-10 * time.Second)
	return map[string]any{
		"iss": s.issuer,
		"aud": s.audience,
		"iat": now.Unix(),
		"exp": now.Add(time.Hour).Unix(),
		"jti": randomHex(8),
	}
}

// intakeAgentToken is AURO-8's "a valid token" for the intake agent: its client's
// own token, with no sid, so it names no person.
func (s *stack) intakeAgentToken() string {
	c := s.claims()
	c["azp"] = s.intakeAgent
	c["sub"] = "c0000000-0000-4000-8000-0000000000a1" // the client's service account
	return signer().sign(c)
}

// mayaToken is design.md's "Maya through the Applicant helper": azp
// applicant-helper, a sid, and subject as sub. "canaries" replaces her sub.
func (s *stack) mayaToken(subject string) string {
	c := s.claims()
	c["azp"] = applicantHelper
	c["sid"] = randomHex(16)
	c["sub"] = subject
	return signer().sign(c)
}

// unknownAgentToken is design.md's "an unknown agent": a valid token whose azp no
// identity names.
func (s *stack) unknownAgentToken() string {
	c := s.claims()
	c["azp"] = unknownAgent
	c["sub"] = "c0000000-0000-4000-8000-0000000000b2"
	return signer().sign(c)
}

// noAgentClaimToken is a valid token with no azp.
func (s *stack) noAgentClaimToken() string {
	c := s.claims()
	c["sub"] = "c0000000-0000-4000-8000-0000000000c3"
	return signer().sign(c)
}

// bearer is an authorization header carrying token.
func bearer(token string) http.Header {
	return http.Header{"Authorization": {"Bearer " + token}}
}

// withApprovalToken is the x-auro-approval-token header, holding the canary.
func withApprovalToken() http.Header {
	return http.Header{"X-Auro-Approval-Token": {approvalCanary}}
}

// HTTP and MCP.

// reply is one answer from the gateway.
type reply struct {
	status  int
	header  http.Header
	body    []byte
	elapsed time.Duration

	// message is the JSON-RPC response in the body, plain or as an event stream,
	// or nil when there's none.
	message map[string]any
}

// client waits well past any answer a scenario expects.
var client = &http.Client{Timeout: 10 * time.Second}

// post sends body as JSON, with header added, and times the answer.
func (s *stack) post(t *testing.T, address string, body any, header http.Header) reply {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("encode the request: %v", err)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, address, bytes.NewReader(data))
	if err != nil {
		t.Fatalf("make the request: %v", err)
	}
	for name, values := range header {
		req.Header[name] = values
	}
	req.Header.Set("Content-Type", "application/json")

	started := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v\ngateway log:\n%s", address, err, tail(s.logs(s.gateway)))
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	elapsed := time.Since(started)
	if err != nil {
		t.Fatalf("read the answer to POST %s: %v", address, err)
	}
	return reply{status: resp.StatusCode, header: resp.Header, body: raw, elapsed: elapsed}
}

// rpcID numbers the tests' JSON-RPC requests.
var rpcID atomic.Int64

// mcp sends one JSON-RPC request to base's /mcp, as a Streamable HTTP client does,
// with token as a bearer token when it isn't empty, and header added.
func (s *stack) mcp(t *testing.T, base, token, method string, params any, header http.Header) reply {
	t.Helper()
	id := rpcID.Add(1)
	request := map[string]any{"jsonrpc": "2.0", "id": id, "method": method}
	if params != nil {
		request["params"] = params
	}
	h := http.Header{"Accept": {"application/json, text/event-stream"}}
	if token != "" {
		h.Set("Authorization", "Bearer "+token)
	}
	for name, values := range header {
		h[name] = values
	}
	r := s.post(t, base+"/mcp", request, h)
	r.message = rpcResponse(r, id)
	return r
}

// callTool sends tools/call for name with arguments to the mcp listener.
func (s *stack) callTool(t *testing.T, token, name string, arguments map[string]any, header http.Header) reply {
	t.Helper()
	return s.mcp(t, s.mcpBase, token, "tools/call", map[string]any{"name": name, "arguments": arguments}, header)
}

// listTools sends tools/list to the mcp listener.
func (s *stack) listTools(t *testing.T, token string, header http.Header) reply {
	t.Helper()
	return s.mcp(t, s.mcpBase, token, "tools/list", nil, header)
}

// initializeParams are an MCP client's initialize.
func initializeParams() map[string]any {
	return map[string]any{
		"protocolVersion": "2025-06-18",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "northwind-acceptance", "version": "1.0.0"},
	}
}

// rpcResponse is the JSON-RPC response with id in r's body: the body itself when
// it's JSON, or one event's data when it's an event stream.
func rpcResponse(r reply, id int64) map[string]any {
	var candidates [][]byte
	if strings.HasPrefix(r.header.Get("Content-Type"), "text/event-stream") {
		stream := strings.ReplaceAll(string(r.body), "\r\n", "\n")
		for event := range strings.SplitSeq(stream, "\n\n") {
			var data []string
			for line := range strings.Lines(event) {
				if rest, ok := strings.CutPrefix(strings.TrimRight(line, "\n"), "data:"); ok {
					data = append(data, strings.TrimPrefix(rest, " "))
				}
			}
			if len(data) > 0 {
				candidates = append(candidates, []byte(strings.Join(data, "\n")))
			}
		}
	} else {
		candidates = append(candidates, r.body)
	}
	for _, candidate := range candidates {
		message, ok := decodeJSON(candidate).(map[string]any)
		if ok && fmt.Sprint(message["id"]) == fmt.Sprint(id) {
			return message
		}
	}
	return nil
}

// toolNames are the names in the result's tools, in order.
func (r reply) toolNames() []string {
	var names []string
	for _, tool := range list(dig(r.message, "result", "tools")) {
		names = append(names, text(dig(tool, "name")))
	}
	return names
}

// isError reports whether the response is a JSON-RPC error, or a tool result
// marked as an error.
func (r reply) isError() bool {
	return r.message != nil && (r.message["error"] != nil || dig(r.message, "result", "isError") == true)
}

// refused reports whether a tools/call came back without the tool's result.
func (r reply) refused() bool {
	return r.status != http.StatusOK || r.message == nil || r.isError()
}

// words is everything the response says in text: an error's message and data,
// and each text block of a result.
func (r reply) words() string {
	var parts []string
	if e, ok := r.message["error"].(map[string]any); ok {
		parts = append(parts, text(e["message"]))
		if e["data"] != nil {
			data, _ := json.Marshal(e["data"])
			parts = append(parts, string(data))
		}
	}
	for _, block := range list(dig(r.message, "result", "content")) {
		parts = append(parts, text(dig(block, "text")))
	}
	return strings.TrimSpace(strings.Join(parts, "\n"))
}

// show is the reply for a failure message.
func (r reply) show() string {
	return fmt.Sprintf("HTTP %d:\n%s", r.status, tail(string(r.body)))
}

// The stub case system.

// stubRequest is one request the stub received, as it records them. Header names
// are lower case.
type stubRequest struct {
	Listener string              `json:"listener"`
	Method   string              `json:"method"`
	Path     string              `json:"path"`
	Header   map[string][]string `json:"header"`
	RPC      string              `json:"rpc"`
	Tool     string              `json:"tool"`
}

// caseSystem is every request the stub case system has received, in order.
func (s *stack) caseSystem(t *testing.T) []stubRequest {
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
		if r.Listener == "case-system" {
			got = append(got, r)
		}
	}
	return got
}

// caseSystemMark is how many requests the stub case system has received so far.
func (s *stack) caseSystemMark(t *testing.T) int {
	t.Helper()
	return len(s.caseSystem(t))
}

// caseSystemSince is what the stub case system has received since mark, once a
// request still in flight has had half a second to land.
func (s *stack) caseSystemSince(t *testing.T, mark int) []stubRequest {
	t.Helper()
	time.Sleep(500 * time.Millisecond)
	got := s.caseSystem(t)
	return got[min(mark, len(got)):]
}

// toolCalls are the tools that the tools/call requests among requests name, in order.
func toolCalls(requests []stubRequest) []string {
	var tools []string
	for _, r := range requests {
		if r.RPC == "tools/call" {
			tools = append(tools, r.Tool)
		}
	}
	return tools
}

// describe names each request by its JSON-RPC method, or its HTTP method and path,
// and a call by its tool too.
func describe(requests []stubRequest) string {
	var names []string
	for _, r := range requests {
		name := r.Method + " " + r.Path
		if r.RPC != "" {
			name = r.RPC
		}
		if r.Tool != "" {
			name += " " + r.Tool
		}
		names = append(names, name)
	}
	return strings.Join(names, ", ")
}

// The decision log.

// decisionRow is one row of decisions.decision, with its actor and resource by key,
// and on_behalf_of_id as text, empty when it's null.
type decisionRow struct {
	seq        int64
	result     string
	entryPoint string
	actor      string
	onBehalfOf string
	resource   string
}

func (d decisionRow) String() string {
	return fmt.Sprintf("#%d %s by %q for %q on %q through %s", d.seq, d.result, d.actor, d.onBehalfOf, d.resource, d.entryPoint)
}

// decisionMark is the last seq in the decision log, or 0 when it's empty.
func (s *stack) decisionMark(t *testing.T) int64 {
	t.Helper()
	var seq int64
	if err := s.db.QueryRow(t.Context(), `SELECT coalesce(max(seq), 0) FROM decisions.decision`).Scan(&seq); err != nil {
		t.Fatalf("read the decision log: %v", err)
	}
	return seq
}

// decisionsSince is every row written after mark. It waits up to 5 s for atLeast
// rows, then 2 s more, so a row written after the gateway answered still counts.
func (s *stack) decisionsSince(t *testing.T, mark int64, atLeast int) []decisionRow {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for len(s.rowsAfter(t, mark)) < atLeast && time.Now().Before(deadline) {
		time.Sleep(200 * time.Millisecond)
	}
	time.Sleep(2 * time.Second)
	return s.rowsAfter(t, mark)
}

func (s *stack) rowsAfter(t *testing.T, mark int64) []decisionRow {
	t.Helper()
	rows, err := s.db.Query(t.Context(), `
		SELECT d.seq, d.result::text, d.entry_point::text, coalesce(a.key, ''),
		       coalesce(d.on_behalf_of_id::text, ''), coalesce(r.key, '')
		FROM decisions.decision d
		LEFT JOIN registry.principal a ON a.id = d.actor_id
		LEFT JOIN registry.resource r ON r.id = d.resource_id
		WHERE d.seq > $1
		ORDER BY d.seq`, mark)
	if err != nil {
		t.Fatalf("read the decision log: %v", err)
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (decisionRow, error) {
		var d decisionRow
		err := row.Scan(&d.seq, &d.result, &d.entryPoint, &d.actor, &d.onBehalfOf, &d.resource)
		return d, err
	})
	if err != nil {
		t.Fatalf("read the decision log: %v", err)
	}
	return found
}

// principalID is the id of the principal whose key is key.
func (s *stack) principalID(t *testing.T, key string) string {
	t.Helper()
	var id string
	if err := s.db.QueryRow(t.Context(), `SELECT id::text FROM registry.principal WHERE key = $1`, key).Scan(&id); err != nil {
		t.Fatalf("the registry has no principal %s: %v", key, err)
	}
	return id
}
