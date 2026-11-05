//go:build acceptance

// Package apiconventions holds the locked acceptance tests of AURO-85, written from
// the plan before any code exists (ADR-007, ADR-008). design.md's test strategy
// fixes how they reach the system. The contract scenarios read the committed
// api/openapi/openapi.yaml and api/jsonschema/. The HTTP scenarios build
// api.NewHandler on the authtest fakes, with the logger writing to a buffer, and
// speak only HTTP to it through httptest, asserting on status, headers, body and
// log lines. They use only the names in design.md's table, which are on develop
// with those signatures, so they compile before this change exists. None needs a
// database, Docker or a built binary.
//
// Each Test is one requirement, of specs/api-conventions/spec.md or of the
// specs/console-login/spec.md delta, and each subtest is one of its scenarios, by
// name. Scenarios marked "(unit test)" or "(walkthrough)" are not here. Of the
// console-login delta, only the scenarios design.md lists are.
package apiconventions

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Type-B-Digital/auro/internal/api"
	"github.com/Type-B-Digital/auro/internal/auth"
	"github.com/Type-B-Digital/auro/internal/auth/authtest"
	"github.com/Type-B-Digital/auro/internal/identity"
)

// publicURL is the console's origin, as design.md's table asks, so the session
// cookie is named auro_session.
const publicURL = "http://127.0.0.1:8080"

// sessionCookie is the session cookie's name under publicURL.
const sessionCookie = "auro_session"

// issuerURL is the fake issuer's, for the claims and api.Config. It is fictional.
const issuerURL = "https://id.northwind.test/realms/auro"

// errStoreDown is what the session store fails with in the database scenarios.
var errStoreDown = errors.New("northwind: the session store is unreachable")

// env is the registry's whole handler on fresh fakes, with everything it logs in
// log, as JSON lines.
type env struct {
	store   *authtest.Store
	issuer  *authtest.Issuer
	svc     *auth.Service
	handler http.Handler
	log     *lockedBuffer
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{
		store:  authtest.NewStore(),
		issuer: &authtest.Issuer{},
		log:    &lockedBuffer{},
	}
	e.svc = auth.New(e.store, e.issuer, publicURL)
	e.handler = api.NewHandler(api.Config{
		PublicURL: publicURL,
		IssuerURL: issuerURL,
		Logger:    slog.New(slog.NewJSONHandler(e.log, nil)),
	}, e.svc, &api.Server{})
	return e
}

// session is one completed sign-in.
type session struct {
	cookie      string
	principalID string
	subject     string
}

// signIn signs a new person in as design.md describes, through the service on the
// fake issuer. The name claim is absent when name is empty, and the roles claim
// when roles is.
func (e *env) signIn(t *testing.T, name string, roles ...string) session {
	t.Helper()
	subject := "northwind-staff-" + strings.ToLower(rand.Text()[:10])
	e.issuer.Claims = identity.Claims{
		Issuer:  issuerURL,
		Subject: subject,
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
	return session{cookie: in.Cookie, principalID: in.PrincipalID.String(), subject: subject}
}

// admin signs in Maya Chen, a fictional Northwind administrator.
func (e *env) admin(t *testing.T) session {
	t.Helper()
	return e.signIn(t, "Maya Chen", "admin")
}

// response is what the handler answered.
type response struct {
	status  int
	header  http.Header
	body    []byte
	cookies []*http.Cookie
}

// cookie is the response's Set-Cookie for name, or nil.
func (resp response) cookie(name string) *http.Cookie {
	for _, c := range resp.cookies {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// do sends one request through the handler, with s's session cookie when s isn't
// nil.
func (e *env) do(t *testing.T, method, path string, s *session, header http.Header) response {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, publicURL+path, nil)
	for name, values := range header {
		for _, value := range values {
			req.Header.Add(name, value)
		}
	}
	if s != nil {
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: s.cookie})
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	res := rec.Result()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read the answer to %s %s: %v", method, path, err)
	}
	return response{status: res.StatusCode, header: res.Header, body: body, cookies: res.Cookies()}
}

func (e *env) get(t *testing.T, path string, s *session) response {
	t.Helper()
	return e.do(t, http.MethodGet, path, s, nil)
}

// post is a POST as a browser sends it, with fetchSite as Sec-Fetch-Site and the
// matching Origin.
func (e *env) post(t *testing.T, path string, s *session, fetchSite string) response {
	t.Helper()
	origin := publicURL
	if fetchSite != "same-origin" {
		origin = "https://evil.example"
	}
	return e.do(t, http.MethodPost, path, s, http.Header{
		"Sec-Fetch-Site": {fetchSite},
		"Origin":         {origin},
	})
}

func wantStatus(t *testing.T, resp response, want int) {
	t.Helper()
	if resp.status != want {
		t.Fatalf("answered %d, want %d:\n%s", resp.status, want, resp.body)
	}
}

