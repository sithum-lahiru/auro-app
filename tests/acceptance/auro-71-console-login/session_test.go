//go:build acceptance

package consolelogin

import (
	"encoding/hex"
	"net/http"
	"strings"
	"testing"
	"time"
)

// Requirement: Sessions live in Postgres and hold no token.
func TestSessionsLiveInPostgresAndHoldNoToken(t *testing.T) {
	e := newEnv(t)
	r := e.start(t, setup{})

	t.Run("what is stored", func(t *testing.T) {
		s := r.browser().signIn(t, "", person(newSubject(), map[string]any{"name": "Jamie Ward"}))

		var idLength int
		var eightHours, emptyData bool
		err := e.db.Pool.QueryRow(t.Context(), `
			SELECT octet_length(id), expires_at - created_at = interval '8 hours', data = '{}'::jsonb
			FROM auth.session WHERE id = $1`, sessionID(s.cookie)).Scan(&idLength, &eightHours, &emptyData)
		if err != nil {
			t.Fatalf("no auth.session row has the sha256 of the cookie as its id: %v", err)
		}
		if idLength != 32 {
			t.Errorf("auth.session.id is %d bytes, want 32", idLength)
		}
		if !eightHours {
			t.Error("expires_at is not exactly 8 hours after created_at")
		}
		if !emptyData {
			t.Error("data is not {}")
		}

		tokens := r.issuer.tokensFor(s.code)
		if len(tokens) != 2 {
			t.Fatalf("the issuer has %d tokens for the sign-in's code, want an ID token and an access token", len(tokens))
		}
		idToken, accessToken := tokens[0], tokens[1]
		look := map[string]string{
			"the session cookie":        s.cookie,
			"the session cookie as hex": hex.EncodeToString([]byte(s.cookie)),
			"the ID token":              idToken,
			"the ID token's signature":  idToken[strings.LastIndex(idToken, ".")+1:],
			"the access token":          accessToken,
		}
		if raw, err := b64.DecodeString(s.cookie); err == nil {
			look["the session cookie's bytes as hex"] = hex.EncodeToString(raw)
		}
		everything := databaseText(t, e.db)
		for what, value := range look {
			if strings.Contains(everything, value) {
				t.Errorf("%s appears in the database", what)
			}
		}
	})

	t.Run("cookie attributes", func(t *testing.T) {
		s := r.browser().signIn(t, "", person(newSubject(), nil))
		c := s.callback.cookie("auro_session")
		if c == nil {
			t.Fatalf("no cookie named auro_session; Set-Cookie: %q", s.callback.header.Values("Set-Cookie"))
		}
		if !c.HttpOnly {
			t.Error("the session cookie is not HttpOnly")
		}
		if c.SameSite != http.SameSiteLaxMode {
			t.Errorf("the session cookie's SameSite is %v, want Lax", c.SameSite)
		}
		if c.MaxAge != 0 || strings.Contains(strings.ToLower(c.Raw), "max-age") {
			t.Errorf("the session cookie has a Max-Age: %s", c.Raw)
		}
		if c.Path != "/" {
			t.Errorf("the session cookie's Path is %q, want /", c.Path)
		}
		if !base64url43.MatchString(c.Value) {
			t.Errorf("the session cookie's value is %d characters and not all base64url, want 43", len(c.Value))
		}
	})

	t.Run("cookie attributes on HTTPS", func(t *testing.T) {
		secure := e.start(t, setup{publicURL: "https://auro.northwind.test"})
		s := secure.browser().signIn(t, "", person(newSubject(), nil))
		c := s.callback.cookie("__Host-auro_session")
		if c == nil {
			t.Fatalf("no cookie named __Host-auro_session; Set-Cookie: %q", s.callback.header.Values("Set-Cookie"))
		}
		if !c.Secure {
			t.Error("the session cookie is not Secure")
		}
		if c.Path != "/" {
			t.Errorf("the session cookie's Path is %q, want /", c.Path)
		}
		if !c.HttpOnly {
			t.Error("the session cookie is not HttpOnly")
		}
		if c.SameSite != http.SameSiteLaxMode {
			t.Errorf("the session cookie's SameSite is %v, want Lax", c.SameSite)
		}
	})

	// signedInBrowser is a browser whose session answers /api/me.
	signedInBrowser := func(t *testing.T) (*browser, signedIn) {
		t.Helper()
		b := r.browser()
		s := b.signIn(t, "", person(newSubject(), map[string]any{"roles": []string{"auditor"}}))
		wantStatus(t, b.get(t, "/api/me"), http.StatusOK)
		return b, s
	}

	t.Run("absolute expiry", func(t *testing.T) {
		b, s := signedInBrowser(t)
		mustExec(t, e.db, `
			UPDATE auth.session SET expires_at = now() - interval '1 minute', last_seen_at = now()
			WHERE id = $1`, sessionID(s.cookie))
		wantStatus(t, b.get(t, "/api/me"), http.StatusUnauthorized)
	})

	t.Run("idle expiry", func(t *testing.T) {
		b, s := signedInBrowser(t)
		mustExec(t, e.db, `UPDATE auth.session SET last_seen_at = now() - interval '61 minutes' WHERE id = $1`,
			sessionID(s.cookie))
		wantStatus(t, b.get(t, "/api/me"), http.StatusUnauthorized)
	})

	t.Run("a retired principal mid-session", func(t *testing.T) {
		b, s := signedInBrowser(t)
		retire(t, e.db, readSession(t, e.db, s.cookie).principalID)
		wantStatus(t, b.get(t, "/api/me"), http.StatusUnauthorized)
	})

	t.Run("last seen is throttled", func(t *testing.T) {
		b, s := signedInBrowser(t)
		id := sessionID(s.cookie)
		// Two minutes old, so the first request may write it, and no later one may.
		mustExec(t, e.db, `UPDATE auth.session SET last_seen_at = now() - interval '2 minutes' WHERE id = $1`, id)
		lastSeen := func() string {
			return queryString(t, e.db, `SELECT last_seen_at::text FROM auth.session WHERE id = $1`, id)
		}

		seen := []string{lastSeen()}
		started := time.Now()
		for range 20 {
			wantStatus(t, b.get(t, "/api/me"), http.StatusOK)
			seen = append(seen, lastSeen())
		}
		if time.Since(started) >= time.Minute {
			t.Fatal("20 requests took over a minute, so this run says nothing about the throttle")
		}
		changes := 0
		for i := 1; i < len(seen); i++ {
			if seen[i] != seen[i-1] {
				changes++
			}
		}
		if changes > 1 {
			t.Errorf("last_seen_at changed %d times in 20 requests inside a minute, want at most once: %q", changes, seen)
		}
	})

	t.Run("old sessions are cleaned up", func(t *testing.T) {
		maya, mayaIdentity, _ := seededPerson(t, e.db, r.issuer.url, "maya.chen")
		stale := sessionID("northwind-stale-" + randomString(16))
		mustExec(t, e.db, `
			INSERT INTO auth.session (id, principal_id, identity_id, roles, created_at, expires_at, last_seen_at)
			VALUES ($1, $2, $3, '{}', now() - interval '9 hours', now() - interval '1 hour', now() - interval '2 hours')`,
			stale, maya, mayaIdentity)

		r.browser().signIn(t, "", person(newSubject(), nil))

		if n := countRows(t, e.db, `SELECT count(*) FROM auth.session WHERE id = $1`, stale); n != 0 {
			t.Error("the expired session row is still there after a sign-in")
		}
	})

	t.Run("the database fails", func(t *testing.T) {
		b, s := signedInBrowser(t)
		regrant := func() { execLater(e.db, `GRANT SELECT ON auth.session TO auro_registry`) }
		t.Cleanup(regrant)
		mustExec(t, e.db, `REVOKE SELECT ON auth.session FROM auro_registry`)

		resp := b.get(t, "/api/me")
		regrant()

		wantProblem(t, resp, http.StatusServiceUnavailable)
		if c := resp.cookie(r.sessionCookieName()); c != nil {
			t.Errorf("the 503 set the session cookie: %s", c.Raw)
		}
		if !sessionExists(t, e.db, s.cookie) {
			t.Error("the session row is gone")
		}
		if me := b.get(t, "/api/me"); me.status != http.StatusOK {
			t.Errorf("once the database answers again, the same cookie gets %d from /api/me, want 200", me.status)
		}
	})
}
