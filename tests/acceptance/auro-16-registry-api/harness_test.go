//go:build acceptance

// Package registryapi holds the locked acceptance tests of AURO-16, written from
// the plan before any code exists (ADR-007, ADR-008). design.md's test strategy
// fixes how they reach the system, as AURO-64's locked harness does:
//
//   - api.NewHandler, with auth.New on the authtest fakes for sessions and a
//     logger writing to a buffer, over an api.Server whose Registry is
//     registry.NewReader on a dbtest database. The database is migrated and
//     loaded with demo/northwind/seed.sql through Seed, and the reader reaches it
//     through PoolAs(t, "auro_registry").
//   - Each scenario gets a database of its own, so a scenario can say "exactly"
//     without another's rows getting in the way.
//   - Rows a scenario adds are committed with plain SQL as auro_migrate, the owner
//     of every table, and the seed is read through dbtest's Pool. Where a scenario
//     reads the seed's keyed agents "from the database at test time", it reads
//     them in db_test.go, so a ticket that seeds another agent, such as AURO-212's
//     claude, doesn't break it.
//
// Requests go through httptest, and the tests assert only on status, headers and
// body. They use only names already on develop: api.Server's Registry field and
// registry.NewReader are AURO-162's. So they compile before this change, and the
// scenarios that read a list fail on the stubs' 503 until group 2 removes them.
//
// Each Test is one requirement of specs/console-api/spec.md's delta, and each
// subtest one of its scenarios, by name. Scenarios marked "(unit test)" are the
// implementer's, and aren't here: the key-and-id cursor's round trip and
// refusals, the rules' 503, and TestEveryOperationHasARole.
package registryapi

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Type-B-Digital/auro/internal/api"
	"github.com/Type-B-Digital/auro/internal/auth"
	"github.com/Type-B-Digital/auro/internal/auth/authtest"
	"github.com/Type-B-Digital/auro/internal/db/dbtest"
	"github.com/Type-B-Digital/auro/internal/identity"
	"github.com/Type-B-Digital/auro/internal/registry"
)

// publicURL is the console's origin, as AURO-85's tests have it, so the session
// cookie is named auro_session.
const (
	publicURL     = "http://127.0.0.1:8080"
	sessionCookie = "auro_session"
)

// issuerURL is the fake issuer's, for the claims and api.Config. It is fictional.
const issuerURL = "https://id.northwind.test/realms/auro"

// The lists the scenarios read.
const (
	agentsPath     = "/api/v1/agents"
	mcpServersPath = "/api/v1/mcp-servers"
	policiesPath   = "/api/v1/policies"
)

// env is the registry's whole public API handler over one seeded database, with
// everything it logs in log, as JSON lines.
type env struct {
	db      *dbtest.DB
	issuer  *authtest.Issuer
	svc     *auth.Service
	handler http.Handler
	log     *lockedBuffer
}

func newEnv(t *testing.T) *env {
	t.Helper()
	d := dbtest.New(t)
	d.Seed(t)
	e := &env{
		db:     d,
		issuer: &authtest.Issuer{},
		log:    &lockedBuffer{},
	}
	e.svc = auth.New(authtest.NewStore(), e.issuer, publicURL)
	e.handler = api.NewHandler(api.Config{
		PublicURL: publicURL,
		IssuerURL: issuerURL,
		Logger:    slog.New(slog.NewJSONHandler(e.log, nil)),
	}, e.svc, &api.Server{
		Registry: registry.NewReader(d.PoolAs(t, roleRegistry)),
	})
	return e
}

// session is one completed sign-in, with the roles it was given.
type session struct {
	who    string
	roles  []string
	cookie string
}

