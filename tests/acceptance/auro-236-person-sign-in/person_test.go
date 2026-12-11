//go:build acceptance

package personsignin

import (
	"bytes"
	"net/http"
	"slices"
	"testing"
)

// The principals the scenarios name, by registry.principal.key. With no
// auro.seed_*_client_id set, each seeded agent's subject under the seed issuer
// is its key, as proposal.md says.
const (
	intakeAgent     = "intake-agent"     // an agent
	applicantHelper = "applicant-helper" // a vendor_agent
	mayaChen        = "maya.chen"        // a person
)

// The refusal reasons the scenarios look for in auth.refused.
const (
	reasonNotAPerson = "not_a_person"
	reasonRetired    = "retired"
)

// Requirement: Sign-in admits only a person.
//
// The scenarios share one database, seeded with Northwind under the fake
// issuer's URL, except "a retired agent": it retires the intake agent, whom
// three other scenarios sign in as, so it has a database of its own. Each
// scenario runs its own registry, so the log lines it reads are its own.
func TestSignInAdmitsOnlyAPerson(t *testing.T) {
	e := newEnv(t)
	issuer := e.issuer.url

	t.Run("an agent", func(t *testing.T) {
		wantPrincipal(t, principalBehind(t, e.db, issuer, intakeAgent), intakeAgent, "agent")
		wantRefusedAsNotAPerson(t, e, e.start(t), intakeAgent)
	})

	t.Run("a vendor agent", func(t *testing.T) {
		wantPrincipal(t, principalBehind(t, e.db, issuer, applicantHelper), applicantHelper, "vendor_agent")
		wantRefusedAsNotAPerson(t, e, e.start(t), applicantHelper)
	})

	t.Run("an app", func(t *testing.T) {
		subject := addApp(t, e.db, issuer)
		wantPrincipal(t, principalBehind(t, e.db, issuer, subject), subject, "app")
		wantRefusedAsNotAPerson(t, e, e.start(t), subject)
	})

	t.Run("a retired agent", func(t *testing.T) {
		own := newEnv(t)
		agent := principalBehind(t, own.db, own.issuer.url, intakeAgent)
		wantPrincipal(t, agent, intakeAgent, "agent")
		retire(t, own.db, agent.id)
		r := own.start(t)
		sessionsBefore := sessionCount(t, own.db)

		ref := r.refusedSignIn(t, person(intakeAgent, map[string]any{"roles": []string{"admin"}}))

		if ref.cb.status != http.StatusBadRequest {
			t.Errorf("the callback answered %d, want 400:\n%s", ref.cb.status, ref.cb.body)
		}
		if after := sessionCount(t, own.db); after != sessionsBefore {
			t.Errorf("auth.session went from %d rows to %d, want no new row", sessionsBefore, after)
		}
		wantReason(t, r, ref, reasonRetired)
	})

	t.Run("no groups written", func(t *testing.T) {
		agent := principalBehind(t, e.db, issuer, intakeAgent)
		wantPrincipal(t, agent, intakeAgent, "agent")
		value := "northwind-intake-reviewers-" + randomHex(4)
		group := newGroup(t, e.db, issuer, value)
		r := e.start(t)
		before := memberships(t, e.db, agent.id)

		_, cb := r.browser().attempt(t, person(intakeAgent, map[string]any{"groups": []string{value}}))

		var added []string
		for _, row := range memberships(t, e.db, agent.id) {
			if !slices.Contains(before, row) {
				added = append(added, row)
			}
		}
		if len(added) > 0 {
			t.Errorf("after the intake agent's sign-in, which answered %d, registry.group_member has rows for it that it didn't have before, as \"group source issuer\": %q",
				cb.status, added)
		}

		// The fixture is live: a person who signs in with the same claim gets the
		// group, so the agent's sign-in could have written it.
		someone := newSubject()
		r.browser().signIn(t, person(someone, map[string]any{"groups": []string{value}}))
		if n := countRows(t, e.db, `
			SELECT count(*) FROM registry.group_member WHERE group_id = $1 AND principal_id = $2`,
			group, principalBehind(t, e.db, issuer, someone).id); n != 1 {
			t.Errorf("fixture: a person who signed in with the same groups claim has %d rows for its group, want 1, so the agent's sign-in shows nothing", n)
		}
	})

	t.Run("a person is unchanged", func(t *testing.T) {
		wantPrincipal(t, principalBehind(t, e.db, issuer, intakeAgent), intakeAgent, "agent")
		r := e.start(t)
		ref := r.refusedSignIn(t, person(intakeAgent, nil))
		if ref.cb.status != http.StatusBadRequest || ref.cb.sets(sessionCookie) {
			t.Fatalf("the intake agent's sign-in answered %d (session cookie set: %v), want it refused before Maya signs in",
				ref.cb.status, ref.cb.sets(sessionCookie))
		}

		maya, subject := seededPerson(t, e.db, issuer, mayaChen)
		cookie := r.browser().signIn(t, person(subject, map[string]any{"name": "Maya Chen", "roles": []string{"admin"}}))
		if got := sessionPrincipal(t, e.db, cookie); got != maya {
			t.Errorf("the session points at principal %s, want Maya Chen's seeded principal %s", got, maya)
		}
	})
}

