package api_test

import (
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/api"
)

// Fictional tokens, the shape Connect's is: 32 random bytes, base64url.
const (
	connectToken = "nW7k2Qx9LpR4vT8mZc1HbY6sJd3FgA5eUo0XiKtVqEw"
	wrongToken   = "Tq4Zr8Lm1Xv6Nb3Kc9Hs2Wd7Jf5Pg0Ye4Ua8Ri1OoBk"
)

const runsPath = "/api/v1/connect-runs"

var connectPrincipal = uuid.MustParse("0193a5e0-0000-7000-8000-00000000c0de")

func connectConfig() *api.ConnectToken {
	return &api.ConnectToken{SHA256: sha256.Sum256([]byte(connectToken)), PrincipalID: connectPrincipal}
}

const createBody = `{"vendor":"microsoft","kind":"audit","accountRef":"northwind-tenant"}`

// send is one request with a body, and the browser's cookies when b isn't nil.
func (f *fixture) send(b *browser, method, path string, header http.Header, body string) *http.Response {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for name, values := range header {
		req.Header[name] = values
	}
	if b != nil {
		for name, value := range b.cookies {
			req.AddCookie(&http.Cookie{Name: name, Value: value})
		}
	}
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	return rec.Result()
}

// problemType is the answer's status and its Problem type, or "" when it isn't
// a Problem.
func problemType(t *testing.T, resp *http.Response) (int, string) {
	t.Helper()
	var p struct {
		Type string `json:"type"`
	}
	if resp.Header.Get("Content-Type") == "application/problem+json" {
		if err := json.NewDecoder(resp.Body).Decode(&p); err != nil {
			t.Fatalf("the %d isn't JSON: %v", resp.StatusCode, err)
		}
	}
	return resp.StatusCode, p.Type
}

func bearer(token string) http.Header { return http.Header{"Authorization": {"Bearer " + token}} }

// sameOrigin is a write from the console's own page.
func sameOrigin(h http.Header) http.Header {
	h = h.Clone()
	if h == nil {
		h = http.Header{}
	}
	h.Set("Sec-Fetch-Site", "same-origin")
	return h
}

// Past the gate, Connect's operations answer 503 until Auro records runs, so a
// 503 unavailable here means the request got through.
func TestConnectsToken(t *testing.T) {
	f := newConnectFixture(t, publicURL, connectConfig())
	admin, noRoles := f.browser(), f.browser()
	admin.signIn(t, "admin")
	noRoles.signIn(t)

	type want struct {
		status int
		typ    string
	}
	through := want{http.StatusServiceUnavailable, "unavailable"}
	unauthorized := want{http.StatusUnauthorized, "no-session"}
	forbidden := want{http.StatusForbidden, "no-role"}

	for _, c := range []struct {
		name         string
		b            *browser
		method, path string
		header       http.Header
		body         string
		want         want
	}{
		{"no token and no session", nil, http.MethodPost, runsPath, nil, createBody, unauthorized},
		{"a wrong token", nil, http.MethodPost, runsPath, bearer(wrongToken), createBody, unauthorized},
		{"Connect's token", nil, http.MethodPost, runsPath, bearer(connectToken), createBody, through},
		{"the scheme in lower case", nil, http.MethodPost, runsPath, http.Header{"Authorization": {"bearer " + connectToken}}, createBody, through},
		{"an empty token", nil, http.MethodPost, runsPath, http.Header{"Authorization": {"Bearer"}}, createBody, unauthorized},
		{"another scheme and no session", nil, http.MethodPost, runsPath, http.Header{"Authorization": {"Basic " + connectToken}}, createBody, unauthorized},
		{"a token for a run's path", nil, http.MethodPut, runsPath + "/" + uuid.NewString() + "/labels", bearer(connectToken), `{"labels":[{"externalId":"nw-label-pi","priority":1}]}`, through},
		{"a console session with a role", admin, http.MethodPost, runsPath, sameOrigin(nil), createBody, forbidden},
		{"a console session with no role", noRoles, http.MethodPost, runsPath, sameOrigin(nil), createBody, forbidden},
		{"a session and Connect's token", admin, http.MethodPost, runsPath, sameOrigin(bearer(connectToken)), createBody, through},
		{"a session and a wrong token", admin, http.MethodPost, runsPath, sameOrigin(bearer(wrongToken)), createBody, unauthorized},
		{"Connect's token from another site", nil, http.MethodPost, runsPath, http.Header{"Authorization": {"Bearer " + connectToken}, "Sec-Fetch-Site": {"cross-site"}}, createBody, through},
		{"Connect's token and a body the contract refuses", nil, http.MethodPost, runsPath, bearer(connectToken), `{"vendor":"microsoft","kind":"audit","accountRef":""}`, want{http.StatusBadRequest, "invalid-request"}},
		{"Connect's token on a path that isn't there", nil, http.MethodGet, runsPath + "/x/y", bearer(connectToken), "", want{http.StatusNotFound, "not-found"}},
		{"Connect's token on me", nil, http.MethodGet, "/api/v1/me", bearer(connectToken), "", unauthorized},
		{"a session and Connect's token on me", admin, http.MethodGet, "/api/v1/me", bearer(connectToken), "", unauthorized},
		{"a session and Connect's token on a console operation", admin, http.MethodGet, "/api/v1/decisions", bearer(connectToken), "", unauthorized},
		{"Connect's token on another path", nil, http.MethodGet, "/api/v1/anything", bearer(connectToken), "", unauthorized},
		{"a session and a token on another path", admin, http.MethodGet, "/api/v1/anything", bearer(wrongToken), "", unauthorized},
	} {
		t.Run(c.name, func(t *testing.T) {
			status, typ := problemType(t, f.send(c.b, c.method, c.path, c.header, c.body))
			if status != c.want.status || typ != c.want.typ {
				t.Errorf("answered %d %q, want %d %q", status, typ, c.want.status, c.want.typ)
			}
		})
	}

	t.Run("a session with a role still reaches the rest of the API", func(t *testing.T) {
		if resp := admin.get("/api/v1/me"); resp.StatusCode != http.StatusOK {
			t.Errorf("/api/v1/me answered %d", resp.StatusCode)
		}
	})
}