// signIn signs a new person in through the service on the fake issuer, as
// AURO-64's harness does. The roles claim is absent when roles is.
func (e *env) signIn(t *testing.T, name string, roles ...string) session {
	t.Helper()
	e.issuer.Claims = identity.Claims{
		Issuer:  issuerURL,
		Subject: "northwind-staff-" + strings.ToLower(rand.Text()[:10]),
		Name:    name,
		HasName: name != "",
		Roles:   roles,
	}
	l, _, err := e.svc.Begin(t.Context(), "/")
	if err != nil {
		t.Fatalf("start a sign-in: %v", err)
	}
	in, err := e.svc.Complete(t.Context(), l.Value(), l.State, e.issuer.Approve(l.State))
	if err != nil {
		t.Fatalf("complete a sign-in: %v", err)
	}
	if in.Cookie == "" {
		t.Fatal("a completed sign-in has no session cookie")
	}
	return session{who: name + " (" + strings.Join(roles, ", ") + ")", roles: roles, cookie: in.Cookie}
}

// Each role alone, on fictional Northwind staff.

func (e *env) admin(t *testing.T) session {
	t.Helper()
	return e.signIn(t, "Maya Chen", "admin")
}

func (e *env) approver(t *testing.T) session {
	t.Helper()
	return e.signIn(t, "Lena Brandt", "approver")
}

func (e *env) auditor(t *testing.T) session {
	t.Helper()
	return e.signIn(t, "Sam Okafor", "auditor")
}

// response is what the handler answered.
type response struct {
	status int
	header http.Header
	body   []byte
}

// get sends one GET through the handler, with s's session cookie when s isn't
// nil. path may carry a query.
func (e *env) get(t *testing.T, path string, s *session) response {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, publicURL+path, nil)
	if s != nil {
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: s.cookie})
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	res := rec.Result()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read the answer to GET %s: %v", path, err)
	}
	return response{status: res.StatusCode, header: res.Header, body: body}
}

// isMediaType reports whether a Content-Type value is want, with any parameters.
func isMediaType(contentType, want string) bool {
	mediaType, _, err := mime.ParseMediaType(contentType)
	return err == nil && mediaType == want
}

// wantProblem wants status and a Problem as ADR-030 describes it:
// application/problem+json, no Location, a type, a status equal to the
// response's, and a non-empty title.
func wantProblem(t *testing.T, what string, resp response, status int, typ string) {
	t.Helper()
	if resp.status != status {
		t.Fatalf("%s answered %d, want %d %s:\n%s", what, resp.status, status, typ, resp.body)
	}
	if loc := resp.header.Get("Location"); loc != "" {
		t.Errorf("%s: the %d carries Location %q, want none", what, status, loc)
	}
	if ct := resp.header.Get("Content-Type"); !isMediaType(ct, "application/problem+json") {
		t.Errorf("%s: the %d's Content-Type is %q, want application/problem+json", what, status, ct)
	}
	var body map[string]any
	if err := json.Unmarshal(resp.body, &body); err != nil {
		t.Fatalf("%s: the %d's body is not a JSON object: %v\n%s", what, status, err, resp.body)
	}
	if got, ok := body["status"].(float64); !ok || got != float64(status) {
		t.Errorf("%s: the body's status is %v, want %d", what, body["status"], status)
	}
	if title, ok := body["title"].(string); !ok || strings.TrimSpace(title) == "" {
		t.Errorf("%s: the body's title is %v, want a sentence", what, body["title"])
	}
	if got, _ := body["type"].(string); got != typ {
		t.Errorf("%s: the body's type is %v, want %q", what, body["type"], typ)
	}
}

// wantNoData wants a body that holds a Problem's fields and nothing else: no
// items, and no nextCursor.
func wantNoData(t *testing.T, what string, resp response) {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(resp.body, &body); err != nil {
		t.Fatalf("%s: the %d's body is not a JSON object: %v\n%s", what, resp.status, err, resp.body)
	}
	for key := range body {
		if !slices.Contains([]string{"type", "status", "title", "detail"}, key) {
			t.Errorf("%s: the %d's body holds %q, want only a Problem's fields:\n%s", what, resp.status, key, resp.body)
		}
	}
}

