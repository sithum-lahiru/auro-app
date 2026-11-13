package azurevm

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

const testClientID = "00000000-0000-4000-8000-0000000000c1"

func serve(t *testing.T, h http.HandlerFunc) string {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv.URL + "/metadata/identity/oauth2/token"
}

func TestAssertion(t *testing.T) {
	t.Run("a token", func(t *testing.T) {
		endpoint := serve(t, func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"access_token":"northwind-token","token_type":"Bearer"}`))
		})
		got, err := NewAt(endpoint, testClientID).Assertion(t.Context())
		if err != nil || got != "northwind-token" {
			t.Errorf("got %q and %v, want northwind-token", got, err)
		}
	})

	t.Run("no redirect is followed", func(t *testing.T) {
		var followed atomic.Bool
		elsewhere := serve(t, func(w http.ResponseWriter, _ *http.Request) {
			followed.Store(true)
			_, _ = w.Write([]byte(`{"access_token":"northwind-elsewhere"}`))
		})
		endpoint := serve(t, func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, elsewhere, http.StatusFound)
		})
		_, err := NewAt(endpoint, testClientID).Assertion(t.Context())
		var status StatusError
		if !errors.As(err, &status) || status.Status != http.StatusFound {
			t.Errorf("got %v, want a StatusError of 302", err)
		}
		if followed.Load() {
			t.Error("the redirect was followed")
		}
	})

	t.Run("a body past the limit", func(t *testing.T) {
		endpoint := serve(t, func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"access_token":"` + strings.Repeat("n", maxBody) + `"}`))
		})
		if got, err := NewAt(endpoint, testClientID).Assertion(t.Context()); err == nil {
			t.Errorf("got a %d-byte token, want an error", len(got))
		}
	})

	t.Run("a body that isn't a token", func(t *testing.T) {
		endpoint := serve(t, func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`northwind-not-json`))
		})
		_, err := NewAt(endpoint, testClientID).Assertion(t.Context())
		if err == nil || strings.Contains(err.Error(), "northwind") {
			t.Errorf("got %v, want an error that doesn't quote the body", err)
		}
	})

	t.Run("New asks the VM's metadata service", func(t *testing.T) {
		if i := New(testClientID); i.endpoint != Endpoint || i.clientID != testClientID {
			t.Errorf("New is %+v, want Endpoint and the client ID", i)
		}
	})
}
