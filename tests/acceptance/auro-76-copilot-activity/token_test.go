//go:build acceptance

package copilotactivity

import (
	"crypto/sha256"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// namesConnect finds the connect principal's key as a word of its own, so that
// "connection" and AURO_CONNECT_TOKEN_SHA256 don't count.
var namesConnect = regexp.MustCompile(`\bconnect\b`)

// Requirement: Only Connect's token reaches Connect's operations.
func TestOnlyConnectsTokenReachesConnectsOperations(t *testing.T) {
	e := newEnv(t, nil)
	s := e.serve(t)
	create := runCreate(kindExport, tenant)

	t.Run("no token", func(t *testing.T) {
		resp := s.r.do(t, http.MethodPost, runsPath, nil, create)
		wantProblem(t, resp, http.StatusUnauthorized, "no-session")
	})

	t.Run("a wrong token", func(t *testing.T) {
		resp := s.r.do(t, http.MethodPost, runsPath, bearer(randomString(32)), create)
		wantProblem(t, resp, http.StatusUnauthorized, "no-session")
	})

	t.Run("Connect's token elsewhere", func(t *testing.T) {
		resp := s.r.do(t, http.MethodGet, "/api/v1/me", bearer(e.token), nil)
		wantProblem(t, resp, http.StatusUnauthorized, "no-session")
	})

	t.Run("a console session on a Connect operation", func(t *testing.T) {
		cookie := e.adminSession(t)
		session := http.Header{"Cookie": {"auro_session=" + cookie}}
		if me := s.r.do(t, http.MethodGet, "/api/v1/me", session, nil); me.status != http.StatusOK {
			t.Fatalf("the session the test made isn't valid: /api/v1/me answered %d:\n%s", me.status, me.body)
		}
		// A write from the console's own page, so the cross-origin check passes.
		post := http.Header{
			"Cookie":         {"auro_session=" + cookie},
			"Sec-Fetch-Site": {"same-origin"},
			"Origin":         {s.r.base},
		}
		resp := s.r.do(t, http.MethodPost, runsPath, post, create)
		wantProblem(t, resp, http.StatusForbidden, "no-role")
	})

	t.Run("no hash configured", func(t *testing.T) {
		vars := e.vars(t)
		delete(vars, tokenHashEnv)
		r := launch(t, vars)
		r.waitHealthy(t)
		for _, token := range []string{e.token, randomString(32)} {
			resp := r.do(t, http.MethodPost, runsPath, bearer(token), create)
			wantProblem(t, resp, http.StatusUnauthorized, "")
		}
		if resp := r.do(t, http.MethodGet, "/healthz", nil, nil); resp.status != http.StatusOK {
			t.Errorf("/healthz answered %d, want 200", resp.status)
		}
	})

	t.Run("a malformed hash", func(t *testing.T) {
		hash := sha256Hex(randomString(32))
		for _, c := range []struct{ name, value string }{
			{"63 hex characters", hash[:63]},
			{"65 hex characters", hash + "a"},
			{"a character that isn't hex", hash[:63] + "g"},
			{"the token rather than its hash", randomString(32)},
		} {
			t.Run(c.name, func(t *testing.T) {
				vars := e.vars(t)
				vars[tokenHashEnv] = c.value
				code, out := runToExit(t, vars)
				if code == 0 {
					t.Errorf("the registry exited 0, want non-zero:\n%s", out)
				}
				if !strings.Contains(out, tokenHashEnv) {
					t.Errorf("the output doesn't name %s:\n%s", tokenHashEnv, out)
				}
				if strings.Contains(out, c.value) {
					t.Errorf("the output contains the value of %s", tokenHashEnv)
				}
			})
		}
	})

	t.Run("the principal is created at start-up", func(t *testing.T) {
		fresh := newEnv(t, nil)
		if n := countRows(t, fresh.db, `SELECT count(*) FROM registry.principal WHERE key = 'connect'`); n != 0 {
			t.Fatalf("the seeded database already holds %d principals with key connect, so this proves nothing", n)
		}
		fs := fresh.serve(t)
		rows := allStrings(t, fresh.db, `
			SELECT type::text || ' ' || status FROM registry.principal WHERE key = 'connect'`)
		if !slices.Equal(rows, []string{"app active"}) {
			t.Errorf("the principals with key connect are %q, want one active app", rows)
		}
		if resp := fs.tryOpen(t, kindExport, tenant); resp.status == http.StatusUnauthorized {
			t.Errorf("a Connect operation with the matching token answered 401:\n%s", resp.body)
		}
	})

	t.Run("a retired Connect principal", func(t *testing.T) {
		fresh := newEnv(t, nil)
		id := newUUID()
		mustExec(t, fresh.db, `
			INSERT INTO registry.principal
			  (id, type, key, display_name, source, status, created_at, updated_at, retired_at)
			VALUES ($1, 'app', 'connect', 'Auro Connect', 'seeded', 'retired', now(), now(), now())`, id)
		code, out := runToExit(t, fresh.vars(t))
		if code == 0 {
			t.Errorf("the registry exited 0, want non-zero:\n%s", out)
		}
		if !namesConnect.MatchString(out) {
			t.Errorf("the output doesn't name the connect principal:\n%s", out)
		}
		if got := queryString(t, fresh.db, `SELECT status FROM registry.principal WHERE id = $1`, id); got != "retired" {
			t.Errorf("the connect principal's status is %q, want it still retired", got)
		}
	})

	t.Run("the token is never logged", func(t *testing.T) {
		fresh := e.serve(t)
		const account = "northwind-tenant-logs"
		wrong := randomString(32)

		labels := fresh.open(t, kindLabels, account)
		wantStatus(t, fresh.putLabels(t, labels.ID, []label{{ExternalID: labelPI, Name: "Personal Information"}}), http.StatusOK)
		wantStatus(t, fresh.succeed(t, labels.ID, "", 1), http.StatusOK)

		export := fresh.open(t, kindExport, account)
		read := prompt("nw-thread-logs", "nw-msg-logs", newPerson("logs"), at(0), atCheck("a1b2", labelPI))
		wantStatus(t, fresh.putInteractions(t, export.ID, batchOf(read)), http.StatusOK)
		wantStatus(t, fresh.fail(t, export.ID, "microsoft_throttled"), http.StatusOK)

		wantProblem(t, fresh.r.do(t, http.MethodPost, runsPath, bearer(wrong), runCreate(kindExport, account)),
			http.StatusUnauthorized, "no-session")

		// Seven requests, each with its api.request line (api-conventions).
		eventually(func() bool { return len(fresh.r.events("api.request")) >= 7 })
		out := fresh.r.output()
		if strings.Contains(out, e.token) {
			t.Error("the registry's output contains Connect's token")
		}
		if strings.Contains(out, wrong) {
			t.Error("the registry's output contains the wrong token a caller sent")
		}
	})
}

// adminSession is a console session for maya.chen with the admin role, made as
// sign-in makes one (console-login): an auth.session row whose id is the sha256
// of the cookie's value, under her seeded identity. It returns the cookie.
func (e *env) adminSession(t *testing.T) string {
	t.Helper()
	cookie := randomString(32)
	id := sha256.Sum256([]byte(cookie))
	tag, err := e.db.Pool.Exec(t.Context(), `
		INSERT INTO auth.session (id, principal_id, identity_id, roles, created_at, expires_at, last_seen_at, data)
		SELECT $1, p.id, i.id, '{admin}', now(), now() + interval '8 hours', now(), '{}'
		FROM registry.principal p
		JOIN registry.principal_identity i ON i.principal_id = p.id
		WHERE p.key = 'maya.chen' AND i.issuer = $2 AND i.kind = 'oidc'`, id[:], e.issuerURL)
	if err != nil {
		t.Fatalf("make maya.chen's session: %v", err)
	}
	if tag.RowsAffected() != 1 {
		t.Fatalf("made %d sessions for maya.chen under %s, want 1", tag.RowsAffected(), e.issuerURL)
	}
	return cookie
}
