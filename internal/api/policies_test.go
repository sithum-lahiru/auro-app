package api_test

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/api"
	"github.com/Type-B-Digital/auro/internal/db/dbtest"
	"github.com/Type-B-Digital/auro/internal/page"
	reg "github.com/Type-B-Digital/auro/internal/registry"
)

// The policies over HTTP (AURO-162): the JSON shape, paging, the 404 and the
// roles. What each field means is the registry reader's tests'.

func newPolicies(t *testing.T) (*fixture, *dbtest.DB) {
	t.Helper()
	d := dbtest.New(t)
	d.Seed(t)
	return newServingFixture(t, publicURL, nil, &api.Server{Registry: reg.NewReader(d.PoolAs(t, "auro_registry"))}), d
}

// wantProblemType checks resp is a Problem with status, and returns its type.
func wantProblemType(t *testing.T, resp *http.Response, status int) string {
	t.Helper()
	got, typ := problemType(t, resp)
	if got != status || typ == "" {
		t.Fatalf("answered %d with Problem type %q, want a Problem with %d", got, typ, status)
	}
	return typ
}

type policyPage struct {
	Items      []map[string]json.RawMessage `json:"items"`
	NextCursor *string                      `json:"nextCursor"`
}

func itemKeys(t *testing.T, p policyPage) []string {
	t.Helper()
	out := make([]string, len(p.Items))
	for i, item := range p.Items {
		if err := json.Unmarshal(item["key"], &out[i]); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

func TestPoliciesOverHTTP(t *testing.T) {
	f, d := newPolicies(t)
	auditor := f.browser()
	auditor.signIn(t, "auditor")
	seeded := []string{"approved-models", "northwind-access", "privacy-act-starter"}

	t.Run("the list's shape", func(t *testing.T) {
		var p policyPage
		decode(t, auditor.get("/api/v1/policies"), &p)
		if got := itemKeys(t, p); !slices.Equal(got, seeded) || p.NextCursor != nil {
			t.Fatalf("got %v and next %v, want %v and no nextCursor", got, p.NextCursor, seeded)
		}
		for _, item := range p.Items {
			if string(item["mapsTo"]) == "null" || item["mapsTo"] == nil {
				t.Errorf("%s has mapsTo %s, want an array", item["key"], item["mapsTo"])
			}
			// The seed points each policy at its apply (AURO-162, task 3.4).
			var apply struct {
				CommitSha string `json:"commitSha"`
			}
			if err := json.Unmarshal(item["lastApply"], &apply); err != nil || apply.CommitSha != "5eed000000000000000000000000000000000000" {
				t.Errorf("%s has lastApply %s, want the seeded apply's commit", item["key"], item["lastApply"])
			}
		}
	})

	t.Run("the apply that last wrote a policy", func(t *testing.T) {
		apply := uuid.New()
		at := time.Date(2026, 1, 12, 9, 30, 0, 0, time.UTC)
		if _, err := d.Pool.Exec(t.Context(), `INSERT INTO registry.apply (id, ref, commit_sha, repo, started_at, finished_at, status)
			VALUES ($1, 'refs/heads/main', '0a1b2c3d4e5f60718293a4b5c6d7e8f901234567', 'northwind/policy', $2, $2, 'applied')`,
			apply, at); err != nil {
			t.Fatal(err)
		}
		if _, err := d.Pool.Exec(t.Context(), `UPDATE registry.policy SET last_apply_id = $1 WHERE key = 'approved-models'`, apply); err != nil {
			t.Fatal(err)
		}
		var p struct {
			LastApply *struct {
				ID         uuid.UUID `json:"id"`
				Repo       string    `json:"repo"`
				Ref        string    `json:"ref"`
				CommitSha  string    `json:"commitSha"`
				FinishedAt time.Time `json:"finishedAt"`
			} `json:"lastApply"`
		}
		decode(t, auditor.get("/api/v1/policies/approved-models"), &p)
		a := p.LastApply
		if a == nil || a.ID != apply || a.Repo != "northwind/policy" || a.Ref != "refs/heads/main" ||
			a.CommitSha != "0a1b2c3d4e5f60718293a4b5c6d7e8f901234567" || !a.FinishedAt.Equal(at) {
			t.Errorf("approved-models' lastApply is %+v", a)
		}
	})

	t.Run("paging by key", func(t *testing.T) {
		var seen []string
		target := "/api/v1/policies?limit=1"
		for range 5 {
			var p policyPage
			decode(t, auditor.get(target), &p)
			seen = append(seen, itemKeys(t, p)...)
			if p.NextCursor == nil {
				break
			}
			target = "/api/v1/policies?limit=1&cursor=" + url.QueryEscape(*p.NextCursor)
		}
		if !slices.Equal(seen, seeded) {
			t.Errorf("the pages hold %v, want %v once each", seen, seeded)
		}
	})

	t.Run("a cursor from another list", func(t *testing.T) {
		// What GET /api/v1/decisions writes as its nextCursor.
		decisions := page.Cursor{At: time.Date(2026, 1, 12, 9, 30, 0, 0, time.UTC), ID: uuid.New()}.String()
		resp := auditor.get("/api/v1/policies?cursor=" + url.QueryEscape(decisions))
		if got := wantProblemType(t, resp, http.StatusBadRequest); got != "invalid-request" {
			t.Errorf("the Problem's type is %q, want invalid-request", got)
		}
	})

	t.Run("a cursor whose key Postgres can't hold", func(t *testing.T) {
		for _, key := range []string{"\xff", "a\x00b"} {
			c := base64.RawURLEncoding.EncodeToString([]byte("key:" + key))
			if got := wantProblemType(t, auditor.get("/api/v1/policies?cursor="+c), http.StatusBadRequest); got != "invalid-request" {
				t.Errorf("%q: the Problem's type is %q, want invalid-request", key, got)
			}
		}
	})

	t.Run("the status filter", func(t *testing.T) {
		if _, err := d.Pool.Exec(t.Context(), `INSERT INTO registry.policy (id, key, origin, status, content_hash, created_at, updated_at)
			VALUES ($1, 'northwind-draft', 'custom', 'not_applied', 'test', now(), now())`, uuid.New()); err != nil {
			t.Fatal(err)
		}
		var p policyPage
		decode(t, auditor.get("/api/v1/policies?status=not_applied"), &p)
		if got := itemKeys(t, p); !slices.Equal(got, []string{"northwind-draft"}) {
			t.Errorf("got %v, want only northwind-draft", got)
		}
		decode(t, auditor.get("/api/v1/policies?status=active&status=not_applied"), &p)
		if got := itemKeys(t, p); len(got) != 4 {
			t.Errorf("got %v, want the three active policies and northwind-draft", got)
		}
		if got := wantProblemType(t, auditor.get("/api/v1/policies?status=draft"), http.StatusBadRequest); got != "invalid-request" {
			t.Errorf("an unknown status: the Problem's type is %q, want invalid-request", got)
		}
	})

	t.Run("a policy in detail", func(t *testing.T) {
		var p map[string]json.RawMessage
		decode(t, auditor.get("/api/v1/policies/northwind-access"), &p)
		var rules []map[string]json.RawMessage
		if err := json.Unmarshal(p["rules"], &rules); err != nil {
			t.Fatal(err)
		}
		if len(rules) == 0 {
			t.Fatal("northwind-access has no rules")
		}
		for _, field := range []string{"id", "key", "position", "description", "effect", "action", "cedar", "activePolicyCount"} {
			if _, ok := rules[0][field]; !ok {
				t.Errorf("its first rule has no %s", field)
			}
		}
	})

	t.Run("what a rule doesn't name is absent, and no rules is []", func(t *testing.T) {
		policy, rule := uuid.New(), uuid.New()
		for _, sql := range []string{
			`INSERT INTO registry.policy (id, key, origin, status, content_hash, created_at, updated_at)
				VALUES ('` + policy.String() + `', 'northwind-bare', 'custom', 'active', 'test', now(), now())`,
			`INSERT INTO registry.policy (id, key, origin, status, content_hash, created_at, updated_at)
				VALUES ('` + uuid.New().String() + `', 'northwind-empty', 'custom', 'active', 'test', now(), now())`,
			`INSERT INTO registry.rule (id, key, origin, content_hash, status, created_at, updated_at)
				VALUES ('` + rule.String() + `', 'bare-rule', 'custom', 'test', 'active', now(), now())`,
			`INSERT INTO registry.policy_rule (policy_id, rule_id) VALUES ('` + policy.String() + `', '` + rule.String() + `')`,
		} {
			if _, err := d.Pool.Exec(t.Context(), sql); err != nil {
				t.Fatal(err)
			}
		}
		var bare struct {
			Rules []map[string]json.RawMessage `json:"rules"`
		}
		decode(t, auditor.get("/api/v1/policies/northwind-bare"), &bare)
		if len(bare.Rules) != 1 {
			t.Fatalf("northwind-bare has %d rules, want 1", len(bare.Rules))
		}
		for _, field := range []string{"position", "description", "effect", "action", "cedar"} {
			if v, ok := bare.Rules[0][field]; ok {
				t.Errorf("bare-rule has %s %s, want it absent", field, v)
			}
		}
		var empty map[string]json.RawMessage
		decode(t, auditor.get("/api/v1/policies/northwind-empty"), &empty)
		if got := string(empty["rules"]); got != "[]" {
			t.Errorf("northwind-empty's rules are %s, want []", got)
		}
		// Its maps_to is NULL, and the contract says mapsTo is always an array.
		if got := string(empty["mapsTo"]); got != "[]" {
			t.Errorf("northwind-empty's mapsTo is %s, want []", got)
		}
	})

	t.Run("an unknown key", func(t *testing.T) {
		// %FF and %00 are keys Postgres can't hold as text, so no policy has them.
		for _, key := range []string{"no-such-policy", "%FF", "a%00b"} {
			if got := wantProblemType(t, auditor.get("/api/v1/policies/"+key), http.StatusNotFound); got != "not-found" {
				t.Errorf("%s: the Problem's type is %q, want not-found", key, got)
			}
		}
	})

	t.Run("the roles", func(t *testing.T) {
		for _, c := range []struct {
			roles []string
			want  int
		}{
			{[]string{"admin"}, http.StatusOK},
			{[]string{"auditor"}, http.StatusOK},
			{[]string{"approver"}, http.StatusForbidden},
		} {
			b := f.browser()
			b.signIn(t, c.roles...)
			for _, path := range []string{"/api/v1/policies", "/api/v1/policies/privacy-act-starter"} {
				resp := b.get(path)
				if resp.StatusCode != c.want {
					t.Errorf("%v on %s: answered %d, want %d", c.roles, path, resp.StatusCode, c.want)
				}
				if c.want == http.StatusForbidden {
					if got := wantProblemType(t, resp, http.StatusForbidden); got != "no-role" {
						t.Errorf("%v on %s: the Problem's type is %q, want no-role", c.roles, path, got)
					}
				}
			}
		}
	})
}
