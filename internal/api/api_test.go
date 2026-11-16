package api_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/Type-B-Digital/auro/internal/api"
	"github.com/Type-B-Digital/auro/internal/auth"
	"github.com/Type-B-Digital/auro/internal/auth/authtest"
	"github.com/Type-B-Digital/auro/internal/identity"
)

const publicURL = "http://127.0.0.1:8080"

type fixture struct {
	store  *authtest.Store
	issuer *authtest.Issuer
	svc    *auth.Service
	h      http.Handler
	logs   *bytes.Buffer
}

func newFixture(t *testing.T, publicURL string) *fixture {
	t.Helper()
	return newConnectFixture(t, publicURL, nil)
}

// newConnectFixture is a fixture whose registry takes connect as Connect's token,
// or none when it's nil.
func newConnectFixture(t *testing.T, publicURL string, connect *api.ConnectToken) *fixture {
	t.Helper()
	return newServingFixture(t, publicURL, connect, &api.Server{})
}

// newServingFixture is newConnectFixture serving srv.
func newServingFixture(t *testing.T, publicURL string, connect *api.ConnectToken, srv *api.Server) *fixture {
	t.Helper()
	f := &fixture{
		store: authtest.NewStore(),
		issuer: &authtest.Issuer{
			Claims:     identity.Claims{Issuer: "https://issuer.northwind.test", Subject: "northwind-maya", Name: "Maya Chen", HasName: true},
			EndSession: "https://issuer.northwind.test/logout",
		},
		logs: &bytes.Buffer{},
	}
	f.svc = auth.New(f.store, f.issuer, publicURL)
	cfg := api.Config{
		PublicURL: publicURL, IssuerURL: "https://issuer.northwind.test",
		Logger: slog.New(slog.NewJSONHandler(f.logs, nil)), Connect: connect,
	}
	f.h = api.NewHandler(cfg, f.svc, srv)
	return f
}

// browser keeps cookies by name, as a browser does for one origin.
type browser struct {
	f       *fixture
	cookies map[string]string
}

func (f *fixture) browser() *browser { return &browser{f: f, cookies: map[string]string{}} }

func (b *browser) do(method, target string, header http.Header) *http.Response {
	req := httptest.NewRequest(method, target, nil)
	for name, values := range header {
		req.Header[name] = values
	}
	for name, value := range b.cookies {
		req.AddCookie(&http.Cookie{Name: name, Value: value})
	}
	rec := httptest.NewRecorder()
	b.f.h.ServeHTTP(rec, req)
	resp := rec.Result()
	for _, c := range resp.Cookies() {
		if c.MaxAge < 0 {
			delete(b.cookies, c.Name)
		} else {
			b.cookies[c.Name] = c.Value
		}
	}
	return resp
}

func (b *browser) get(target string) *http.Response { return b.do(http.MethodGet, target, nil) }

// post is a form POST from the console's own page.
func (b *browser) post(target string) *http.Response {
	return b.do(http.MethodPost, target, http.Header{"Sec-Fetch-Site": {"same-origin"}})
}

// signIn makes a session with these roles through the service, as a finished
// sign-in does, and keeps its cookie.
func (b *browser) signIn(t *testing.T, roles ...string) {
	t.Helper()
	b.f.issuer.Claims.Roles = roles
	l, _, err := b.f.svc.Begin(t.Context(), "/")
	if err != nil {
		t.Fatal(err)
	}
	in, err := b.f.svc.Complete(t.Context(), l.Value(), l.State, b.f.issuer.Approve(l.State))
	if err != nil {
		t.Fatal(err)
	}
	b.cookies["auro_session"] = in.Cookie
}

func body(t *testing.T, resp *http.Response) string {
	t.Helper()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func wantPrivate(t *testing.T, what string, resp *http.Response) {
	t.Helper()
	if got := resp.Header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("%s: Cache-Control is %q, want no-store", what, got)
	}
	if got := resp.Header.Get("Referrer-Policy"); got != "no-referrer" {
		t.Errorf("%s: Referrer-Policy is %q, want no-referrer", what, got)
	}
}

