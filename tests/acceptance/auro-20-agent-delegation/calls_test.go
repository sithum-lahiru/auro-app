//go:build acceptance

package agentdelegation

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

type jwtSigner struct {
	key *rsa.PrivateKey
	kid string
}

// signer is the stack's key server's one key, made for the run.
var signer = sync.OnceValue(func() *jwtSigner {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return &jwtSigner{key: key, kid: "northwind-test-" + randomHex(4)}
})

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

func (j *jwtSigner) sign(claims map[string]any) string {
	header, _ := json.Marshal(map[string]any{"alg": "RS256", "typ": "JWT", "kid": j.kid})
	payload, _ := json.Marshal(claims)
	signed := b64(header) + "." + b64(payload)
	digest := sha256.Sum256([]byte(signed))
	signature, err := rsa.SignPKCS1v15(rand.Reader, j.key, crypto.SHA256, digest[:])
	if err != nil {
		panic(err)
	}
	return signed + "." + b64(signature)
}

func b64(data []byte) string { return base64.RawURLEncoding.EncodeToString(data) }

// The principals the scenarios name, by registry key, and the subjects design.md
// gives the people.
const (
	keyIntakeAgent     = "intake-agent"
	keyApplicantHelper = "applicant-helper"
	keyMaya            = "maya.chen"
	keyJordan          = "jordan.blake"
	keyPriya           = "priya.nair"

	unregisteredSubject = "a0000000-0000-4000-8000-0000000000ff"
)

var personSubjects = map[string]string{
	keyMaya:   "a0000000-0000-4000-8000-000000000001",
	keyJordan: "a0000000-0000-4000-8000-000000000002",
	keyPriya:  "a0000000-0000-4000-8000-000000000003",
}

// subjectOf is the one subject the seed gives the principal keyed key under the
// stack's issuer.
func (s *stack) subjectOf(t *testing.T, key string) string {
	t.Helper()
	subjects := s.column(t, `
		SELECT i.subject FROM registry.principal p
		JOIN registry.principal_identity i ON i.principal_id = p.id
		WHERE p.key = $1 AND i.issuer = $2`, key, s.issuer)
	if len(subjects) != 1 {
		t.Fatalf("the seed gives %s %d identities under %s, want one: %q", key, len(subjects), s.issuer, subjects)
	}
	return subjects[0]
}

// validToken is design.md's "a valid token": signed by the stack's key server,
// with the seed's issuer, aud auro-gateway, unexpired, azp the subject the seed
// gives the agent keyed agent, and no sid. over is laid on it.
func (s *stack) validToken(t *testing.T, agent string, over map[string]any) string {
	t.Helper()
	now := time.Now().Add(-10 * time.Second)
	c := map[string]any{
		"iss": s.issuer,
		"aud": s.audience,
		"iat": now.Unix(),
		"exp": now.Add(time.Hour).Unix(),
		"jti": randomHex(8),
		"azp": s.subjectOf(t, agent),
		"sub": "c0000000-0000-4000-8000-0000000000a1", // the client's service account
	}
	for k, v := range over {
		c[k] = v
	}
	return signer().sign(c)
}

// withSession is a sid as design.md's person's token carries one.
func withSession(sub string) map[string]any {
	return map[string]any{"sid": "northwind-session-" + randomHex(8), "sub": sub}
}

// personToken is design.md's "a person's token for X" through the agent keyed
// agent. It checks first that the seed gives the person that subject.
func (s *stack) personToken(t *testing.T, person, agent string) string {
	t.Helper()
	sub := personSubjects[person]
	if got := s.subjectOf(t, person); got != sub {
		t.Fatalf("the seed gives %s the subject %s, and design.md says %s", person, got, sub)
	}
	return s.validToken(t, agent, withSession(sub))
}

func bearer(token string) http.Header {
	return http.Header{"Authorization": {"Bearer " + token}}
}

// HTTP and MCP.

type reply struct {
	status  int
	header  http.Header
	body    []byte
	message map[string]any
}

