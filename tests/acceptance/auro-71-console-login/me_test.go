//go:build acceptance

package consolelogin

import (
	"encoding/json"
	"net/http"
	"reflect"
	"testing"
)

// Requirement: The API says who is signed in.
func TestTheAPISaysWhoIsSignedIn(t *testing.T) {
	e := newEnv(t)
	r := e.start(t, setup{})

	t.Run("signed in", func(t *testing.T) {
		_, _, subject := seededPerson(t, e.db, r.issuer.url, "maya.chen")
		b := r.browser()
		b.signIn(t, "", person(subject, map[string]any{"name": "Maya Chen", "roles": []string{"admin"}}))

		resp := b.get(t, "/api/me")
		wantStatus(t, resp, http.StatusOK)
		var got map[string]any
		if err := json.Unmarshal(resp.body, &got); err != nil {
			t.Fatalf("the body is not a JSON object: %v\n%s", err, resp.body)
		}
		want := map[string]any{"displayName": "Maya Chen", "roles": []any{"admin"}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("/api/me answered %s, want {\"displayName\": \"Maya Chen\", \"roles\": [\"admin\"]}", resp.body)
		}
		if !headerHas(resp.header, "Cache-Control", "no-store") {
			t.Errorf("Cache-Control is %q, want no-store", resp.header.Values("Cache-Control"))
		}
	})

	t.Run("no name known", func(t *testing.T) {
		subject := newSubject()
		b := r.browser()
		b.signIn(t, "", person(subject, nil))

		resp := b.get(t, "/api/me")
		wantStatus(t, resp, http.StatusOK)
		var got struct {
			DisplayName string `json:"displayName"`
		}
		if err := json.Unmarshal(resp.body, &got); err != nil {
			t.Fatalf("the body is not JSON: %v\n%s", err, resp.body)
		}
		if got.DisplayName != subject {
			t.Errorf("displayName is %q, want the subject %q", got.DisplayName, subject)
		}
		if name, ok := displayName(t, e.db, r.issuer.url, subject); ok {
			t.Errorf("registry.principal.display_name is %q, want null", name)
		}
	})
}