// The SHA-256 of an empty string is what hashing an unset shell variable gives.
// Even with it configured, an empty token never gets through.
func TestAnEmptyTokenIsRefused(t *testing.T) {
	f := newConnectFixture(t, publicURL, &api.ConnectToken{SHA256: sha256.Sum256(nil), PrincipalID: connectPrincipal})
	for _, h := range []string{"Bearer", "Bearer ", "bearer   "} {
		status, typ := problemType(t, f.send(nil, http.MethodPost, runsPath, http.Header{"Authorization": {h}}, createBody))
		if status != http.StatusUnauthorized || typ != "no-session" {
			t.Errorf("%q answered %d %q, want 401 no-session", h, status, typ)
		}
	}
}

// A run's path with escaped slashes is one segment to the mux, so it takes the
// session's gate. The contract's router decodes it to a Connect operation, and
// only the generated mux refuses it. This pins that a session never reaches
// Connect's handlers that way, whatever the 404 looks like.
func TestASessionCantReachConnectThroughEscapedSlashes(t *testing.T) {
	f := newConnectFixture(t, publicURL, connectConfig())
	admin := f.browser()
	admin.signIn(t, "admin")
	for _, c := range []struct{ method, path, body string }{
		{http.MethodPut, runsPath + "%2F" + uuid.NewString() + "%2Flabels", `{"labels":[{"externalId":"nw-label-pi"}]}`},
		{http.MethodPost, runsPath + "%2F", createBody},
	} {
		resp := f.send(admin, c.method, c.path, sameOrigin(nil), c.body)
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("%s %s answered %d, want 404", c.method, c.path, resp.StatusCode)
		}
	}
}

func TestWithNoHashEveryTokenIsRefused(t *testing.T) {
	f := newFixture(t, publicURL)
	for _, token := range []string{connectToken, wrongToken} {
		status, typ := problemType(t, f.send(nil, http.MethodPost, runsPath, bearer(token), createBody))
		if status != http.StatusUnauthorized || typ != "no-session" {
			t.Errorf("answered %d %q, want 401 no-session", status, typ)
		}
	}
}

func TestConnectsRequestsAreLoggedWithoutTheToken(t *testing.T) {
	f := newConnectFixture(t, publicURL, connectConfig())
	resp := f.send(nil, http.MethodPost, runsPath, bearer(connectToken), createBody)
	id := resp.Header.Get("X-Request-Id")
	f.send(nil, http.MethodPost, runsPath, bearer(wrongToken), createBody)
	f.send(nil, http.MethodGet, "/api/v1/me", bearer(connectToken), "")

	var line map[string]any
	for _, e := range f.events(t, "api.request") {
		if e["request_id"] == id {
			line = e
		}
	}
	if line == nil || line["principal_id"] != connectPrincipal.String() {
		t.Errorf("the line for Connect's request is %v, want principal_id %s", line, connectPrincipal)
	}
	if n := len(f.events(t, "api.request")); n != 3 {
		t.Errorf("%d api.request lines, want 3", n)
	}
	for _, token := range []string{connectToken, wrongToken} {
		if strings.Contains(f.logs.String(), token) {
			t.Errorf("the log holds a token: %s", f.logs.String())
		}
	}
}
