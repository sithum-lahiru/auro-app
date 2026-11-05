//go:build acceptance

package apiconventions

import (
	"net/http"
	"strings"
	"testing"
)

// Requirement: Every API response carries the same headers.
func TestEveryAPIResponseCarriesTheSameHeaders(t *testing.T) {
	t.Run("the headers", func(t *testing.T) {
		for _, c := range []struct {
			request string
			send    func(*testing.T, *env) response
		}{
			{"no session", noSession},
			{"no role", noRole},
			{"an unknown path", unknownPath},
			{"a wrong method", wrongMethod},
			{"a cross-site write", func(t *testing.T, e *env) response {
				return crossSiteWrite(t, e, e.admin(t))
			}},
			{"the database fails", func(t *testing.T, e *env) response {
				return databaseFails(t, e, e.admin(t))
			}},
			{"signed in", signedInMe},
		} {
			t.Run(c.request, func(t *testing.T) {
				wantAPIHeaders(t, c.send(t, newEnv(t)))
			})
		}
	})

	t.Run("one ID per request", func(t *testing.T) {
		e := newEnv(t)
		s := e.admin(t)
		for _, c := range []struct {
			request string
			send    func() response
		}{
			{"signed in", func() response { return e.get(t, "/api/v1/me", &s) }},
			{"no session", func() response { return e.get(t, "/api/v1/me", nil) }},
		} {
			first := c.send().header.Get("X-Request-Id")
			second := c.send().header.Get("X-Request-Id")
			if strings.TrimSpace(first) == "" || strings.TrimSpace(second) == "" {
				t.Errorf("%s: X-Request-Id is %q, then %q, want an ID each time", c.request, first, second)
				continue
			}
			if first == second {
				t.Errorf("%s: both requests got X-Request-Id %q, want two different IDs", c.request, first)
			}
		}
	})

	t.Run("a client's ID is not echoed", func(t *testing.T) {
		const supplied = "northwind-supplied-id"
		e := newEnv(t)
		s := e.admin(t)
		for _, c := range []struct {
			request string
			s       *session
		}{
			{"signed in", &s},
			{"no session", nil},
		} {
			resp := e.do(t, http.MethodGet, "/api/v1/me", c.s, http.Header{"X-Request-Id": {supplied}})
			got := resp.header.Values("X-Request-Id")
			if len(got) != 1 || strings.TrimSpace(got[0]) == "" {
				t.Errorf("%s: X-Request-Id is %q, want one ID of Auro's own", c.request, got)
				continue
			}
			if got[0] == supplied {
				t.Errorf("%s: the response echoes the client's X-Request-Id %q", c.request, supplied)
			}
		}
		if strings.Contains(e.log.String(), supplied) {
			t.Errorf("the log holds the client's X-Request-Id %q:\n%s", supplied, e.log.String())
		}
	})
}
