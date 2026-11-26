package registry_test

import (
	"testing"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
	"github.com/Type-B-Digital/auro/internal/registry"
)

// The seeded policies name the apply that wrote them (AURO-162), so the
// console's Policies screen can show the commit.
func TestSeededPoliciesNameTheirApply(t *testing.T) {
	d := dbtest.New(t)
	d.Seed(t)
	r := registry.NewReader(d.PoolAs(t, "auro_registry"))
	seeded := uuid.MustParse("5eed0b00-0000-4000-8000-000000000001")

	var repo, status, commit string
	if err := d.Pool.QueryRow(t.Context(), `SELECT repo, status, commit_sha FROM registry.apply WHERE id = $1`, seeded).
		Scan(&repo, &status, &commit); err != nil {
		t.Fatal(err)
	}
	if repo != "northwind/policy" || status != "applied" {
		t.Fatalf("the seeded apply is %s, %s, want northwind/policy, applied", repo, status)
	}
	for _, key := range []string{"privacy-act-starter", "approved-models", "northwind-access"} {
		p, err := r.Policy(t.Context(), key)
		if err != nil {
			t.Fatalf("%s: %v", key, err)
		}
		if a := p.LastApply; a == nil || a.ID != seeded || a.CommitSHA != commit {
			t.Errorf("%s's last apply is %+v, want the seeded apply, commit %s", key, a, commit)
		}
	}
}
