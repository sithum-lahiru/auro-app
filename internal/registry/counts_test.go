package registry_test

import (
	"testing"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
	"github.com/Type-B-Digital/auro/internal/policy/repo"
	"github.com/Type-B-Digital/auro/internal/registry"
)

// The summary's counts from the registry (AURO-162). Each test reads, adds rows,
// and reads again, so it holds whatever the seed adds later.

func TestAIInUse(t *testing.T) {
	d := dbtest.New(t)
	d.Seed(t)
	pool := d.PoolAs(t, "auro_registry")
	r := registry.NewReader(pool)
	read := func() registry.AIInUse {
		t.Helper()
		n, err := r.AIInUse(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := read()
	if before.Agents == 0 {
		t.Fatalf("the seed's agents aren't counted: %+v", before)
	}

	rows := rows{t, d}
	rows.principal("agent", "", "observed", "active")                // counted: observed, no key
	rows.principal("app", "northwind-reporting", "seeded", "active") // counted: seeded, another key
	rows.principal("agent", "northwind-old-agent", "seeded", "retired")
	// Each type moves by a different amount, so two fields swapped can't pass.
	for range 3 {
		rows.principal("vendor_agent", "", "observed", "active") // counted: observed, no key
	}
	rows.principal("app", "northwind-forms", "seeded", "active") // counted: a second app
	rows.principal("vendor_agent", "", "observed", "retired")
	rows.principal("person", "", "observed", "active")
	if _, err := registry.EnsureConnect(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.EnsureTeamsBot(t.Context(), pool); err != nil {
		t.Fatal(err)
	}

	after := read()
	want := registry.AIInUse{Apps: before.Apps + 2, Agents: before.Agents + 1, VendorAgents: before.VendorAgents + 3}
	if after != want {
		t.Errorf("got %+v, want %+v: the observed agent and vendor agent and the other seeded app, not Auro's own apps, a retired one or a person", after, want)
	}
}

func TestPolicyCounts(t *testing.T) {
	d := dbtest.New(t)
	d.Seed(t)
	r := registry.NewReader(d.PoolAs(t, "auro_registry"))
	rows := rows{t, d}
	read := func() registry.PolicyCounts {
		t.Helper()
		n, err := r.PolicyCounts(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return n
	}

	t.Run("on the seed", func(t *testing.T) {
		// What the pack files say: each policy's origin, and how many policies
		// hold each rule key.
		var want registry.PolicyCounts
		for _, p := range packRepo(t).Policies {
			if p.Origin == repo.OriginAuro {
				want.ActiveAuroDefault++
			} else {
				want.ActiveCustom++
			}
		}
		holders := map[string]int{}
		for _, ru := range packRules(t) {
			holders[ru.Key]++
		}
		for _, n := range holders {
			want.RulesInUse++
			if n >= 2 {
				want.RulesShared++
			}
		}
		if got := read(); got != want {
			t.Errorf("got %+v, want %+v, as the pack files say", got, want)
		}
	})

	// shared is a rule only privacy-act-starter holds, and alone another one.
	starter := rulesOf(t, "privacy-act-starter")
	shared, alone := rows.idOf("rule", starter[0]), rows.idOf("rule", starter[1])

	t.Run("a second policy holding a rule shares it", func(t *testing.T) {
		start := read()
		if start.RulesShared != 0 {
			t.Fatalf("the seed shares %d rules, want none", start.RulesShared)
		}
		rows.hold(rows.policy("northwind-records", "active", nil), rows.idOf("rule", "case-files-stay-in-the-agency"), nil)
		got, want := read(), start
		want.ActiveCustom++
		want.RulesShared = 1
		if got != want {
			t.Errorf("got %+v, want %+v: one more custom policy and one shared rule, the same rules in use", got, want)
		}
	})

	t.Run("policy counts move", func(t *testing.T) {
		start := read()
		// An Auro default the client hasn't adopted, as not_applied means.
		rows.hold(rows.policyFrom("auro_default", "records-retention", "not_applied", nil), shared, nil)
		got, want := read(), start
		want.NotApplied++
		if got != want {
			t.Errorf("after a not_applied policy: got %+v, want %+v", got, want)
		}
		rows.hold(rows.policy("northwind-extra", "active", nil), shared, nil)
		got = read()
		want.ActiveCustom++
		want.RulesShared++
		if got != want {
			t.Errorf("after a second active holder: got %+v, want %+v", got, want)
		}
		rows.hold(rows.policy("northwind-old", "retired", nil), shared, nil)
		if got = read(); got != want {
			t.Errorf("after a retired holder: got %+v, want %+v", got, want)
		}
	})

	t.Run("a custom policy not applied", func(t *testing.T) {
		// notApplied is the Auro defaults the client hasn't adopted (AURO-161),
		// so a custom policy that isn't applied moves no count.
		start := read()
		rows.policy("northwind-unapplied", "not_applied", nil)
		if got := read(); got != start {
			t.Errorf("after a custom not_applied policy: got %+v, want %+v", got, start)
		}
	})

	t.Run("a retired rule isn't in use", func(t *testing.T) {
		start := read()
		rows.exec(`UPDATE registry.rule SET status = 'retired' WHERE id = $1`, alone)
		got, want := read(), start
		want.RulesInUse--
		if got != want {
			t.Errorf("after retiring a rule one policy holds: got %+v, want %+v", got, want)
		}
		// Its own shared rule, so this subtest doesn't lean on the one above.
		twice := rows.idOf("rule", starter[2])
		rows.hold(rows.policy("northwind-second-holder", "active", nil), twice, nil)
		start = read()
		rows.exec(`UPDATE registry.rule SET status = 'retired' WHERE id = $1`, twice)
		got, want = read(), start
		want.RulesInUse--
		want.RulesShared--
		if got != want {
			t.Errorf("after retiring a rule two active policies hold: got %+v, want %+v", got, want)
		}
	})
}

// rulesOf is a pack's rule keys, in file order.
func rulesOf(t *testing.T, policy string) []string {
	t.Helper()
	var keys []string
	for _, ru := range packRules(t) {
		if ru.Policy == policy {
			keys = append(keys, ru.Key)
		}
	}
	return keys
}
