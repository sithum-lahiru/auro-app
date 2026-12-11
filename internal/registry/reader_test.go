package registry_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
	"github.com/Type-B-Digital/auro/internal/page"
	"github.com/Type-B-Digital/auro/internal/registry"
)

// The console's policies (AURO-162), on the seeded database. Expected rule counts
// come from the pack files through packRules, so they follow the seed.

// rulesByPolicy is each pack's rules, in file order, by policy key.
func rulesByPolicy(t *testing.T) map[string][]seedRule {
	t.Helper()
	by := map[string][]seedRule{}
	for _, r := range packRules(t) {
		by[r.Policy] = append(by[r.Policy], r)
	}
	return by
}

func keys(list []registry.PolicySummary) []string {
	out := make([]string, len(list))
	for i, p := range list {
		out[i] = p.Key
	}
	return out
}

func TestPolicies(t *testing.T) {
	d := dbtest.New(t)
	d.Seed(t)
	r := registry.NewReader(d.PoolAs(t, "auro_registry"))
	rows := rows{t, d}
	packs := rulesByPolicy(t)
	seeded := []string{"approved-models", "northwind-access", "privacy-act-starter"}

	list := func(statuses []string, after *page.KeyCursor, limit int) ([]registry.PolicySummary, *page.KeyCursor) {
		t.Helper()
		got, next, err := r.Policies(t.Context(), statuses, after, limit)
		if err != nil {
			t.Fatal(err)
		}
		return got, next
	}

	t.Run("the seeded policies in key order", func(t *testing.T) {
		got, next := list(nil, nil, 200)
		if !slices.Equal(keys(got), seeded) || next != nil {
			t.Fatalf("got %v and next %v, want %v and no next page", keys(got), next, seeded)
		}
		for _, p := range got {
			if want := int32(len(packs[p.Key])); p.RuleCount != want {
				t.Errorf("%s holds %d rules, want %d, as its policy file", p.Key, p.RuleCount, want)
			}
		}
	})

	t.Run("a policy's fields", func(t *testing.T) {
		got, _ := list(nil, nil, 200)
		byKey := map[string]registry.PolicySummary{}
		for _, p := range got {
			byKey[p.Key] = p
		}
		pas, nwa := byKey["privacy-act-starter"], byKey["northwind-access"]
		if pas.Origin != "auro_default" || pas.Version == nil || *pas.Version != "0.2.0" ||
			pas.BaseVersion == nil || *pas.BaseVersion != "0.2.0" || !slices.Equal(pas.MapsTo, []string{"Privacy Act"}) {
			t.Errorf("privacy-act-starter is %+v", pas)
		}
		// The fields no filter or count reads, each checked against the seed.
		if pas.ID != rows.idOf("policy", "privacy-act-starter") || pas.Name == nil ||
			*pas.Name != "Privacy Act starter" || pas.Status != "active" {
			t.Errorf("privacy-act-starter has id %s, name %v and status %q, want the seed's id, Privacy Act starter and active",
				pas.ID, pas.Name, pas.Status)
		}
		if nwa.Origin != "custom" || nwa.BaseVersion != nil || nwa.MapsTo == nil || len(nwa.MapsTo) != 0 {
			t.Errorf("northwind-access is %+v, want custom, no base version and an empty, non-nil mapsTo", nwa)
		}
	})

	// From here on the test adds a not_applied policy and a retired one, both
	// with maps_to NULL.
	draft := rows.policy("northwind-draft", "not_applied", nil)
	rows.policy("old-access", "retired", nil)

	t.Run("maps_to NULL is empty", func(t *testing.T) {
		got, _ := list([]string{"not_applied"}, nil, 200)
		if len(got) != 1 || got[0].MapsTo == nil || len(got[0].MapsTo) != 0 {
			t.Errorf("got %+v, want northwind-draft with an empty, non-nil mapsTo", got)
		}
	})

	t.Run("the status filter", func(t *testing.T) {
		for _, c := range []struct {
			name     string
			statuses []string
			want     []string
		}{
			{"none is every status", nil, []string{"approved-models", "northwind-access", "northwind-draft", "old-access", "privacy-act-starter"}},
			{"an empty list is every status", []string{}, []string{"approved-models", "northwind-access", "northwind-draft", "old-access", "privacy-act-starter"}},
			{"active and not applied", []string{"active", "not_applied"}, []string{"approved-models", "northwind-access", "northwind-draft", "privacy-act-starter"}},
			{"retired", []string{"retired"}, []string{"old-access"}},
			{"a repeated status", []string{"active", "active"}, seeded},
		} {
			t.Run(c.name, func(t *testing.T) {
				if got, _ := list(c.statuses, nil, 200); !slices.Equal(keys(got), c.want) {
					t.Errorf("got %v, want %v", keys(got), c.want)
				}
			})
		}
	})

	t.Run("paging by key", func(t *testing.T) {
		var seen []string
		var after *page.KeyCursor
		for range 10 {
			got, next := list(nil, after, 2)
			seen = append(seen, keys(got)...)
			if next == nil {
				break
			}
			if next.Key != got[len(got)-1].Key {
				t.Errorf("the cursor is %q, want the page's last key %q", next.Key, got[len(got)-1].Key)
			}
			after = next
		}
		want := []string{"approved-models", "northwind-access", "northwind-draft", "old-access", "privacy-act-starter"}
		if !slices.Equal(seen, want) {
			t.Errorf("the pages hold %v, want %v once each", seen, want)
		}
	})

	t.Run("an empty key is on the first page", func(t *testing.T) {
		// registry.policy.key doesn't forbid '', and the first page mustn't
		// treat it as a cursor already passed.
		rows.policy("", "retired", nil)
		got, _ := list([]string{"retired"}, nil, 200)
		if len(got) != 2 || got[0].Key != "" {
			t.Errorf("got %v, want the empty key first, then old-access", keys(got))
		}
		// And paging past it: a page that ends on the empty key hands out a cursor
		// that reads back, and the next page is old-access (Thahsan, #427).
		first, next := list([]string{"retired"}, nil, 1)
		if len(first) != 1 || first[0].Key != "" || next == nil {
			t.Fatalf("got %v and next %+v, want the empty key and a cursor after it", keys(first), next)
		}
		after, err := page.ParseKey(next.String())
		if err != nil {
			t.Fatalf("ParseKey(%q): %v", next.String(), err)
		}
		if second, _ := list([]string{"retired"}, &after, 1); len(second) != 1 || second[0].Key != "old-access" {
			t.Errorf("the page after the empty key is %v, want old-access", keys(second))
		}
	})

	t.Run("the apply that last wrote a policy", func(t *testing.T) {
		finished, running := uuid.New(), uuid.New()
		at := time.Date(2026, 1, 12, 9, 30, 0, 0, time.UTC)
		rows.exec(`INSERT INTO registry.apply (id, ref, commit_sha, repo, started_at, finished_at, status) VALUES
			($1, 'refs/heads/main', '0a1b2c3d4e5f60718293a4b5c6d7e8f901234567', 'northwind/policy', $3, $3, 'applied'),
			($2, NULL, 'fedcba9876543210fedcba9876543210fedcba98', NULL, $3, NULL, 'running')`, finished, running, at)
		rows.exec(`UPDATE registry.policy SET last_apply_id = $1 WHERE key = 'approved-models'`, finished)
		rows.exec(`UPDATE registry.policy SET last_apply_id = $1 WHERE id = $2`, running, draft)

		got, _ := list(nil, nil, 200)
		for _, p := range got {
			a := p.LastApply
			switch p.Key {
			case "approved-models":
				if a == nil || a.ID != finished || a.Repo == nil || *a.Repo != "northwind/policy" || a.Ref == nil ||
					*a.Ref != "refs/heads/main" || a.CommitSHA != "0a1b2c3d4e5f60718293a4b5c6d7e8f901234567" ||
					a.FinishedAt == nil || !a.FinishedAt.Equal(at) {
					t.Errorf("approved-models' last apply is %+v", a)
				}
			case "northwind-draft":
				if a == nil || a.ID != running || a.Repo != nil || a.Ref != nil || a.FinishedAt != nil ||
					a.CommitSHA != "fedcba9876543210fedcba9876543210fedcba98" {
					t.Errorf("northwind-draft's last apply is %+v, want the running apply with no repo, ref or finish", a)
				}
			case "old-access":
				if a != nil {
					t.Errorf("old-access has a last apply %+v, want none", a)
				}
			}
		}
	})
}

