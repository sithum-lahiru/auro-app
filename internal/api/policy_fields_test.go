package api_test

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/api/generated"
)

// TestPolicyFieldsOverHTTP checks every field the policy handlers copy, by value,
// on one policy whose fields all differ, so a field copied from the wrong one, or
// dropped, fails. The readers' own tests check what each field means.
func TestPolicyFieldsOverHTTP(t *testing.T) {
	f, d := newPolicies(t)
	auditor := f.browser()
	auditor.signIn(t, "auditor")
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := d.Pool.Exec(t.Context(), sql, args...); err != nil {
			t.Fatal(err)
		}
	}

	policy, other, apply, checked := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	finished := time.Date(2026, 1, 12, 9, 30, 0, 0, time.UTC)
	exec(`INSERT INTO registry.apply (id, ref, commit_sha, repo, started_at, finished_at, status)
		VALUES ($1, 'refs/tags/records-v2', '0123456789abcdef0123456789abcdef01234567', 'northwind/records', $2, $2, 'applied')`,
		apply, finished)
	exec(`INSERT INTO registry.policy (id, key, name, origin, version, base_version, maps_to, status, content_hash,
		                               last_apply_id, created_at, updated_at)
		VALUES ($1, 'northwind-records', 'Northwind records', 'auro_default', '2.0.0', '1.4.0', '{Records Act}', 'active',
		        'test', $2, now(), now())`, policy, apply)
	exec(`INSERT INTO registry.policy (id, key, origin, status, content_hash, created_at, updated_at)
		VALUES ($1, 'northwind-records-copy', 'custom', 'active', 'test', now(), now())`, other)
	// Three rules, so ruleCount is 3. The checked one sits at position 5 and a
	// second active policy holds it too, so its activePolicyCount is 2.
	for i, key := range []string{"records-a", "records-b"} {
		id := uuid.New()
		exec(`INSERT INTO registry.rule (id, key, origin, content_hash, status, created_at, updated_at)
			VALUES ($1, $2, 'custom', 'test', 'active', now(), now())`, id, key)
		exec(`INSERT INTO registry.policy_rule (policy_id, rule_id, position) VALUES ($1, $2, $3)`, policy, id, i+1)
	}
	exec(`INSERT INTO registry.rule (id, key, origin, action, effect, condition, description, content_hash, status, created_at, updated_at)
		VALUES ($1, 'records-stay-in-canada', 'custom', 'read', 'deny', 'forbid (principal, action, resource);',
		        'A record stays in Canada.', 'test', 'active', now(), now())`, checked)
	exec(`INSERT INTO registry.policy_rule (policy_id, rule_id, position) VALUES ($1, $2, 5), ($3, $2, 1)`, policy, checked, other)

	str := func(s string) *string { return &s }
	wantSummary := generated.PolicySummary{
		Id: policy, Key: "northwind-records", Name: str("Northwind records"), Origin: generated.PolicyOrigin("auro_default"),
		Version: str("2.0.0"), BaseVersion: str("1.4.0"), MapsTo: []string{"Records Act"},
		Status: generated.PolicyStatus("active"), RuleCount: 3,
	}
	checkSummary := func(t *testing.T, where string, got generated.PolicySummary) {
		t.Helper()
		if got.Id != wantSummary.Id || got.Key != wantSummary.Key || *got.Name != *wantSummary.Name ||
			got.Origin != wantSummary.Origin || *got.Version != *wantSummary.Version ||
			*got.BaseVersion != *wantSummary.BaseVersion || len(got.MapsTo) != 1 || got.MapsTo[0] != "Records Act" ||
			got.Status != wantSummary.Status || got.RuleCount != wantSummary.RuleCount {
			t.Errorf("%s: got %+v, want %+v", where, got, wantSummary)
		}
		a := got.LastApply
		if a == nil || a.Id != apply || *a.Repo != "northwind/records" || *a.Ref != "refs/tags/records-v2" ||
			a.CommitSha != "0123456789abcdef0123456789abcdef01234567" || !a.FinishedAt.Equal(finished) {
			t.Errorf("%s: lastApply is %+v", where, a)
		}
	}

	t.Run("in the list", func(t *testing.T) {
		var page generated.PolicySummaryPage
		decode(t, auditor.get("/api/v1/policies"), &page)
		for _, p := range page.Items {
			if p.Key == "northwind-records" {
				checkSummary(t, "list", p)
				return
			}
		}
		t.Fatal("northwind-records isn't in the list")
	})

	t.Run("in detail", func(t *testing.T) {
		var got generated.PolicyDetail
		decode(t, auditor.get("/api/v1/policies/northwind-records"), &got)
		checkSummary(t, "detail", generated.PolicySummary{
			Id: got.Id, Key: got.Key, Name: got.Name, Origin: got.Origin, Version: got.Version, BaseVersion: got.BaseVersion,
			MapsTo: got.MapsTo, Status: got.Status, RuleCount: got.RuleCount, LastApply: got.LastApply,
		})
		if len(got.Rules) != 3 {
			t.Fatalf("got %d rules, want 3", len(got.Rules))
		}
		ru := got.Rules[2]
		if ru.Id != checked || ru.Key != "records-stay-in-canada" || ru.Position == nil || *ru.Position != 5 ||
			ru.Description == nil || *ru.Description != "A record stays in Canada." ||
			ru.Cedar == nil || *ru.Cedar != "forbid (principal, action, resource);" ||
			ru.Effect == nil || *ru.Effect != generated.Effect("deny") ||
			ru.Action == nil || *ru.Action != generated.Action("read") || ru.ActivePolicyCount != 2 {
			t.Errorf("the checked rule is %+v", ru)
		}
	})
}
