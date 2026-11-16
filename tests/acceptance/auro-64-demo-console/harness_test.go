//go:build acceptance

// Package democonsole holds the locked acceptance tests of AURO-64, written from
// the plan before any code exists (ADR-007, ADR-008). design.md's test strategy
// fixes how they reach the system, as AURO-85's are built: api.NewHandler with
// auth.New on the authtest fakes for sessions, and a logger writing to a buffer.
// The difference is the Server: its fields are the three readers on a dbtest
// database, seeded with Seed, through PoolAs(t, "auro_registry"), with a
// temporary evidence directory. Requests go through httptest, and the tests
// assert only on status, headers, body and log lines. Rows a scenario needs
// beyond the seed are committed with plain SQL as auro_migrate, the database
// owner. The metadata scenario reads the committed api/openapi/openapi.yaml.
//
// The names these tests use that aren't on develop yet are the ones design.md's
// Go block lists: the api.Server fields, decisionlog.NewReader,
// approvals.NewReader and evidence.New. So they can't compile until group 3.
//
// Each Test is one requirement of specs/console-api/spec.md, and each subtest is
// one of its scenarios, by name. A subtest whose comment starts "Not a scenario"
// checks the requirement's own sentence, or a line of design.md that the
// requirement relies on. The console spec's scenarios belong to Vitest,
// Playwright and the walkthrough, so none is here.
package democonsole

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Type-B-Digital/auro/internal/api"
	"github.com/Type-B-Digital/auro/internal/approvals"
	"github.com/Type-B-Digital/auro/internal/auth"
	"github.com/Type-B-Digital/auro/internal/auth/authtest"
	"github.com/Type-B-Digital/auro/internal/db/dbtest"
	"github.com/Type-B-Digital/auro/internal/decisionlog"
	"github.com/Type-B-Digital/auro/internal/evidence"
	"github.com/Type-B-Digital/auro/internal/identity"
)

// publicURL is the console's origin, as AURO-85's table asks, so the session
// cookie is named auro_session.
const publicURL = "http://127.0.0.1:8080"

// sessionCookie is the session cookie's name under publicURL.
const sessionCookie = "auro_session"

// issuerURL is the fake issuer's, for the claims and api.Config. It is fictional.
const issuerURL = "https://id.northwind.test/realms/auro"

// env is the registry's whole API handler over one seeded database, with
// everything it logs in log, as JSON lines.
type env struct {
	db      *dbtest.DB
	store   *authtest.Store
	issuer  *authtest.Issuer
	svc     *auth.Service
	handler http.Handler
	log     *lockedBuffer

	// base is a temporary directory. evidenceDir, what AURO_EVIDENCE_DIR would
	// name, sits three levels below it at base/a/b/evidence, so a storage key
	// that climbs out of it can be pointed at a real file under base.
	base        string
	evidenceDir string

	// The ids the seed wrote, read before any scenario adds a row.
	seededDecisions []string
	seededApprovals []string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	d := dbtest.New(t)
	d.Seed(t)
	e := &env{
		db:     d,
		store:  authtest.NewStore(),
		issuer: &authtest.Issuer{},
		log:    &lockedBuffer{},
		base:   t.TempDir(),
	}
	e.evidenceDir = filepath.Join(e.base, "a", "b", "evidence")
	if err := os.MkdirAll(e.evidenceDir, 0o750); err != nil {
		t.Fatalf("make the evidence directory: %v", err)
	}
	e.seededDecisions = allStrings(t, d, `SELECT id::text FROM decisions.decision`)
	e.seededApprovals = allStrings(t, d, `SELECT id::text FROM approvals.approval`)

	pool := d.PoolAs(t, roleRegistry)
	packs, err := evidence.New(pool, e.evidenceDir)
	if err != nil {
		t.Fatalf("evidence.New on an existing directory: %v", err)
	}
	e.svc = auth.New(e.store, e.issuer, publicURL)
	e.handler = api.NewHandler(api.Config{
		PublicURL: publicURL,
		IssuerURL: issuerURL,
		Logger:    slog.New(slog.NewJSONHandler(e.log, nil)),
	}, e.svc, &api.Server{
		Decisions: decisionlog.NewReader(pool),
		Approvals: approvals.NewReader(pool),
		Evidence:  packs,
	})
	return e
}

// session is one completed sign-in.
type session struct {
	cookie      string
	principalID string
}