var client = &http.Client{Timeout: 10 * time.Second}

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
		req.Header[http.CanonicalHeaderKey(name)] = values
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v\ngateway log:\n%s", address, err, tail(containerLogs(s.gateway)))
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read the answer to POST %s: %v", address, err)
	}
	return reply{status: resp.StatusCode, header: resp.Header, body: raw}
}

// sayHello is AURO-8's say-hello request for model.
func sayHello(model string) map[string]any {
	return map[string]any{
		"model":    model,
		"messages": []any{map[string]any{"role": "user", "content": "Say hello"}},
	}
}

// chat sends body to the model listener with token, and header added.
func (s *stack) chat(t *testing.T, token string, body map[string]any, header http.Header) reply {
	t.Helper()
	h := bearer(token)
	for name, values := range header {
		h[http.CanonicalHeaderKey(name)] = values
	}
	return s.post(t, s.modelBase+"/v1/chat/completions", body, h)
}

// errorField is error.<name> in a model listener's JSON answer.
func (r reply) errorField(name string) string {
	return text(dig(decodeJSON(r.body), "error", name))
}

var rpcID atomic.Int64

// callTool sends tools/call for name to the mcp listener, with meta as _meta when
// it isn't nil, token as the bearer token, and header added.
func (s *stack) callTool(t *testing.T, token, name string, arguments, meta map[string]any, header http.Header) reply {
	t.Helper()
	id := rpcID.Add(1)
	params := map[string]any{"name": name, "arguments": arguments}
	if meta != nil {
		params["_meta"] = meta
	}
	h := http.Header{"Accept": {"application/json, text/event-stream"}, "Authorization": {"Bearer " + token}}
	for n, values := range header {
		h[http.CanonicalHeaderKey(n)] = values
	}
	r := s.post(t, s.mcpBase+"/mcp", map[string]any{"jsonrpc": "2.0", "id": id, "method": "tools/call", "params": params}, h)
	r.message = rpcResponse(r, id)
	return r
}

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

// isError reports whether a tools/call's answer is an error: no JSON-RPC result
// at all, a JSON-RPC error, or a tool result marked as one.
func (r reply) isError() bool {
	return r.status != http.StatusOK || r.message == nil || r.message["error"] != nil || dig(r.message, "result", "isError") == true
}

// words is everything the answer says in text, the raw body included when it
// holds no JSON-RPC message.
func (r reply) words() string {
	if r.message == nil {
		return string(r.body)
	}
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
	return strings.Join(parts, "\n")
}

func (r reply) show() string {
	return fmt.Sprintf("HTTP %d:\n%s", r.status, tail(string(r.body)))
}

// The stub.

type stubRequest struct {
	Listener string `json:"listener"`
	RPC      string `json:"rpc"`
	Tool     string `json:"tool"`
}

// received is every request the stub's listener has received, in order.
func (s *stack) received(t *testing.T, listener string) []stubRequest {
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
		if r.Listener == listener {
			got = append(got, r)
		}
	}
	return got
}

// receivedSince is what the listener has received since mark, once a request
// still in flight has had half a second to land.
func (s *stack) receivedSince(t *testing.T, listener string, mark int) []stubRequest {
	t.Helper()
	time.Sleep(500 * time.Millisecond)
	got := s.received(t, listener)
	return got[min(mark, len(got)):]
}

func toolCalls(requests []stubRequest) []string {
	var tools []string
	for _, r := range requests {
		if r.RPC == "tools/call" {
			tools = append(tools, r.Tool)
		}
	}
	return tools
}

// The decision log.

// decisionRow is one row of decisions.decision, with its principals, rule and
// resource by key. A null is "".
type decisionRow struct {
	seq         int64
	id          string
	result      string
	reasonCode  string
	actor       string
	onBehalfOf  string
	winningRule string
	resource    string
	approval    string
}

func (d decisionRow) String() string {
	return fmt.Sprintf("#%d %s (%s) by %q for %q on %q, rule %q", d.seq, d.result, d.reasonCode, d.actor, d.onBehalfOf, d.resource, d.winningRule)
}

