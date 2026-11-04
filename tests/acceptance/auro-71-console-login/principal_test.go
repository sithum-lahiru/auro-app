//go:build acceptance

package consolelogin

import (
	"fmt"
	"net/http"
	"sync"
	"testing"
)

// Requirement: Sign-in resolves one principal.
func TestSignInResolvesOnePrincipal(t *testing.T) {
	e := newEnv(t)
	r := e.start(t, setup{})
	issuer := r.issuer.url

	t.Run("a first sign-in", func(t *testing.T) {
		subject := newSubject()
		s := r.browser().signIn(t, "", person(subject, map[string]any{"name": "Robin Hale"}))

		var principalID, kind, pSource, status, identityID, iKind, iSource string
		var keyIsNull, firstSeen bool
		err := e.db.Pool.QueryRow(t.Context(), `
			SELECT p.id::text, p.type::text, p.source::text, p.status, p.key IS NULL, p.first_seen_at IS NOT NULL,
			       i.id::text, i.kind, i.source::text
			FROM registry.principal_identity i
			JOIN registry.principal p ON p.id = i.principal_id
			WHERE i.issuer = $1 AND i.subject = $2`, issuer, subject).
			Scan(&principalID, &kind, &pSource, &status, &keyIsNull, &firstSeen, &identityID, &iKind, &iSource)
		if err != nil {
			t.Fatalf("no principal and identity for the subject: %v", err)
		}
		for what, got := range map[string][2]string{
			"principal type":   {kind, "person"},
			"principal source": {pSource, "observed"},
			"principal status": {status, "active"},
			"identity kind":    {iKind, "oidc"},
			"identity source":  {iSource, "observed"},
		} {
			if got[0] != got[1] {
				t.Errorf("%s is %q, want %q", what, got[0], got[1])
			}
		}
		if !keyIsNull {
			t.Error("the principal has a key, want null")
		}
		if !firstSeen {
			t.Error("the principal's first_seen_at is not set")
		}
		session := readSession(t, e.db, s.cookie)
		if session.principalID != principalID || session.identityID != identityID {
			t.Errorf("the session points at principal %s and identity %s, want %s and %s",
				session.principalID, session.identityID, principalID, identityID)
		}
	})

	t.Run("a seeded person", func(t *testing.T) {
		principalID, identityID, subject := seededPerson(t, e.db, issuer, "maya.chen")
		before := countRows(t, e.db, `SELECT count(*) FROM registry.principal`)

		s := r.browser().signIn(t, "", person(subject, map[string]any{"name": "M. Chen", "roles": []string{"admin"}}))

		if after := countRows(t, e.db, `SELECT count(*) FROM registry.principal`); after != before {
			t.Errorf("registry.principal went from %d rows to %d, want no new principal", before, after)
		}
		session := readSession(t, e.db, s.cookie)
		if session.principalID != principalID || session.identityID != identityID {
			t.Errorf("the session points at principal %s and identity %s, want the seeded %s and %s",
				session.principalID, session.identityID, principalID, identityID)
		}
		if name, _ := displayName(t, e.db, issuer, subject); name != "Maya Chen" {
			t.Errorf("display_name is %q, want it to stay Maya Chen", name)
		}
	})

	t.Run("an observed name changes", func(t *testing.T) {
		subject := newSubject()
		r.browser().signIn(t, "", person(subject, map[string]any{"name": "Sam Okafor"}))
		r.browser().signIn(t, "", person(subject, map[string]any{"name": "Samuel Okafor"}))
		if name, ok := displayName(t, e.db, issuer, subject); !ok || name != "Samuel Okafor" {
			t.Errorf("display_name is %q (set: %v), want Samuel Okafor", name, ok)
		}
	})

	t.Run("an observed name goes missing", func(t *testing.T) {
		subject := newSubject()
		r.browser().signIn(t, "", person(subject, map[string]any{"name": "Alex Rivera"}))
		r.browser().signIn(t, "", person(subject, nil))
		if name, ok := displayName(t, e.db, issuer, subject); !ok || name != "Alex Rivera" {
			t.Errorf("display_name is %q (set: %v), want it to stay Alex Rivera", name, ok)
		}
	})

	t.Run("two tabs racing", func(t *testing.T) {
		// The identity is unique on issuer and subject, so a lost race shows as a
		// second principal with no identity. Each round's name finds it.
		for round := range 5 {
			subject := newSubject()
			name := fmt.Sprintf("Northwind Racer %d %s", round, randomString(6))
			b := r.browser()
			tabs := []login{b.startLogin(t, ""), b.startLogin(t, "")}
			paths := make([]string, len(tabs))
			for i, tab := range tabs {
				paths[i] = callbackPath(tab.state, r.issuer.authorize(t, tab.authURL, person(subject, map[string]any{"name": name})))
			}

			results := make([]response, len(tabs))
			errs := make([]error, len(tabs))
			var wg sync.WaitGroup
			start := make(chan struct{})
			for i := range tabs {
				wg.Add(1)
				go func() {
					defer wg.Done()
					<-start
					results[i], errs[i] = b.send(http.MethodGet, paths[i], nil)
				}()
			}
			close(start)
			wg.Wait()

			for i := range tabs {
				if errs[i] != nil {
					t.Fatalf("round %d, tab %d: %v", round, i, errs[i])
				}
				if results[i].status != http.StatusFound || !results[i].sets(r.sessionCookieName()) {
					t.Errorf("round %d, tab %d: the callback answered %d, want 302 with a session:\n%s",
						round, i, results[i].status, results[i].body)
				}
			}
			if n := identityCount(t, e.db, issuer, subject); n != 1 {
				t.Errorf("round %d: %d identities for the subject, want 1", round, n)
			}
			if n := countRows(t, e.db, `SELECT count(*) FROM registry.principal WHERE display_name = $1`, name); n != 1 {
				t.Errorf("round %d: %d principals for the subject, want 1", round, n)
			}
		}
	})

	t.Run("the same email, a different subject", func(t *testing.T) {
		email := "dana.lee." + randomString(6) + "@northwind.test"
		first, second := newSubject(), newSubject()
		r.browser().signIn(t, "", person(first, map[string]any{"name": "Dana Lee", "email": email}))
		r.browser().signIn(t, "", person(second, map[string]any{"name": "Dana Lee", "email": email}))

		firstID, secondID := principalOf(t, e.db, issuer, first), principalOf(t, e.db, issuer, second)
		if firstID == secondID {
			t.Fatalf("both subjects resolved to principal %s, want two principals", firstID)
		}
		for _, id := range []string{firstID, secondID} {
			if n := countRows(t, e.db, `SELECT count(*) FROM registry.principal_identity WHERE principal_id = $1`, id); n != 1 {
				t.Errorf("principal %s has %d identities, want 1: the two are linked", id, n)
			}
		}
	})

	t.Run("a retired principal", func(t *testing.T) {
		subject := newSubject()
		r.browser().signIn(t, "", person(subject, nil))
		retire(t, e.db, principalOf(t, e.db, issuer, subject))
		before := sessionCount(t, e.db)

		_, _, cb := r.browser().attempt(t, person(subject, nil))
		if cb.status != http.StatusBadRequest {
			t.Errorf("the callback answered %d, want 400", cb.status)
		}
		if after := sessionCount(t, e.db); after != before {
			t.Errorf("auth.session went from %d rows to %d, want no new row", before, after)
		}
	})

	t.Run("a failure partway", func(t *testing.T) {
		regrant := func() { execLater(e.db, `GRANT INSERT ON auth.session TO auro_registry`) }
		t.Cleanup(regrant)
		mustExec(t, e.db, `REVOKE INSERT ON auth.session FROM auro_registry`)

		subject := newSubject()
		name := "Casey Morgan " + randomString(6)
		_, _, cb := r.browser().attempt(t, person(subject, map[string]any{"name": name}))
		regrant()

		if cb.status != http.StatusBadRequest {
			t.Errorf("the callback answered %d with no INSERT on auth.session, want 400", cb.status)
		}
		if n := identityCount(t, e.db, issuer, subject); n != 0 {
			t.Errorf("%d identities remain for the subject, want none", n)
		}
		if n := countRows(t, e.db, `SELECT count(*) FROM registry.principal WHERE display_name = $1`, name); n != 0 {
			t.Errorf("%d principals remain for the subject, want none", n)
		}
	})
}
