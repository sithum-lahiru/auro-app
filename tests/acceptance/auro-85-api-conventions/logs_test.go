//go:build acceptance

package apiconventions

import (
	"net/http"
	"strings"
	"testing"
)

// Requirement: Each API request logs one line. Each scenario reads only what its
// own request logged.
func TestEachAPIRequestLogsOneLine(t *testing.T) {
	t.Run("the line", func(t *testing.T) {
		const value = "northwind-housing"
		e := newEnv(t)
		s := e.admin(t)
		mark := e.log.mark()
		resp := e.get(t, "/api/v1/anything?tenant="+value, &s)
		wantStatus(t, resp, http.StatusNotFound)

		lines := e.log.events(mark, "api.request")
		if len(lines) != 1 {
			t.Fatalf("%d lines whose msg is api.request, want exactly 1:\n%s", len(lines), e.log.String())
		}
		line := lines[0]
		if id := resp.header.Get("X-Request-Id"); id == "" || line["request_id"] != id {
			t.Errorf("the line's request_id is %v, want the response's X-Request-Id %q", line["request_id"], id)
		}
		if line["method"] != "GET" {
			t.Errorf("the line's method is %v, want GET", line["method"])
		}
		if line["path"] != "/api/v1/anything" {
			t.Errorf("the line's path is %v, want /api/v1/anything", line["path"])
		}
		if line["status"] != float64(http.StatusNotFound) {
			t.Errorf("the line's status is %v, want 404", line["status"])
		}
		if _, ok := line["duration_ms"].(float64); !ok {
			t.Errorf("the line's duration_ms is %v, want a number", line["duration_ms"])
		}
		if got, _ := line["principal_id"].(string); !strings.EqualFold(got, s.principalID) {
			t.Errorf("the line's principal_id is %v, want the session's %s", line["principal_id"], s.principalID)
		}
		if strings.Contains(e.log.String(), value) {
			t.Errorf("the log holds the query's value %s:\n%s", value, e.log.String())
		}
	})

	t.Run("no session", func(t *testing.T) {
		e := newEnv(t)
		mark := e.log.mark()
		wantStatus(t, e.get(t, "/api/v1/me", nil), http.StatusUnauthorized)

		lines := e.log.events(mark, "api.request")
		if len(lines) != 1 {
			t.Fatalf("%d lines whose msg is api.request, want exactly 1:\n%s", len(lines), e.log.String())
		}
		if lines[0]["status"] != float64(http.StatusUnauthorized) {
			t.Errorf("the line's status is %v, want 401", lines[0]["status"])
		}
		if got, ok := lines[0]["principal_id"]; ok {
			t.Errorf("the line has principal_id %v, want none", got)
		}
	})
}