func wantProblem(t *testing.T, resp *http.Response, status int) {
	t.Helper()
	if resp.StatusCode != status {
		t.Fatalf("answered %d, want %d", resp.StatusCode, status)
	}
	if got := resp.Header.Get("Content-Type"); got != "application/problem+json" {
		t.Errorf("the %d's Content-Type is %q, want application/problem+json", status, got)
	}
	var p struct {
		Type   string `json:"type"`
		Status int    `json:"status"`
		Title  string `json:"title"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&p); err != nil {
		t.Fatalf("the %d isn't JSON: %v", status, err)
	}
	if p.Type == "" || p.Status != status || p.Title == "" {
		t.Errorf("the body is %+v, want a type, status %d and a title", p, status)
	}
	if loc := resp.Header.Get("Location"); loc != "" {
		t.Errorf("the %d redirects to %q", status, loc)
	}
}

func TestTheAPI(t *testing.T) {
	f := newFixture(t, publicURL)
	admin, noRoles := f.browser(), f.browser()
	admin.signIn(t, "admin")
	noRoles.signIn(t)

	t.Run("without a session", func(t *testing.T) {
		for _, path := range []string{"/api/v1/me", "/api/v1/anything"} {
			wantProblem(t, f.browser().get(path), http.StatusUnauthorized)
		}
	})
	t.Run("me", func(t *testing.T) {
		resp := admin.get("/api/v1/me")
		wantPrivate(t, "/api/v1/me", resp)
		if got := strings.TrimSpace(body(t, resp)); got != `{"displayName":"Maya Chen","roles":["admin"]}` {
			t.Errorf("/api/v1/me answered %d %s", resp.StatusCode, got)
		}
	})
	t.Run("me with no roles", func(t *testing.T) {
		if got := strings.TrimSpace(body(t, noRoles.get("/api/v1/me"))); got != `{"displayName":"Maya Chen","roles":[]}` {
			t.Errorf("/api/v1/me answered %s", got)
		}
	})
	t.Run("an unknown path", func(t *testing.T) {
		wantProblem(t, admin.get("/api/v1/does-not-exist"), http.StatusNotFound)
		wantProblem(t, admin.get("/api/me"), http.StatusNotFound)
		wantProblem(t, noRoles.get("/api/v1/does-not-exist"), http.StatusForbidden)
	})
	t.Run("a write to me", func(t *testing.T) {
		resp := admin.post("/api/v1/me")
		if got := resp.Header.Get("Allow"); got != "GET" {
			t.Errorf("Allow is %q, want GET", got)
		}
		wantProblem(t, resp, http.StatusMethodNotAllowed)
	})
	t.Run("a request id and one log line", func(t *testing.T) {
		resp := admin.do(http.MethodGet, "/api/v1/anything?tenant=northwind-housing", http.Header{"X-Request-Id": {"northwind-supplied-id"}})
		wantPrivate(t, "a 404", resp)
		id := resp.Header.Get("X-Request-Id")
		if id == "" || id == "northwind-supplied-id" {
			t.Fatalf("X-Request-Id is %q", id)
		}
		var lines []map[string]any
		for _, e := range f.events(t, "api.request") {
			if e["request_id"] == id {
				lines = append(lines, e)
			}
		}
		if len(lines) != 1 {
			t.Fatalf("%d api.request lines for %s, want 1", len(lines), id)
		}
		e := lines[0]
		if e["method"] != "GET" || e["path"] != "/api/v1/anything" || e["status"] != float64(http.StatusNotFound) || e["principal_id"] == nil {
			t.Errorf("the line is %v", e)
		}
		if strings.Contains(f.logs.String(), "northwind-housing") || strings.Contains(f.logs.String(), "northwind-supplied-id") {
			t.Error("the log holds the query string or the client's request id")
		}
	})
	t.Run("a cross-site write", func(t *testing.T) {
		resp := admin.do(http.MethodPost, "/api/v1/me", http.Header{"Sec-Fetch-Site": {"cross-site"}})
		wantProblem(t, resp, http.StatusForbidden)
	})
	t.Run("the database fails", func(t *testing.T) {
		f.store.Fail(errors.New("permission denied for table session"))
		resp := admin.get("/api/v1/me")
		f.store.Fail(nil)
		wantProblem(t, resp, http.StatusServiceUnavailable)
		if len(resp.Cookies()) != 0 {
			t.Errorf("the 503 set %v", resp.Cookies())
		}
		if got := f.events(t, "api.session_failed"); len(got) != 1 || got[0]["err"] == nil {
			t.Errorf("api.session_failed lines: %v", got)
		}
		if resp := admin.get("/api/v1/me"); resp.StatusCode != http.StatusOK {
			t.Errorf("afterwards /api/v1/me answered %d", resp.StatusCode)
		}
	})
}

func TestHealthzIsPublic(t *testing.T) {
	resp := newFixture(t, publicURL).browser().get("/healthz")
	if got := strings.TrimSpace(body(t, resp)); resp.StatusCode != http.StatusOK || !strings.Contains(got, `"service":"registry"`) {
		t.Errorf("/healthz answered %d %s", resp.StatusCode, got)
	}
}

func TestTheShellsGate(t *testing.T) {
	f := newFixture(t, publicURL)
	resp := f.browser().get("/decisions?status=denied&page=2")
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("answered %d, want 302", resp.StatusCode)
	}
	to, err := url.Parse(resp.Header.Get("Location"))
	if err != nil || to.Path != "/auth/login" || to.Query().Get("return_to") != "/decisions?status=denied&page=2" {
		t.Errorf("redirected to %q", resp.Header.Get("Location"))
	}

	b := f.browser()
	b.signIn(t)
	// Past the gate: the shell, or 404 when there's no console build.
	if resp := b.get("/decisions"); resp.StatusCode == http.StatusFound {
		t.Errorf("a session was sent to %q", resp.Header.Get("Location"))
	}

	f.store.Fail(errors.New("connection refused"))
	if resp := b.get("/decisions"); resp.StatusCode != http.StatusServiceUnavailable || len(resp.Cookies()) != 0 {
		t.Errorf("with the database down: %d, %v", resp.StatusCode, resp.Cookies())
	}
}