// wantOnlyRoles wants the session's /api/v1/me to hold exactly its roles, so a
// 403 or a 200 comes from the operation's role table, not from a session that
// lost or gained a role.
func wantOnlyRoles(t *testing.T, e *env, s session) {
	t.Helper()
	resp := e.get(t, "/api/v1/me", &s)
	if resp.status != http.StatusOK {
		t.Fatalf("/api/v1/me answered %d for %s, want 200:\n%s\nlog:\n%s", resp.status, s.who, resp.body, e.log.String())
	}
	var me struct {
		Roles []string `json:"roles"`
	}
	if err := json.Unmarshal(resp.body, &me); err != nil {
		t.Fatalf("/api/v1/me's body is not a Me: %v\n%s", err, resp.body)
	}
	got := slices.Sorted(slices.Values(me.Roles))
	if want := slices.Sorted(slices.Values(s.roles)); !slices.Equal(got, want) {
		t.Fatalf("%s's roles are %q, want exactly %q", s.who, got, want)
	}
}

// listPage is one page of a list, as the contract's AgentSummaryPage and
// McpServerSummaryPage have it.
type listPage struct {
	what  string // the request, for messages
	items []json.RawMessage
	next  string // "" when nextCursor is absent
}

// page wants path to answer s with 200 and a page: a JSON object whose items is
// an array, never null, and whose nextCursor, when present, is a non-empty
// string.
func (e *env) page(t *testing.T, path string, s session) listPage {
	t.Helper()
	what := "GET " + path + " as " + s.who
	resp := e.get(t, path, &s)
	if resp.status != http.StatusOK {
		t.Fatalf("%s answered %d, want 200 with a page:\n%s\nlog:\n%s", what, resp.status, resp.body, e.log.String())
	}
	if ct := resp.header.Get("Content-Type"); !isMediaType(ct, "application/json") {
		t.Errorf("%s: Content-Type is %q, want application/json", what, ct)
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(resp.body, &body); err != nil {
		t.Fatalf("%s: the body is not a JSON object: %v\n%s", what, err, resp.body)
	}
	p := listPage{what: what}
	raw, ok := body["items"]
	if !ok || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		t.Fatalf("%s: the page has no items array, want one, never null:\n%s", what, resp.body)
	}
	if err := json.Unmarshal(raw, &p.items); err != nil {
		t.Fatalf("%s: items is not an array: %v\n%s", what, err, resp.body)
	}
	if raw, ok := body["nextCursor"]; ok {
		if err := json.Unmarshal(raw, &p.next); err != nil || p.next == "" {
			t.Fatalf("%s: nextCursor is %s, want a non-empty string, or none on the last page", what, raw)
		}
	}
	return p
}

// follow reads path, then follows each nextCursor until a page has none, and
// returns the pages in order. So every page but the last has a nextCursor, and
// the last has none: a page before the end that had none would stop it early,
// and show as items missing. It stops the test on a cursor it has been handed
// before, or after maxPages, rather than run forever.
func (e *env) follow(t *testing.T, path string, s session) []listPage {
	t.Helper()
	const maxPages = 50
	var pages []listPage
	seen := map[string]bool{}
	next := path
	for {
		p := e.page(t, next, s)
		pages = append(pages, p)
		if p.next == "" {
			return pages
		}
		if seen[p.next] {
			t.Fatalf("page %d of %s hands back a nextCursor an earlier page did, so following it never ends", len(pages), path)
		}
		seen[p.next] = true
		if len(pages) == maxPages {
			t.Fatalf("%s still has a nextCursor after %d pages", path, maxPages)
		}
		next = withCursor(t, path, p.next)
	}
}

// withCursor is path with its cursor parameter set to cursor, and the rest of
// its query kept.
func withCursor(t *testing.T, path, cursor string) string {
	t.Helper()
	u, err := url.Parse(path)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	q := u.Query()
	q.Set("cursor", cursor)
	u.RawQuery = q.Encode()
	return u.String()
}

// principalRef is the contract's PrincipalRef.
type principalRef struct {
	ID          string  `json:"id"`
	Type        string  `json:"type"`
	DisplayName *string `json:"displayName"`
}

