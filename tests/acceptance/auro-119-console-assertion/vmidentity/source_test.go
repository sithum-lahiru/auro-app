//go:build acceptance

package vmidentity

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Type-B-Digital/auro/internal/azurevm"
)

// metadataPath is where the metadata service answers for tokens on every Azure VM.
const metadataPath = "/metadata/identity/oauth2/token"

// clientID is the console identity's client ID, as the spec's scenario gives it.
// It is fictional.
const clientID = "00000000-0000-4000-8000-0000000000c1"

// Requirement: The VM's identity gives the assertion.
func TestTheVMsIdentityGivesTheAssertion(t *testing.T) {
	t.Run("the metadata request", func(t *testing.T) {
		// azurevm.New asks here, and the binary has no other address.
		if want := "http://169.254.169.254" + metadataPath; azurevm.Endpoint != want {
			t.Errorf("azurevm.Endpoint is %q, want %q", azurevm.Endpoint, want)
		}

		token := "northwind-identity-token-" + randomHex(16)
		md := newFakeMetadata(t, func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(w, http.StatusOK, imdsToken(token))
		})
		got, err := azurevm.NewAt(md.url+metadataPath, clientID).Assertion(t.Context())
		if err != nil {
			t.Fatalf("the source failed: %v", err)
		}
		if got != token {
			t.Errorf("the source returned %q, want the answer's access_token %q", got, token)
		}

		requests := md.requests()
		if len(requests) != 1 {
			t.Fatalf("the metadata service received %d requests, want 1", len(requests))
		}
		req := requests[0]
		if req.method != http.MethodGet {
			t.Errorf("the request is a %s, want GET", req.method)
		}
		if req.path != metadataPath {
			t.Errorf("the request is to %s, want %s", req.path, metadataPath)
		}
		if values := req.header.Values("Metadata"); len(values) != 1 || values[0] != "true" {
			t.Errorf("the request's Metadata header is %q, want true", values)
		}
		want := url.Values{
			"api-version": {"2018-02-01"},
			"resource":    {"api://AzureADTokenExchange"},
			"client_id":   {clientID},
		}
		sameValues := func(a, b []string) bool { return slices.Equal(a, b) }
		if !maps.EqualFunc(req.query, want, sameValues) {
			t.Errorf("the request's query is %v, want exactly %v", req.query, want)
		}
	})

	t.Run("no proxy", func(t *testing.T) {
		// TEST-NET-1: not loopback, so Go would proxy it, and nothing answers there.
		const silent = "http://192.0.2.1" + metadataPath
		const deadline = 2 * time.Second
		before := len(proxy.requests())
		ctx, cancel := context.WithTimeout(t.Context(), deadline)
		defer cancel()

		start := time.Now()
		token, err := azurevm.NewAt(silent, clientID).Assertion(ctx)
		elapsed := time.Since(start)

		if seen := proxy.requests()[before:]; len(seen) != 0 {
			t.Errorf("the proxy received %q; the source must ignore every proxy variable", seen)
		}
		if err == nil {
			t.Fatalf("the source returned %q and no error, from an address that answers nothing", token)
		}
		var status interface{ HTTPStatus() int }
		if errors.As(err, &status) {
			t.Errorf("the source returned status %d, want a connection error: %v", status.HTTPStatus(), err)
		}
		if elapsed > deadline+time.Second {
			t.Errorf("the source returned after %s, want within its context's deadline of %s", elapsed.Round(time.Millisecond), deadline)
		}
	})

	t.Run("a refusal from the metadata service", func(t *testing.T) {
		// Each body holds two random markers, so the test can see whether any of it
		// reached the error.
		for _, c := range []struct {
			name   string
			status int
			body   string
		}{
			{"400", http.StatusBadRequest, `{"error":"%s","error_description":"%s"}`},
			{"404", http.StatusNotFound, `{"error":"%s","error_description":"Identity not found %s"}`},
			{"500", http.StatusInternalServerError, `%s: the metadata service failed: %s`},
			{"200 with no access_token", http.StatusOK, `{"token_type":"Bearer","northwind_trace":"%s","northwind_note":"%s"}`},
		} {
			t.Run(c.name, func(t *testing.T) {
				first := "northwind-" + randomHex(8)
				second := "northwind-" + randomHex(8)
				body := fmt.Sprintf(c.body, first, second)
				md := newFakeMetadata(t, func(w http.ResponseWriter, _ *http.Request) {
					if strings.HasPrefix(body, "{") {
						w.Header().Set("Content-Type", "application/json")
					}
					w.WriteHeader(c.status)
					_, _ = w.Write([]byte(body))
				})

				token, err := azurevm.NewAt(md.url+metadataPath, clientID).Assertion(t.Context())
				if err == nil {
					t.Fatalf("the source returned %q and no error", token)
				}
				msg := err.Error()
				if !regexp.MustCompile(`\b` + strconv.Itoa(c.status) + `\b`).MatchString(msg) {
					t.Errorf("the error does not name the status %d: %s", c.status, msg)
				}
				for _, part := range []string{first, second, `{"`} {
					if strings.Contains(msg, part) {
						t.Errorf("the error holds %q, from the response body: %s", part, msg)
					}
				}
				// design.md: a status error has HTTPStatus(), so identity.Logged logs it.
				if c.status != http.StatusOK {
					var status interface{ HTTPStatus() int }
					if !errors.As(err, &status) || status.HTTPStatus() != c.status {
						t.Errorf("the error has no HTTPStatus() of %d, for identity.Logged: %v", c.status, err)
					}
				}
			})
		}
	})
}

// metadataRequest is one request the fake metadata service received.
type metadataRequest struct {
	method string
	path   string
	header http.Header
	query  url.Values
}

// fakeMetadata is a metadata service on this machine that records every request
// and answers each with the handler a test gives it.
type fakeMetadata struct {
	url string

	mu   sync.Mutex
	seen []metadataRequest
}

func newFakeMetadata(t *testing.T, answer http.HandlerFunc) *fakeMetadata {
	t.Helper()
	f := &fakeMetadata{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.seen = append(f.seen, metadataRequest{method: r.Method, path: r.URL.Path, header: r.Header.Clone(), query: r.URL.Query()})
		f.mu.Unlock()
		answer(w, r)
	}))
	t.Cleanup(srv.Close)
	f.url = srv.URL
	return f
}

func (f *fakeMetadata) requests() []metadataRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.seen)
}

// imdsToken is the metadata service's answer with a token, in its own shape, with
// every field a string.
func imdsToken(token string) map[string]string {
	now := time.Now()
	expiresOn := now.Add(24 * time.Hour).Unix()
	notBefore := now.Add(-5 * time.Minute).Unix()
	answer := map[string]string{"access_token": token, "client_id": clientID}
	answer["expires_in"] = "86399"
	answer["ext_expires_in"] = "86399"
	answer["expires_on"] = strconv.FormatInt(expiresOn, 10)
	answer["not_before"] = strconv.FormatInt(notBefore, 10)
	answer["resource"] = "api://AzureADTokenExchange"
	answer["token_type"] = "Bearer"
	return answer
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// randomHex is n random bytes as lower-case hex.
func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b) // crypto/rand never returns an error
	return hex.EncodeToString(b)
}
