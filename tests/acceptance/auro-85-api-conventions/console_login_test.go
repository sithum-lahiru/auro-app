//go:build acceptance

package apiconventions

// The specs/console-login/spec.md delta. design.md locks here only the scenarios
// whose text this change alters and that run on the fakes. The rest stay as
// AURO-71 locked them. On the fakes, authtest.Store's clock stands in for the
// database's, and a session that still answers /api/v1/me stands in for its row.

import (
	"bytes"
	"encoding/json"
	"net/http"
	"reflect"
	"testing"
	"time"
)

// Requirement: Roles are a closed set.
func TestRolesAreAClosedSet(t *testing.T) {
	t.Run("no roles", func(t *testing.T) {
		e := newEnv(t)
		s := e.signIn(t, "") // fails the test unless the sign-in succeeds
		resp := e.get(t, "/api/v1/me", &s)
		wantStatus(t, resp, http.StatusOK)
		var body map[string]any
		if err := json.Unmarshal(resp.body, &body); err != nil {
			t.Fatalf("/api/v1/me's body is not a JSON object: %v\n%s", err, resp.body)
		}
		if roles, ok := body["roles"].([]any); !ok || len(roles) != 0 {
			t.Errorf("/api/v1/me answered %s, want roles: []", resp.body)
		}
	})
}

// Requirement: Sessions live in Postgres and hold no token.
func TestSessionsLiveInPostgresAndHoldNoToken(t *testing.T) {
	// signedIn is a session that answers /api/v1/me.
	signedIn := func(t *testing.T, e *env) session {
		t.Helper()
		s := e.signIn(t, "", "auditor")
		if resp := e.get(t, "/api/v1/me", &s); resp.status != http.StatusOK {
			t.Fatalf("a fresh session got %d from /api/v1/me, want 200:\n%s", resp.status, resp.body)
		}
		return s
	}

	t.Run("absolute expiry", func(t *testing.T) {
		e := newEnv(t)
		s := signedIn(t, e)
		// A request every 50 minutes keeps the session from idling, so only its 8
		// hours can end it.
		const step = 50 * time.Minute
		var elapsed time.Duration
		for elapsed+step < 8*time.Hour {
			e.store.Advance(step)
			elapsed += step
			if resp := e.get(t, "/api/v1/me", &s); resp.status != http.StatusOK {
				t.Fatalf("%s after sign-in, with a request every 50 minutes, /api/v1/me answered %d, want 200 until 8 hours have passed",
					elapsed, resp.status)
			}
		}
		e.store.Advance(8*time.Hour - elapsed + time.Minute)
		wantProblem(t, e.get(t, "/api/v1/me", &s), http.StatusUnauthorized, "")
	})

	t.Run("idle expiry", func(t *testing.T) {
		e := newEnv(t)
		s := signedIn(t, e)
		e.store.Advance(61 * time.Minute)
		wantProblem(t, e.get(t, "/api/v1/me", &s), http.StatusUnauthorized, "")
	})

	t.Run("a retired principal mid-session", func(t *testing.T) {
		e := newEnv(t)
		s := signedIn(t, e)
		e.store.Retire(s.subject)
		wantProblem(t, e.get(t, "/api/v1/me", &s), http.StatusUnauthorized, "")
	})

	t.Run("the database fails", func(t *testing.T) {
		e := newEnv(t)
		s := e.admin(t)
		resp := databaseFails(t, e, s)
		wantProblem(t, resp, http.StatusServiceUnavailable, "unavailable")
		if c := resp.cookie(sessionCookie); c != nil && cleared(c) {
			t.Errorf("the 503 clears the session cookie: %s", c.Raw)
		}
		if me := e.get(t, "/api/v1/me", &s); me.status != http.StatusOK {
			t.Errorf("once the store answers again, the same cookie gets %d from /api/v1/me, want 200", me.status)
		}
	})
}

// Requirement: Routes refuse what they should.
func TestRoutesRefuseWhatTheyShould(t *testing.T) {
	t.Run("the API without a session", func(t *testing.T) {
		e := newEnv(t)
		for _, path := range []string{"/api/v1/me", "/api/v1/anything"} {
			t.Run(path, func(t *testing.T) {
				wantProblem(t, e.get(t, path, nil), http.StatusUnauthorized, "no-session")
			})
		}
	})

	t.Run("an unknown API path with a session", func(t *testing.T) {
		e := newEnv(t)
		s := e.signIn(t, "", "approver")
		resp := e.get(t, "/api/v1/does-not-exist", &s)
		wantProblem(t, resp, http.StatusNotFound, "not-found")
		if page := bytes.ToLower(resp.body); bytes.Contains(page, []byte("<html")) || bytes.Contains(page, []byte("<!doctype")) {
			t.Error("answered with index.html")
		}
	})

	t.Run("the API with no roles", func(t *testing.T) {
		e := newEnv(t)
		s := e.signIn(t, "")
		wantProblem(t, e.get(t, "/api/v1/does-not-exist", &s), http.StatusForbidden, "no-role")
	})

	// For /api/v1/me only, as design.md locks it. /auth/logout stays with AURO-71.
	t.Run("a cross-site write", func(t *testing.T) {
		e := newEnv(t)
		s := e.admin(t)
		wantProblem(t, crossSiteWrite(t, e, s), http.StatusForbidden, "cross-origin")
		if me := e.get(t, "/api/v1/me", &s); me.status != http.StatusOK {
			t.Errorf("after the cross-site POST, the session gets %d from /api/v1/me, want 200: it must remain", me.status)
		}
	})
}

// Requirement: The API says who is signed in.
func TestTheAPISaysWhoIsSignedIn(t *testing.T) {
	t.Run("signed in", func(t *testing.T) {
		e := newEnv(t)
		s := e.signIn(t, "Maya Chen", "admin")
		resp := e.get(t, "/api/v1/me", &s)
		wantStatus(t, resp, http.StatusOK)
		var got map[string]any
		if err := json.Unmarshal(resp.body, &got); err != nil {
			t.Fatalf("the body is not a JSON object: %v\n%s", err, resp.body)
		}
		want := map[string]any{"displayName": "Maya Chen", "roles": []any{"admin"}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf(`/api/v1/me answered %s, want {"displayName": "Maya Chen", "roles": ["admin"]}`, resp.body)
		}
		if !headerHas(resp.header, "Cache-Control", "no-store") {
			t.Errorf("Cache-Control is %q, want no-store", resp.header.Values("Cache-Control"))
		}
	})
}
