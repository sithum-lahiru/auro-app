//go:build acceptance

package consolelogin

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// Requirement: Logs carry no secrets. Each scenario runs its own registry, so its
// output holds only what the scenario did.
func TestLogsCarryNoSecrets(t *testing.T) {
	e := newEnv(t)

	t.Run("nothing secret in the output", func(t *testing.T) {
		r := e.start(t, setup{})
		iss := r.issuer
		secrets := map[string]string{"the client secret": iss.secret}
		keep := func(what, value string) {
			if value != "" {
				secrets[what] = value
			}
		}
		keepLogin := func(label string, l login) {
			keep(label+": state", l.state)
			keep(label+": nonce", l.nonce)
			keep(label+": verifier", l.payload.verifier)
			keep(label+": login cookie", l.setCookie.Value)
		}
		keepExchange := func(label, code string) {
			keep(label+": authorization code", code)
			for i, token := range iss.tokensFor(code) {
				keep(fmt.Sprintf("%s: token %d from the issuer", label, i+1), token)
			}
		}
		keepPerson := func(label, name, email, group string) {
			keep(label+": display name", name)
			keep(label+": email", email)
			keep(label+": group value", group)
		}

		// One successful sign-in, and its sign-out.
		subject := newSubject()
		const name, email, group = "Morgan Ashby", "morgan.ashby@northwind.test", "northwind-tenancy-leads"
		claims := map[string]any{"name": name, "email": email, "groups": []string{group}, "roles": []string{"approver"}}
		b := r.browser()
		s := b.signIn(t, "", person(subject, claims))
		keepLogin("signed in", s.login)
		keepExchange("signed in", s.code)
		keep("signed in: session cookie", s.cookie)
		keepPerson("signed in", name, email, group)
		wantStatus(t, b.post(t, "/auth/logout"), http.StatusSeeOther)

		// bad_state: no login cookie matches the state.
		{
			b := r.browser()
			l := b.startLogin(t, "")
			code := iss.authorize(t, l.authURL, person(newSubject(), nil))
			wantStatus(t, b.callback(t, randomState(), code), http.StatusBadRequest)
			keepLogin("bad state", l)
			keep("bad state: authorization code", code)
		}

		// issuer_error
		{
			b := r.browser()
			l := b.startLogin(t, "")
			wantStatus(t, b.issuerError(t, l.state), http.StatusBadRequest)
			keepLogin("issuer error", l)
		}

		// exchange_failed: an altered verifier.
		{
			b := r.browser()
			l := b.startLogin(t, "")
			altered := randomState()
			b.setCookie(l.cookieName, l.tampered(t, "verifier", altered))
			code := iss.authorize(t, l.authURL, person(newSubject(), nil))
			wantStatus(t, b.callback(t, l.state, code), http.StatusBadRequest)
			keepLogin("altered verifier", l)
			keep("altered verifier: the verifier sent", altered)
			keep("altered verifier: authorization code", code)
		}

		// invalid_token: the wrong aud.
		{
			const name, email, group = "Jordan Ellis", "jordan.ellis@northwind.test", "northwind-repairs-leads"
			l, code, cb := r.browser().attempt(t, person(newSubject(), map[string]any{
				"aud": "northwind-other-client", "name": name, "email": email, "groups": []string{group},
			}))
			wantStatus(t, cb, http.StatusBadRequest)
			keepLogin("invalid token", l)
			keepExchange("invalid token", code)
			keepPerson("invalid token", name, email, group)
		}

		// retired: the first person, now retired, signs in again.
		{
			retire(t, e.db, principalOf(t, e.db, iss.url, subject))
			l, code, cb := r.browser().attempt(t, person(subject, claims))
			wantStatus(t, cb, http.StatusBadRequest)
			keepLogin("retired", l)
			keepExchange("retired", code)
		}

		// issuer_unreachable: the token endpoint stalls past the registry's 5 s deadline.
		{
			iss.stall(true)
			l, code, cb := r.browser().attempt(t, person(newSubject(), nil))
			iss.stall(false)
			wantStatus(t, cb, http.StatusBadRequest)
			keepLogin("issuer unreachable", l)
			keep("issuer unreachable: authorization code", code)
		}

		// database: the sign-in transaction fails.
		{
			regrant := func() { execLater(e.db, `GRANT INSERT ON auth.session TO auro_registry`) }
			t.Cleanup(regrant)
			mustExec(t, e.db, `REVOKE INSERT ON auth.session FROM auro_registry`)
			const name, email, group = "Riley Quinn", "riley.quinn@northwind.test", "northwind-lettings-leads"
			l, code, cb := r.browser().attempt(t, person(newSubject(), map[string]any{
				"name": name, "email": email, "groups": []string{group},
			}))
			regrant()
			wantStatus(t, cb, http.StatusBadRequest)
			keepLogin("database", l)
			keepExchange("database", code)
			keepPerson("database", name, email, group)
		}

		// Let the seven refusals reach the output before reading it.
		r.waitForEvents(t, "auth.refused", 7)
		out := r.output()
		for what, value := range secrets {
			if strings.Contains(out, value) {
				t.Errorf("the output holds %s", what)
			}
		}
	})

	t.Run("the events", func(t *testing.T) {
		r := e.start(t, setup{})
		subject := newSubject()
		b := r.browser()
		b.signIn(t, "", person(subject, nil))
		principal := principalOf(t, e.db, r.issuer.url, subject)

		other := r.browser()
		l := other.startLogin(t, "")
		code := r.issuer.authorize(t, l.authURL, person(newSubject(), nil))
		wantStatus(t, other.callback(t, randomState(), code), http.StatusBadRequest)

		wantStatus(t, b.post(t, "/auth/logout"), http.StatusSeeOther)

		for _, want := range []struct{ msg, key, value string }{
			{"auth.signed_in", "principal_id", principal},
			{"auth.refused", "reason", "bad_state"},
			{"auth.signed_out", "", ""},
		} {
			lines := r.waitForEvents(t, want.msg, 1)
			if len(lines) != 1 {
				t.Errorf("%d lines whose msg is %s, want 1:\n%s", len(lines), want.msg, r.tail())
				continue
			}
			if want.key == "" {
				continue
			}
			if got, _ := lines[0][want.key].(string); !strings.EqualFold(got, want.value) {
				t.Errorf("the %s line's %s is %v, want %s", want.msg, want.key, lines[0][want.key], want.value)
			}
		}
	})

	t.Run("the other reasons", func(t *testing.T) {
		r := e.start(t, setup{})
		retiree := newSubject()
		r.browser().signIn(t, "", person(retiree, nil))
		retire(t, e.db, principalOf(t, e.db, r.issuer.url, retiree))

		for i, step := range []struct {
			what, reason string
			run          func(t *testing.T) response
		}{
			{"an issuer error=", "issuer_error", func(t *testing.T) response {
				b := r.browser()
				return b.issuerError(t, b.startLogin(t, "").state)
			}},
			{"an altered verifier", "exchange_failed", func(t *testing.T) response {
				b := r.browser()
				l := b.startLogin(t, "")
				b.setCookie(l.cookieName, l.tampered(t, "verifier", randomState()))
				return b.callback(t, l.state, r.issuer.authorize(t, l.authURL, person(newSubject(), nil)))
			}},
			{"a token with the wrong aud", "invalid_token", func(t *testing.T) response {
				_, _, cb := r.browser().attempt(t, person(newSubject(), map[string]any{"aud": "northwind-other-client"}))
				return cb
			}},
			{"a retired principal", "retired", func(t *testing.T) response {
				_, _, cb := r.browser().attempt(t, person(retiree, nil))
				return cb
			}},
		} {
			wantStatus(t, step.run(t), http.StatusBadRequest)
			lines := r.waitForEvents(t, "auth.refused", i+1)
			if len(lines) != i+1 {
				t.Fatalf("after %s, %d auth.refused lines, want %d:\n%s", step.what, len(lines), i+1, r.tail())
			}
			if got := lines[i]["reason"]; got != step.reason {
				t.Errorf("%s was logged with reason %v, want %s", step.what, got, step.reason)
			}
		}
	})
}