// wantProblem wants status, and the Problem that "Every error under /api/ is a
// Problem" describes: application/problem+json, no Location, a type, a status
// equal to the response's, and a non-empty title. An empty typ accepts any
// non-empty type.
func wantProblem(t *testing.T, resp response, status int, typ string) {
	t.Helper()
	wantStatus(t, resp, status)
	if loc := resp.header.Get("Location"); loc != "" {
		t.Errorf("the %d carries Location %q, want none", status, loc)
	}
	contentType := resp.header.Get("Content-Type")
	if mediaType, _, err := mime.ParseMediaType(contentType); err != nil || mediaType != "application/problem+json" {
		t.Errorf("the %d's Content-Type is %q, want application/problem+json", status, contentType)
	}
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
	got, ok := body["type"].(string)
	switch {
	case !ok || got == "":
		t.Errorf("the body's type is %v, want a type", body["type"])
	case typ != "" && got != typ:
		t.Errorf("the body's type is %q, want %q", got, typ)
	}
	if detail, present := body["detail"]; present {
		if _, ok := detail.(string); !ok {
			t.Errorf("the body's detail is %v, want a string", detail)
		}
	}
}

// wantAPIHeaders wants the three headers that every response under /api/ carries.
func wantAPIHeaders(t *testing.T, resp response) {
	t.Helper()
	if ids := resp.header.Values("X-Request-Id"); len(ids) != 1 || strings.TrimSpace(ids[0]) == "" {
		t.Errorf("X-Request-Id is %q, want one non-empty value", ids)
	}
	if !headerHas(resp.header, "Cache-Control", "no-store") {
		t.Errorf("Cache-Control is %q, want no-store", resp.header.Values("Cache-Control"))
	}
	if !headerHas(resp.header, "Referrer-Policy", "no-referrer") {
		t.Errorf("Referrer-Policy is %q, want no-referrer", resp.header.Values("Referrer-Policy"))
	}
}

// headerTokens is every comma-separated value of name, trimmed.
func headerTokens(h http.Header, name string) []string {
	var tokens []string
	for _, value := range h.Values(name) {
		for part := range strings.SplitSeq(value, ",") {
			if token := strings.TrimSpace(part); token != "" {
				tokens = append(tokens, token)
			}
		}
	}
	return tokens
}

// headerHas reports whether one of name's comma-separated values is token.
func headerHas(h http.Header, name, token string) bool {
	return slices.ContainsFunc(headerTokens(h, name), func(got string) bool { return strings.EqualFold(got, token) })
}

// cleared reports whether a Set-Cookie deletes its cookie.
func cleared(c *http.Cookie) bool {
	return c.MaxAge < 0 || c.Value == "" || (!c.Expires.IsZero() && c.Expires.Before(time.Now()))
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

// The requests of the "Every error under /api/ is a Problem" scenarios, which the
// headers scenario makes again. Each runs on the env it's given.

// noSession asks for /api/v1/me with no cookie.
func noSession(t *testing.T, e *env) response {
	t.Helper()
	return e.get(t, "/api/v1/me", nil)
}

// noRole is a person signed in with no roles, asking for a path other than
// /api/v1/me.
func noRole(t *testing.T, e *env) response {
	t.Helper()
	s := e.signIn(t, "")
	return e.get(t, "/api/v1/anything", &s)
}

// unknownPath is an administrator asking for a path the contract doesn't hold.
func unknownPath(t *testing.T, e *env) response {
	t.Helper()
	s := e.admin(t)
	return e.get(t, "/api/v1/anything", &s)
}

// wrongMethod is an administrator posting from the console's own page to a path
// that takes only GET.
func wrongMethod(t *testing.T, e *env) response {
	t.Helper()
	s := e.admin(t)
	return e.post(t, "/api/v1/me", &s, "same-origin")
}

// crossSiteWrite is s posting to /api/v1/me from another site.
func crossSiteWrite(t *testing.T, e *env, s session) response {
	t.Helper()
	return e.post(t, "/api/v1/me", &s, "cross-site")
}

// databaseFails is s asking for /api/v1/me while every call to the session store
// fails. It first checks that s answers, and mends the store afterwards.
func databaseFails(t *testing.T, e *env, s session) response {
	t.Helper()
	if before := e.get(t, "/api/v1/me", &s); before.status != http.StatusOK {
		t.Fatalf("before the store fails, /api/v1/me answered %d, want 200:\n%s", before.status, before.body)
	}
	e.store.Fail(errStoreDown)
	resp := e.get(t, "/api/v1/me", &s)
	e.store.Fail(nil)
	return resp
}

// signedInMe is an administrator asking who is signed in.
func signedInMe(t *testing.T, e *env) response {
	t.Helper()
	s := e.admin(t)
	return e.get(t, "/api/v1/me", &s)
}