// wantPrincipal checks a scenario's WHEN: that the identity belongs to the
// active principal keyed key, of type kind.
func wantPrincipal(t *testing.T, p principalRow, key, kind string) {
	t.Helper()
	if p.key != key || p.kind != kind || p.status != "active" {
		t.Fatalf("the identity belongs to the principal keyed %q, of type %s and status %s; want %q, an active %s",
			p.key, p.kind, p.status, key, kind)
	}
}

// wantRefusedAsNotAPerson signs subject in, with the admin role in its token,
// and checks each THEN of "an agent": the callback answers 400 with the one
// failure page, sets no session cookie, adds no auth.session row, leaves the
// identity's last_seen_at unchanged, and logs auth.refused with reason
// not_a_person. "a vendor agent" and "an app" are refused the same way, so they
// check the same.
func wantRefusedAsNotAPerson(t *testing.T, e *env, r *registry, subject string) {
	t.Helper()
	issuer := r.issuer.url
	principal := principalBehind(t, e.db, issuer, subject).id
	sessionsBefore := sessionCount(t, e.db)
	seenBefore := lastSeenAt(t, e.db, issuer, subject)

	ref := r.refusedSignIn(t, person(subject, map[string]any{"roles": []string{"admin"}}))

	if ref.cb.status != http.StatusBadRequest {
		t.Errorf("the callback answered %d, want 400:\n%s", ref.cb.status, ref.cb.body)
	}
	if ref.cb.sets(sessionCookie) {
		t.Errorf("the callback set a %s cookie", sessionCookie)
	}
	if after := sessionCount(t, e.db); after != sessionsBefore {
		t.Errorf("auth.session went from %d rows to %d, want no new row", sessionsBefore, after)
	}
	if n := countRows(t, e.db, `SELECT count(*) FROM auth.session WHERE principal_id = $1`, principal); n != 0 {
		t.Errorf("auth.session has %d rows for the principal, want none", n)
	}
	if seenAfter := lastSeenAt(t, e.db, issuer, subject); show(seenAfter) != show(seenBefore) {
		t.Errorf("the identity's last_seen_at went from %s to %s, want it unchanged", show(seenBefore), show(seenAfter))
	}
	wantReason(t, r, ref, reasonNotAPerson)
	// The refusal's lines are already read, so the page's own refusal can't be
	// mistaken for it.
	if page := r.failurePage(t); !bytes.Equal(ref.cb.body, page) {
		t.Errorf("the page is not the one failure page, the one a bad state gets:\n got %s\nwant %s", ref.cb.body, page)
	}
}

// wantReason wants the sign-in to have logged one auth.refused line, with reason.
func wantReason(t *testing.T, r *registry, ref refusal, reason string) {
	t.Helper()
	switch {
	case len(ref.lines) != 1:
		t.Errorf("the sign-in logged %d auth.refused lines, want 1 with reason %s:\n%s", len(ref.lines), reason, r.tail())
	case ref.lines[0]["reason"] != reason:
		t.Errorf("auth.refused has reason %v, want %s", ref.lines[0]["reason"], reason)
	}
}