// signIn signs a new person in through the service on the fake issuer, as
// AURO-85's design.md describes. The roles claim is absent when roles is.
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
	return session{cookie: in.Cookie, principalID: in.PrincipalID.String()}
}

// The three roles, each alone, on fictional Northwind staff.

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

func wantStatus(t *testing.T, resp response, want int) {
	t.Helper()
	if resp.status != want {
		t.Fatalf("answered %d, want %d:\n%s", resp.status, want, resp.body)
	}
}

// wantMediaType wants the response's Content-Type to be want, with any parameters.
func wantMediaType(t *testing.T, resp response, want string) {
	t.Helper()
	got := resp.header.Get("Content-Type")
	if mediaType, _, err := mime.ParseMediaType(got); err != nil || mediaType != want {
		t.Errorf("Content-Type is %q, want %s", got, want)
	}
}

// wantProblem wants status and a Problem as ADR-030 and the requirement describe
// it: application/problem+json, no Location, a type, a status equal to the
// response's, and a non-empty title.
func wantProblem(t *testing.T, resp response, status int, typ string) {
	t.Helper()
	wantStatus(t, resp, status)
	if loc := resp.header.Get("Location"); loc != "" {
		t.Errorf("the %d carries Location %q, want none", status, loc)
	}
	wantMediaType(t, resp, "application/problem+json")
	var body map[string]any
	if err := json.Unmarshal(resp.body, &body); err != nil {
		t.Fatalf("the %d's body is not a JSON object: %v\n%s", status, err, resp.body)
	}
	if got, ok := body["status"].(float64); !ok || got != float64(status) {
		t.Errorf("the body's status is %v, want %d", body["status"], status)
	}
	if title, ok := body["title"].(string); !ok || strings.TrimSpace(title) == "" {
		t.Errorf("the body's title is %v, want a sentence", body["title"])
	}
	if got, _ := body["type"].(string); got != typ {
		t.Errorf("the body's type is %v, want %q", body["type"], typ)
	}
}

// problemTitle is the title of a Problem body.
func problemTitle(t *testing.T, resp response) string {
	t.Helper()
	var body struct {
		Title string `json:"title"`
	}
	if err := json.Unmarshal(resp.body, &body); err != nil {
		t.Fatalf("the %d's body is not a JSON object: %v\n%s", resp.status, err, resp.body)
	}
	return body.Title
}

// wantNoData wants a body that holds a Problem's fields and nothing else: no
// items, no record, no file.
func wantNoData(t *testing.T, resp response) {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(resp.body, &body); err != nil {
		t.Fatalf("the %d's body is not a JSON object: %v\n%s", resp.status, err, resp.body)
	}
	for key := range body {
		if !slices.Contains([]string{"type", "status", "title", "detail"}, key) {
			t.Errorf("the %d's body holds %q, want only a Problem's fields:\n%s", resp.status, key, resp.body)
		}
	}
}

// headerHas reports whether one of name's comma-separated values is token.
func headerHas(h http.Header, name, token string) bool {
	for _, value := range h.Values(name) {
		for part := range strings.SplitSeq(value, ",") {
			if strings.EqualFold(strings.TrimSpace(part), token) {
				return true
			}
		}
	}
	return false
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

// mark is how much has been logged so far, for events.
func (l *lockedBuffer) mark() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Len()
}

// events are the JSON lines logged after mark whose msg is msg, in order.
func (l *lockedBuffer) events(mark int, msg string) []map[string]any {
	var found []map[string]any
	for line := range strings.Lines(l.String()[mark:]) {
		var entry map[string]any
		if json.Unmarshal([]byte(line), &entry) != nil {
			continue
		}
		if entry["msg"] == msg {
			found = append(found, entry)
		}
	}
	return found
}

// holdsValue reports whether want is one of v's string values, at any depth, so
// a log line can be checked for an ID whatever its key or group.
func holdsValue(v any, want string) bool {
	if want == "" {
		return false
	}
	switch x := v.(type) {
	case string:
		return strings.EqualFold(x, want)
	case map[string]any:
		for _, inner := range x {
			if holdsValue(inner, want) {
				return true
			}
		}
	case []any:
		for _, inner := range x {
			if holdsValue(inner, want) {
				return true
			}
		}
	}
	return false
}

// root is the repository's root: go test runs a package's tests in its directory.
func root(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatalf("find the repository root: %v", err)
	}
	return dir
}