func (s *stack) decisionMark(t *testing.T) int64 {
	t.Helper()
	var seq int64
	if err := s.db.QueryRow(t.Context(), `SELECT coalesce(max(seq), 0) FROM decisions.decision`).Scan(&seq); err != nil {
		t.Fatalf("read the decision log: %v", err)
	}
	return seq
}

// settledDecisionMark waits, for at most 5 s, until the decision log stops growing.
func (s *stack) settledDecisionMark(t *testing.T) int64 {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	last := s.decisionMark(t)
	for time.Now().Before(deadline) {
		time.Sleep(500 * time.Millisecond)
		seq := s.decisionMark(t)
		if seq == last {
			break
		}
		last = seq
	}
	return last
}

func (s *stack) rowsAfter(t *testing.T, mark int64) []decisionRow {
	t.Helper()
	rows, err := s.db.Query(t.Context(), `
		SELECT d.seq, d.id::text, d.result::text, coalesce(d.reason_code, ''), coalesce(a.key, ''),
		       coalesce(o.key, CASE WHEN d.on_behalf_of_id IS NULL THEN '' ELSE '(unknown) ' || d.on_behalf_of_id::text END),
		       coalesce(w.key, ''), coalesce(r.key, ''), coalesce(d.approval_id::text, '')
		FROM decisions.decision d
		LEFT JOIN registry.principal a ON a.id = d.actor_id
		LEFT JOIN registry.principal o ON o.id = d.on_behalf_of_id
		LEFT JOIN registry.rule w ON w.id = d.winning_rule_id
		LEFT JOIN registry.resource r ON r.id = d.resource_id
		WHERE d.seq > $1
		ORDER BY d.seq`, mark)
	if err != nil {
		t.Fatalf("read the decision log: %v", err)
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (decisionRow, error) {
		var d decisionRow
		err := row.Scan(&d.seq, &d.id, &d.result, &d.reasonCode, &d.actor, &d.onBehalfOf, &d.winningRule, &d.resource, &d.approval)
		return d, err
	})
	if err != nil {
		t.Fatalf("read the decision log: %v", err)
	}
	return found
}

// oneRowWithin5s waits up to 5 s for rows after mark that keep says are the call's,
// then 1 s more for any stray second row, and wants exactly one.
func (s *stack) oneRowWithin5s(t *testing.T, what string, mark int64, keep func(decisionRow) bool) (decisionRow, bool) {
	t.Helper()
	pick := func() []decisionRow {
		var out []decisionRow
		for _, d := range s.rowsAfter(t, mark) {
			if keep == nil || keep(d) {
				out = append(out, d)
			}
		}
		return out
	}
	deadline := time.Now().Add(5 * time.Second)
	rows := pick()
	for len(rows) == 0 && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
		rows = pick()
	}
	if len(rows) == 0 {
		t.Errorf("%s: within 5 s decisions.decision holds no row for the call; rows since: %v\nAuthorizer log:\n%s",
			what, s.rowsAfter(t, mark), tail(containerLogs(s.authorizer)))
		return decisionRow{}, false
	}
	time.Sleep(time.Second)
	if rows = pick(); len(rows) != 1 {
		t.Errorf("%s: decisions.decision holds %d rows for the call, want one: %v", what, len(rows), rows)
		return decisionRow{}, false
	}
	return rows[0], true
}

// forResource keeps rows whose resource is keyed key.
func forResource(key string) func(decisionRow) bool {
	return func(d decisionRow) bool { return d.resource == key }
}

// waitForModelCallsAllowed sends the say-hello request for model-x with the
// intake agent's valid token until it's allowed, for up to 20 s, so no scenario
// meets an Authorizer still loading.
func (s *stack) waitForModelCallsAllowed(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		resp := s.chat(t, s.validToken(t, keyIntakeAgent, nil), sayHello("model-x"), nil)
		if resp.status == http.StatusOK {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("after 20 s the say-hello request with a valid token still answered %s\ngateway log:\n%s\nAuthorizer log:\n%s",
				resp.show(), tail(containerLogs(s.gateway)), tail(containerLogs(s.authorizer)))
		}
		time.Sleep(time.Second)
	}
}