// agentItem is the contract's AgentSummary. A property the item leaves out is
// nil, and has holds the name of every property it carries, null or not.
type agentItem struct {
	ID          string        `json:"id"`
	Type        string        `json:"type"`
	Key         *string       `json:"key"`
	DisplayName *string       `json:"displayName"`
	ExternalID  *string       `json:"externalId"`
	Owner       *principalRef `json:"owner"`
	Source      string        `json:"source"`
	FirstSeenAt *string       `json:"firstSeenAt"`

	has map[string]bool
}

// name is the agent's key, or its id when it has none, for messages.
func (a agentItem) name() string {
	if a.Key != nil {
		return *a.Key
	}
	return "the keyless " + a.ID
}

// mcpServerItem is the contract's McpServerSummary, as agentItem is the agent's.
type mcpServerItem struct {
	ID          string        `json:"id"`
	Key         *string       `json:"key"`
	DisplayName *string       `json:"displayName"`
	Owner       *principalRef `json:"owner"`
	Source      string        `json:"source"`
	ToolCount   *int64        `json:"toolCount"`

	has map[string]bool
}

func (s mcpServerItem) name() string {
	if s.Key != nil {
		return *s.Key
	}
	return "the keyless " + s.ID
}

// properties are the names of the properties of one item.
func properties(t *testing.T, what string, i int, raw json.RawMessage) map[string]bool {
	t.Helper()
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatalf("%s: item %d is not a JSON object: %v\n%s", what, i, err, raw)
	}
	has := make(map[string]bool, len(fields))
	for name := range fields {
		has[name] = true
	}
	return has
}

func decodeAgents(t *testing.T, p listPage) []agentItem {
	t.Helper()
	out := make([]agentItem, 0, len(p.items))
	for i, raw := range p.items {
		var a agentItem
		if err := json.Unmarshal(raw, &a); err != nil {
			t.Fatalf("%s: item %d is not an AgentSummary: %v\n%s", p.what, i, err, raw)
		}
		if a.ID == "" {
			t.Fatalf("%s: item %d has no id:\n%s", p.what, i, raw)
		}
		a.has = properties(t, p.what, i, raw)
		out = append(out, a)
	}
	return out
}

func decodeMcpServers(t *testing.T, p listPage) []mcpServerItem {
	t.Helper()
	out := make([]mcpServerItem, 0, len(p.items))
	for i, raw := range p.items {
		var s mcpServerItem
		if err := json.Unmarshal(raw, &s); err != nil {
			t.Fatalf("%s: item %d is not an McpServerSummary: %v\n%s", p.what, i, err, raw)
		}
		if s.ID == "" {
			t.Fatalf("%s: item %d has no id:\n%s", p.what, i, raw)
		}
		s.has = properties(t, p.what, i, raw)
		out = append(out, s)
	}
	return out
}

// allAgents is every agent path lists, following each nextCursor, in order.
func (e *env) allAgents(t *testing.T, path string, s session) []agentItem {
	t.Helper()
	var out []agentItem
	for _, p := range e.follow(t, path, s) {
		out = append(out, decodeAgents(t, p)...)
	}
	return out
}

// allMcpServers is every MCP server path lists, following each nextCursor, in
// order.
func (e *env) allMcpServers(t *testing.T, path string, s session) []mcpServerItem {
	t.Helper()
	var out []mcpServerItem
	for _, p := range e.follow(t, path, s) {
		out = append(out, decodeMcpServers(t, p)...)
	}
	return out
}

func agentByKey(items []agentItem, key string) (agentItem, bool) {
	for _, a := range items {
		if a.Key != nil && *a.Key == key {
			return a, true
		}
	}
	return agentItem{}, false
}

func mcpServerByKey(items []mcpServerItem, key string) (mcpServerItem, bool) {
	for _, s := range items {
		if s.Key != nil && *s.Key == key {
			return s, true
		}
	}
	return mcpServerItem{}, false
}

