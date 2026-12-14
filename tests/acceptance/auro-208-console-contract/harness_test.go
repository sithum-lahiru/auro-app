//go:build acceptance

// Package rulesandagents holds the locked acceptance tests of AURO-208, written
// from the plan before any code exists (ADR-007, ADR-008). design.md's test
// strategy fixes how they reach the system, as AURO-161's locked suite does:
//
//   - The shape scenarios read the committed api/openapi/openapi.yaml and list
//     api/jsonschema/. Wherever the spec says a field "is" or "refers to" a named
//     schema, a direct $ref and an allOf holding only that $ref both pass, so a
//     doc comment on a field can't break a test.
//   - "no session" and "an approver" go over HTTP through api.NewHandler on the
//     authtest fakes, with an empty api.Server. Both refusals come before any
//     handler runs, so they stay true once the tickets that serve the four
//     operations replace their 503 stubs.
//
// They use only names already on develop, with the signatures AURO-161's locked
// harness uses, so they compile before this change exists. None needs a
// database, Docker or a built binary.
//
// What the operations answer beyond shape and access belongs to the tickets that
// serve them (design.md, decision 1), so nothing here reads an order, a filter's
// effect, a count or a default.
//
// Each Test is one requirement of specs/console-api/spec.md's delta, and each
// subtest one of its scenarios, by name. Scenarios marked "(unit test)" are the
// implementer's, and aren't here. A subtest whose comment starts "Not a
// scenario" checks the requirement's own sentence.
//
// source_filter_test.go holds "Agents filtered by source" alone, and defines
// nothing another file uses, so it can be retired with its tests.lock line if
// decision 3 of the 10 Dec sprint plan says no (design.md, decision 4).
package rulesandagents

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Type-B-Digital/auro/internal/api"
	"github.com/Type-B-Digital/auro/internal/auth"
	"github.com/Type-B-Digital/auro/internal/auth/authtest"
	"github.com/Type-B-Digital/auro/internal/identity"
)

// publicURL is the console's origin, as AURO-85's tests have it, so the session
// cookie is named auro_session.
const publicURL = "http://127.0.0.1:8080"

// sessionCookie is the session cookie's name under publicURL.
const sessionCookie = "auro_session"

// issuerURL is the fake issuer's, for the claims and api.Config. It is fictional.
const issuerURL = "https://id.northwind.test/realms/auro"

// env is the registry's whole public API handler on fresh fakes, with everything
// it logs in log, as JSON lines.
type env struct {
	issuer  *authtest.Issuer
	svc     *auth.Service
	handler http.Handler
	log     *lockedBuffer
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{
		issuer: &authtest.Issuer{},
		log:    &lockedBuffer{},
	}
	e.svc = auth.New(authtest.NewStore(), e.issuer, publicURL)
	e.handler = api.NewHandler(api.Config{
		PublicURL: publicURL,
		IssuerURL: issuerURL,
		Logger:    slog.New(slog.NewJSONHandler(e.log, nil)),
	}, e.svc, &api.Server{})
	return e
}

// signIn signs a new person in through the service on the fake issuer, as
// AURO-161's harness does, and returns the session cookie's value.
func (e *env) signIn(t *testing.T, name string, roles ...string) string {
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
	return in.Cookie
}

// response is what the handler answered.
type response struct {
	status int
	header http.Header
	body   []byte
}

// get sends one GET through the handler, with cookie as the session cookie when
// it isn't empty.
func (e *env) get(t *testing.T, path, cookie string) response {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, publicURL+path, nil)
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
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
	contentType := resp.header.Get("Content-Type")
	if mediaType, _, err := mime.ParseMediaType(contentType); err != nil || mediaType != "application/problem+json" {
		t.Errorf("%s: the %d's Content-Type is %q, want application/problem+json", what, status, contentType)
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

// wantNoData wants a body that holds a Problem's fields and nothing else.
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