func TestPolicy(t *testing.T) {
	d := dbtest.New(t)
	d.Seed(t)
	r := registry.NewReader(d.PoolAs(t, "auro_registry"))
	rows := rows{t, d}
	packs := rulesByPolicy(t)

	get := func(key string) registry.PolicyDetail {
		t.Helper()
		p, err := r.Policy(t.Context(), key)
		if err != nil {
			t.Fatalf("%s: %v", key, err)
		}
		return p
	}

	t.Run("a policy's rules in order", func(t *testing.T) {
		p := get("northwind-access")
		want := packs["northwind-access"]
		if len(p.Rules) != len(want) || p.RuleCount != int32(len(want)) {
			t.Fatalf("got %d rules and a ruleCount of %d, want %d, as the pack file", len(p.Rules), p.RuleCount, len(want))
		}
		for i, ru := range p.Rules {
			w := want[i]
			if ru.Key != w.Key || ru.Position == nil || *ru.Position != int32(w.Position) {
				t.Errorf("rule %d is %s at %v, want %s at %d", i, ru.Key, ru.Position, w.Key, w.Position)
			}
			if ru.Description == nil || *ru.Description != w.Description || ru.Effect != w.Effect ||
				ru.Action != w.Action || ru.Cedar == nil || *ru.Cedar != w.Condition {
				t.Errorf("%s has description %v, effect %q, action %q, want the pack's %q, %q and %q, and its Cedar",
					ru.Key, ru.Description, ru.Effect, ru.Action, w.Description, w.Effect, w.Action)
			}
			if ru.ActivePolicyCount != 1 {
				t.Errorf("%s is held by %d active policies, want 1", ru.Key, ru.ActivePolicyCount)
			}
		}
	})

	t.Run("a rule with no position", func(t *testing.T) {
		policy := rows.policy("northwind-order", "active", []string{})
		// Created and held out of key order on purpose, in both tables, so only
		// ORDER BY ... ru.key puts order-b before order-c (Thahsan, #431).
		alsoSecond, second, first, unplaced := rows.rule("order-c"), rows.rule("order-b"), rows.rule("order-a"), rows.rule("order-0")
		rows.hold(policy, alsoSecond, ptr[int32](2))
		rows.hold(policy, first, ptr[int32](1))
		rows.hold(policy, second, ptr[int32](2))
		rows.hold(policy, unplaced, nil)

		p := get("northwind-order")
		var got []string
		for _, ru := range p.Rules {
			got = append(got, ru.Key)
		}
		if want := []string{"order-a", "order-b", "order-c", "order-0"}; !slices.Equal(got, want) {
			t.Errorf("the rules are %v, want %v", got, want)
		}
		last := p.Rules[len(p.Rules)-1]
		if last.Position != nil || last.Action != "" || last.Effect != "" || last.Description != nil || last.Cedar != nil {
			t.Errorf("order-0 is %+v, want no position, action, effect, description or Cedar", last)
		}
	})

	t.Run("how many active policies hold a rule", func(t *testing.T) {
		shared := rows.idOf("rule", packs["approved-models"][0].Key)
		for _, status := range []string{"active", "retired", "not_applied"} {
			rows.hold(rows.policy("holds-"+status, status, nil), shared, ptr[int32](1))
		}
		p := get("approved-models")
		for _, ru := range p.Rules {
			want := int32(1)
			if ru.ID == shared {
				want = 2
			}
			if ru.ActivePolicyCount != want {
				t.Errorf("%s is held by %d active policies, want %d", ru.Key, ru.ActivePolicyCount, want)
			}
		}
	})

	t.Run("a policy with no rules", func(t *testing.T) {
		rows.policy("northwind-empty", "active", nil)
		p := get("northwind-empty")
		if p.Rules == nil || len(p.Rules) != 0 || p.RuleCount != 0 {
			t.Errorf("got rules %v and a ruleCount of %d, want an empty, non-nil list and 0", p.Rules, p.RuleCount)
		}
	})

	t.Run("a retired rule in a policy", func(t *testing.T) {
		// approved-models, as the scenario says. Its second rule, which no other
		// subtest gives another holder, so the count is 1 alone or in the full run.
		retired := packs["approved-models"][1].Key
		rows.exec(`UPDATE registry.rule SET status = 'retired' WHERE key = $1`, retired)
		p := get("approved-models")
		if p.RuleCount != int32(len(packs["approved-models"])) ||
			!slices.ContainsFunc(p.Rules, func(ru registry.PolicyRule) bool { return ru.Key == retired }) {
			t.Errorf("approved-models has a ruleCount of %d and rules %v, want the retired %s still in both", p.RuleCount, p.Rules, retired)
		}
		// It still counts its active holders, whatever its own status (decision 7).
		for _, ru := range p.Rules {
			if ru.Key == retired && ru.ActivePolicyCount != 1 {
				t.Errorf("the retired %s is held by %d active policies, want 1", retired, ru.ActivePolicyCount)
			}
		}
		// The list counts it too, from its own subquery (Thahsan, #427).
		listed, _, err := r.Policies(t.Context(), []string{"active"}, nil, 200)
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range listed {
			if l.Key == "approved-models" && l.RuleCount != int32(len(packs["approved-models"])) {
				t.Errorf("the list gives approved-models a ruleCount of %d, want %d, the retired rule included",
					l.RuleCount, len(packs["approved-models"]))
			}
		}
	})

	t.Run("an unknown key, and a retired one", func(t *testing.T) {
		for _, key := range []string{"no-such-policy", "\xff", "a\x00b"} {
			if _, err := r.Policy(t.Context(), key); !errors.Is(err, registry.ErrNotFound) {
				t.Errorf("%q: got %v, want ErrNotFound", key, err)
			}
		}
		rows.policy("old-access", "retired", nil)
		if p := get("old-access"); p.Status != "retired" {
			t.Errorf("old-access is %s, want retired", p.Status)
		}
	})
}