// wantAbsent wants the item to leave out the property field, rather than carry
// it, null or not.
func wantAbsent(t *testing.T, what string, has map[string]bool, field string) {
	t.Helper()
	if has[field] {
		t.Errorf("%s carries %s, want none", what, field)
	}
}

// wantOwner wants owner to be the principal with id, named name, and of type typ
// when typ isn't empty.
func wantOwner(t *testing.T, what string, owner *principalRef, id, name, typ string) {
	t.Helper()
	if owner == nil {
		t.Errorf("%s has no owner, want %s", what, name)
		return
	}
	if owner.ID != id {
		t.Errorf("%s's owner's id is %s, want %s's, %s", what, owner.ID, name, id)
	}
	if owner.DisplayName == nil || *owner.DisplayName != name {
		t.Errorf("%s's owner's displayName is %s, want %q", what, describe(owner.DisplayName), name)
	}
	if typ != "" && owner.Type != typ {
		t.Errorf("%s's owner's type is %q, want %q", what, owner.Type, typ)
	}
}

// describe is a string property's value for messages, or "absent".
func describe(s *string) string {
	if s == nil {
		return "absent"
	}
	return fmt.Sprintf("%q", *s)
}

// listed is one item of a list, as the paging scenarios compare them.
type listed struct {
	id    string
	name  string
	keyed bool
}

func agentsListed(items []agentItem) []listed {
	out := make([]listed, 0, len(items))
	for _, a := range items {
		out = append(out, listed{id: a.ID, name: a.name(), keyed: a.Key != nil})
	}
	return out
}

func mcpServersListed(items []mcpServerItem) []listed {
	out := make([]listed, 0, len(items))
	for _, s := range items {
		out = append(out, listed{id: s.ID, name: s.name(), keyed: s.Key != nil})
	}
	return out
}

func ids(items []listed) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, item.id)
	}
	return out
}

// wantKeyedFirst wants no item with a key after one with none.
func wantKeyedFirst(t *testing.T, what string, items []listed) {
	t.Helper()
	firstKeyless := -1
	for i, item := range items {
		if !item.keyed {
			if firstKeyless < 0 {
				firstKeyless = i
			}
			continue
		}
		if firstKeyless >= 0 {
			t.Errorf("%s: item %d, %s, has a key but comes after item %d, %s, which has none",
				what, i, item.name, firstKeyless, items[firstKeyless].name)
			return
		}
	}
}

// wantFollowed wants the pages, followed from the first to the one with no
// nextCursor, to hold every item of the unpaged list exactly once, in the same
// order, the keyed ones first, with no page longer than limit.
func wantFollowed(t *testing.T, what string, unpaged []listed, pages [][]listed, limit int) {
	t.Helper()
	var flat []listed
	for i, p := range pages {
		if len(p) > limit {
			t.Errorf("%s: page %d holds %d items, more than limit=%d", what, i+1, len(p), limit)
		}
		flat = append(flat, p...)
	}
	got := ids(flat)
	if r := repeated(got); len(r) > 0 {
		t.Errorf("%s: %d items are on more than one page, such as %s", what, len(r), r[0])
	}
	if d := firstDifference(got, ids(unpaged)); d != "" {
		t.Errorf("%s: the %d pages, followed, aren't the unpaged list: %s", what, len(pages), d)
	}
	wantKeyedFirst(t, what+", followed", flat)
}

// repeated are the values that appear more than once in values.
func repeated(values []string) []string {
	seen := map[string]int{}
	var out []string
	for _, v := range values {
		seen[v]++
		if seen[v] == 2 {
			out = append(out, v)
		}
	}
	return out
}

// firstDifference says where got and want part, or is "" when they're equal.
func firstDifference(got, want []string) string {
	for i := 0; i < len(got) && i < len(want); i++ {
		if got[i] != want[i] {
			return fmt.Sprintf("item %d is %s, want %s", i, got[i], want[i])
		}
	}
	if len(got) != len(want) {
		return fmt.Sprintf("%d items, want %d", len(got), len(want))
	}
	return ""
}

// lockedBuffer is where the handler logs.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}
