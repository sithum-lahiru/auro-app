//go:build acceptance

package consolelogin

import (
	"slices"
	"testing"
)

// Requirement: Group claims update observed memberships.
func TestGroupClaimsUpdateObservedMemberships(t *testing.T) {
	e := newEnv(t)
	r := e.start(t, setup{}) // groups come from a "groups" claim
	issuer := r.issuer.url

	officers := newGroup(t, e.db, issuer, "housing-officers")
	lettings := newGroup(t, e.db, issuer, "lettings-leads", "lettings-managers")

	// signInWith signs subject in with a groups claim holding values, or with no
	// groups claim when there are none, and returns their principal.
	signInWith := func(t *testing.T, subject string, values ...string) string {
		t.Helper()
		claims := map[string]any{}
		if values != nil {
			claims["groups"] = values
		}
		r.browser().signIn(t, "", person(subject, claims))
		return principalOf(t, e.db, issuer, subject)
	}
	observed := func(t *testing.T, group, principal string) int {
		t.Helper()
		return countRows(t, e.db, `
			SELECT count(*) FROM registry.group_member
			WHERE group_id = $1 AND principal_id = $2 AND source = 'observed' AND issuer = $3`,
			group, principal, issuer)
	}
	addMember := func(t *testing.T, group, principal, source, memberIssuer string) {
		t.Helper()
		mustExec(t, e.db, `
			INSERT INTO registry.group_member (group_id, principal_id, source, issuer, seen_at)
			VALUES ($1, $2, $3, $4, now())`, group, principal, source, memberIssuer)
	}

	t.Run("a mapped value", func(t *testing.T) {
		principal := signInWith(t, newSubject(), "housing-officers")
		if n := observed(t, officers, principal); n != 1 {
			t.Errorf("%d observed rows for the group under this issuer, want 1", n)
		}
	})

	t.Run("groups read from the roles claim", func(t *testing.T) {
		fromRoles := e.start(t, setup{claims: claimNames{subject: "sub", name: "name", roles: "roles", groups: "roles"}})
		maya, _, subject := seededPerson(t, e.db, issuer, "maya.chen")

		groups := allStrings(t, e.db, `
			SELECT group_id::text FROM registry.group_mapping
			WHERE issuer = $1 AND claim_value = 'admin'`, issuer)
		if len(groups) != 1 {
			t.Fatalf("the seed maps admin to %d groups under the issuer, want 1", len(groups))
		}
		administrators := groups[0]
		if n := countRows(t, e.db, `
			SELECT count(*) FROM registry."group"
			WHERE id = $1 AND (key ILIKE '%administrators%' OR display_name ILIKE '%administrators%')`,
			administrators); n != 1 {
			t.Fatal("the group the seed maps admin to is not the administrators group")
		}
		const seededRows = `
			SELECT count(*) FROM registry.group_member
			WHERE group_id = $1 AND principal_id = $2 AND source = 'seeded'`
		seededBefore := countRows(t, e.db, seededRows, administrators, maya)
		if seededBefore == 0 {
			t.Fatal("the seed gives maya.chen no seeded administrators row")
		}

		fromRoles.browser().signIn(t, "", person(subject, map[string]any{"name": "Maya Chen", "roles": []string{"admin"}}))

		if n := observed(t, administrators, maya); n != 1 {
			t.Errorf("%d observed administrators rows for maya.chen under this issuer, want 1", n)
		}
		if n := countRows(t, e.db, seededRows, administrators, maya); n != seededBefore {
			t.Errorf("maya.chen's seeded administrators rows went from %d to %d", seededBefore, n)
		}
	})

	t.Run("two values for one group", func(t *testing.T) {
		principal := signInWith(t, newSubject(), "lettings-leads", "lettings-managers")
		if n := observed(t, lettings, principal); n != 1 {
			t.Errorf("%d observed rows for the group under this issuer, want 1", n)
		}
	})

	t.Run("a repeated value", func(t *testing.T) {
		principal := signInWith(t, newSubject(), "housing-officers", "housing-officers")
		if n := observed(t, officers, principal); n != 1 {
			t.Errorf("%d observed rows for the group under this issuer, want 1", n)
		}
	})

	t.Run("an unmapped value", func(t *testing.T) {
		principal := signInWith(t, newSubject(), "northwind-unmapped-"+randomString(6))
		if rows := memberships(t, e.db, principal, false); len(rows) != 0 {
			t.Errorf("the unmapped value left memberships %q, want none", rows)
		}
	})

	t.Run("a removal", func(t *testing.T) {
		const otherIssuer = "https://auth.northwind.test/realms/other"
		subject := newSubject()
		principal := signInWith(t, subject, "housing-officers", "lettings-leads")
		addMember(t, lettings, principal, "declared", "")
		addMember(t, lettings, principal, "seeded", "")
		addMember(t, lettings, principal, "observed", otherIssuer)

		signInWith(t, subject, "housing-officers")

		want := []string{
			officers + " observed " + issuer,
			lettings + " declared ",
			lettings + " seeded ",
			lettings + " observed " + otherIssuer,
		}
		slices.Sort(want)
		if got := memberships(t, e.db, principal, false); !slices.Equal(got, want) {
			t.Errorf("memberships after the removal:\n got %q\nwant %q", got, want)
		}
	})

	t.Run("no claim at all", func(t *testing.T) {
		subject := newSubject()
		principal := signInWith(t, subject, "housing-officers")
		addMember(t, lettings, principal, "declared", "")
		before := memberships(t, e.db, principal, true)

		signInWith(t, subject)

		if after := memberships(t, e.db, principal, true); !slices.Equal(after, before) {
			t.Errorf("memberships changed with no groups claim:\nbefore %q\n after %q", before, after)
		}
	})
}
