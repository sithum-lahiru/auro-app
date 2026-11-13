//go:build acceptance

package exchange

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/Type-B-Digital/auro/internal/identity"
)

// Requirement: A deployed console signs in with an assertion, not a secret.
func TestADeployedConsoleSignsInWithAnAssertionNotASecret(t *testing.T) {
	e := newEnv(t)

	t.Run("the token request", func(t *testing.T) {
		const assertion = "northwind-assertion-0001"
		r := e.newRegistry(t, answering(assertion), false)
		mark := e.issuer.tokenRequestCount()
		l, code, cb := r.browser().attempt(t)

		requests := e.issuer.tokenRequestsSince(mark)
		if len(requests) != 1 {
			t.Fatalf("%d token requests reached the issuer, want 1\nlog:\n%s", len(requests), r.log.String())
		}
		form := requests[0].form
		for name, want := range map[string]string{
			"client_id":             consoleClientID,
			"code":                  code,
			"client_assertion_type": jwtBearer,
			"client_assertion":      assertion,
		} {
			if got := form[name]; len(got) != 1 || got[0] != want {
				t.Errorf("the body's %s is %q, want %q", name, got, want)
			}
		}
		challenge := l.authURL.Query().Get("code_challenge")
		if got := form["code_verifier"]; len(got) != 1 || s256(got[0]) != challenge {
			t.Errorf("the body's code_verifier is %q, want the verifier behind the sign-in's code_challenge", got)
		}
		if got, ok := form["client_secret"]; ok {
			t.Errorf("the body holds client_secret %q, want none", got)
		}
		if got := requests[0].authorization; got != "" {
			t.Errorf("the request carries Authorization %q, want none: the client authenticates in the body alone", got)
		}

		// The requirement is that the console signs in this way.
		if cb.status != http.StatusFound || !cb.sets(sessionCookie) {
			t.Errorf("the callback answered %d and set %q, want 302 and a session cookie:\n%s\nlog:\n%s",
				cb.status, cb.header.Values("Set-Cookie"), cb.body, r.log.String())
		}
	})

	t.Run("a fresh assertion each time", func(t *testing.T) {
		src := numbered("northwind-assertion")
		r := e.newRegistry(t, src, false)
		if n := src.count(); n != 0 {
			t.Errorf("the source was asked %d times while the registry was built, want none", n)
		}
		mark := e.issuer.tokenRequestCount()

		for i := 1; i <= 2; i++ {
			b := r.browser()
			l := b.startLogin(t)
			if n := src.count(); n != i-1 {
				t.Errorf("sign-in %d: after /auth/login the source had been asked %d times, want %d", i, n, i-1)
			}
			cb := b.callback(t, l.state, e.issuer.authorize(t, l.authURL, newSubject()))
			if cb.status != http.StatusFound || !cb.sets(sessionCookie) {
				t.Fatalf("sign-in %d: the callback answered %d, want 302 and a session cookie:\n%s\nlog:\n%s",
					i, cb.status, cb.body, r.log.String())
			}
			if n := src.count(); n != i {
				t.Errorf("sign-in %d: after the callback the source had been asked %d times, want %d", i, n, i)
			}
		}

		requests := e.issuer.tokenRequestsSince(mark)
		if len(requests) != 2 {
			t.Fatalf("%d token requests reached the issuer, want 2", len(requests))
		}
		for i, req := range requests {
			want := fmt.Sprintf("northwind-assertion-%04d", i+1)
			if got := req.form.Get("client_assertion"); got != want {
				t.Errorf("token request %d sent client_assertion %q, want %q, the source's answer for that exchange", i+1, got, want)
			}
		}
	})

	t.Run("the source fails", func(t *testing.T) {
		for _, c := range []struct {
			name   string
			source *fakeSource
		}{
			{"an error", failing("", errors.New("northwind: the metadata service could not be reached"))},
			{"no answer within the issuer timeout", stalling()},
		} {
			t.Run(c.name, func(t *testing.T) {
				r := e.newRegistry(t, c.source, false)
				failure := r.failurePage(t)
				b := r.browser()
				l := b.startLogin(t)
				code := e.issuer.authorize(t, l.authURL, newSubject())
				sessions, tokens := sessionCount(t, e.db), e.issuer.tokenRequestCount()

				start := time.Now()
				cb := b.callback(t, l.state, code)
				elapsed := time.Since(start)

				if c.source.count() == 0 {
					t.Fatalf("the source was never asked, so it can't have failed:\n%s", r.log.String())
				}
				// design.md: the source is asked inside the issuer's 5-second timeout.
				if elapsed > 10*time.Second {
					t.Errorf("the callback answered after %s, want the issuer's 5-second timeout to end it", elapsed.Round(time.Second))
				}
				if cb.status != failure.status || !bytes.Equal(cb.body, failure.body) {
					t.Errorf("the callback answered %d with a page other than the failure page:\n%s", cb.status, cb.body)
				}
				if cb.sets(sessionCookie) {
					t.Error("the callback set a session cookie")
				}
				if after := sessionCount(t, e.db); after != sessions {
					t.Errorf("auth.session went from %d rows to %d", sessions, after)
				}
				if after := e.issuer.tokenRequestCount(); after != tokens {
					t.Errorf("%d token requests reached the issuer, want none", after-tokens)
				}
			})
		}
	})

	t.Run("the failure is logged without the token", func(t *testing.T) {
		// design.md's test strategy: a source that fails with an error carrying
		// HTTPStatus() 404, wrapped in identity.Logged with a handler that records
		// every line.
		t.Run("a status from the metadata service", func(t *testing.T) {
			log, logger := newLog()
			assertion := "northwind-assertion-" + randomString(12)
			body := "northwind-metadata-body-" + randomString(12)
			src := identity.Logged("azure_vm", failing(assertion, statusError{status: http.StatusNotFound, body: body}), logger)
			if _, err := src.Assertion(t.Context()); err == nil {
				t.Fatal("the wrapped source succeeded, want the source's failure")
			}
			wantStatus(t, wantOneFailure(t, log), http.StatusNotFound)
			wantNoneOf(t, log, map[string]string{"the assertion": assertion, "the response body": body})
		})

		t.Run("no status", func(t *testing.T) {
			log, logger := newLog()
			assertion := "northwind-assertion-" + randomString(12)
			src := identity.Logged("azure_vm", failing(assertion, errors.New("northwind: no route to the metadata service")), logger)
			if _, err := src.Assertion(t.Context()); err == nil {
				t.Fatal("the wrapped source succeeded, want the source's failure")
			}
			if status, ok := wantOneFailure(t, log)["status"]; ok {
				t.Errorf("identity.assertion_failed has status %v, but the error carries none", status)
			}
			wantNoneOf(t, log, map[string]string{"the assertion": assertion})
		})

		t.Run("a success", func(t *testing.T) {
			log, logger := newLog()
			assertion := "northwind-assertion-" + randomString(12)
			got, err := identity.Logged("azure_vm", answering(assertion), logger).Assertion(t.Context())
			if err != nil || got != assertion {
				t.Errorf("the wrapped source returned %q and %v, want the source's assertion and no error", got, err)
			}
			if lines := log.events("identity.assertion_failed"); len(lines) != 0 {
				t.Errorf("a success logged %d identity.assertion_failed lines, want none", len(lines))
			}
			wantNoneOf(t, log, map[string]string{"the assertion": assertion})
		})

		// The registry's whole log, through a sign-in that works and one whose
		// source fails, with the source wrapped as cmd/registry wraps it.
		t.Run("during a sign-in", func(t *testing.T) {
			first := "northwind-assertion-" + randomString(12)
			second := "northwind-assertion-" + randomString(12)
			body := "northwind-metadata-body-" + randomString(12)
			src := &fakeSource{answer: func(_ context.Context, n int) (string, error) {
				if n == 1 {
					return first, nil
				}
				return second, statusError{status: http.StatusNotFound, body: body}
			}}
			r := e.newRegistry(t, src, true)
			code := r.browser().signIn(t)
			_, _, cb := r.browser().attempt(t)
			if n := src.count(); n != 2 {
				t.Fatalf("the source was asked %d times over two sign-ins, want 2:\n%s", n, r.log.String())
			}
			if cb.sets(sessionCookie) {
				t.Fatal("the sign-in whose source failed set a session cookie")
			}

			wantStatus(t, wantOneFailure(t, r.log), http.StatusNotFound)
			secrets := map[string]string{
				"the first assertion":  first,
				"the second assertion": second,
				"the response body":    body,
			}
			tokens := e.issuer.tokensFor(code)
			if len(tokens) != 2 {
				t.Fatalf("the issuer gave %d tokens for the first sign-in, want an ID token and an access token", len(tokens))
			}
			secrets["the ID token"] = tokens[0]
			secrets["the access token"] = tokens[1]
			wantNoneOf(t, r.log, secrets)
		})
	})
}
