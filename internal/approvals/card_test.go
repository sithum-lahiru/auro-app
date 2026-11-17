package approvals_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/approvals"
)

// cardsFor is the claimed cards of one approval.
func cardsFor(cards []approvals.Card, approval uuid.UUID) []approvals.Card {
	var out []approvals.Card
	for _, c := range cards {
		if c.ApprovalID == approval {
			out = append(out, c)
		}
	}
	return out
}

func (f *fixture) claim(t *testing.T, channel string) []approvals.Card {
	t.Helper()
	cards, err := f.svc.Claim(t.Context(), channel)
	if err != nil {
		t.Fatal(err)
	}
	return cards
}

func TestClaimAndSent(t *testing.T) {
	f := newFixture(t)

	t.Run("a new approval gets one card for its approver", func(t *testing.T) {
		id := f.open(t, 24*time.Hour)
		at := f.clock.Now()
		got := cardsFor(f.claim(t, "teams"), id)
		if len(got) != 1 {
			t.Fatalf("%d cards for the approval, want 1", len(got))
		}
		c := got[0]
		if v := c.NotificationID.Version(); v != 7 {
			t.Errorf("the card's id %s is version %d, want a UUIDv7 made in Go", c.NotificationID, v)
		}
		if n := f.count(t, `SELECT count(*) FROM approvals.notification WHERE id = $1 AND approval_id = $2
			AND approver_id = $3 AND channel = 'teams' AND sent_at IS NULL`, c.NotificationID, id, approver); n != 1 {
			t.Error("the card's notification isn't Jordan Blake's unsent teams row")
		}
		var issuer, subject string
		if err := f.d.Pool.QueryRow(t.Context(), `SELECT issuer, subject FROM registry.principal_identity WHERE principal_id = $1`, approver).
			Scan(&issuer, &subject); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(c.Recipient, []approvals.Identity{{Issuer: issuer, Subject: subject}}) {
			t.Errorf("recipient is %v, want Jordan Blake's seeded identity", c.Recipient)
		}
		if c.Actor.ID != agent || c.Actor.Type != "agent" || c.Actor.DisplayName == nil || c.OnBehalfOf != nil {
			t.Errorf("actor %+v and on behalf of %v, want the intake agent, for nobody", c.Actor, c.OnBehalfOf)
		}
		if c.Action != "write" || c.Resource == nil || c.Resource.ID != resource || c.Rule == nil || c.Rule.ID != rule || c.Rule.Key == "" {
			t.Errorf("action %q, resource %+v, rule %+v; want write, the case system and the rule with its key", c.Action, c.Resource, c.Rule)
		}
		if c.Reason != reason || !c.RequestedAt.Equal(at) || !c.ExpiresAt.Equal(at.Add(24*time.Hour)) || c.InboxURL != "" {
			t.Errorf("reason %q, requested %s, expires %s, inbox %q; want the approval's, and no inbox link from Claim", c.Reason, c.RequestedAt, c.ExpiresAt, c.InboxURL)
		}

		again := cardsFor(f.claim(t, "teams"), id)
		if len(again) != 1 || again[0].NotificationID != c.NotificationID {
			t.Errorf("claiming again gave %d cards, want the same unsent one", len(again))
		}
		if n := f.count(t, `SELECT count(*) FROM approvals.notification WHERE approval_id = $1`, id); n != 1 {
			t.Errorf("%d notification rows after two claims, want 1", n)
		}
	})

	t.Run("a sent card isn't claimed again", func(t *testing.T) {
		delivered := f.open(t, 24*time.Hour)
		unreached := f.open(t, 24*time.Hour)
		cards := f.claim(t, "teams")
		at := f.clock.Now()
		if err := f.svc.Sent(t.Context(), cardsFor(cards, delivered)[0].NotificationID, true, map[string]string{"conversation": "c-1"}); err != nil {
			t.Fatal(err)
		}
		if err := f.svc.Sent(t.Context(), cardsFor(cards, unreached)[0].NotificationID, false, nil); err != nil {
			t.Fatal(err)
		}
		after := f.claim(t, "teams")
		if len(cardsFor(after, delivered)) != 0 || len(cardsFor(after, unreached)) != 0 {
			t.Error("a sent card was claimed again")
		}
		if n := f.count(t, `SELECT count(*) FROM approvals.notification WHERE approval_id = $1 AND sent_at = $2
			AND delivered_at = $2 AND refs = '{"conversation": "c-1"}'::jsonb`, delivered, at); n != 1 {
			t.Error("the delivered card's sent_at, delivered_at or refs is wrong")
		}
		if n := f.count(t, `SELECT count(*) FROM approvals.notification WHERE approval_id = $1 AND sent_at = $2
			AND delivered_at IS NULL AND refs = '{}'::jsonb`, unreached, at); n != 1 {
			t.Error("the undelivered card should be sent, with delivered_at null and no refs")
		}
		if err := f.svc.Sent(t.Context(), cardsFor(cards, delivered)[0].NotificationID, true, map[string]string{"conversation": "c-2"}); err == nil {
			t.Error("recording a sent card again succeeded, want an error")
		}
	})

	t.Run("a decided approval's unsent card isn't returned", func(t *testing.T) {
		id := f.open(t, 24*time.Hour)
		if len(cardsFor(f.claim(t, "teams"), id)) != 1 {
			t.Fatal("setup: no card")
		}
		if _, err := f.svc.Decide(t.Context(), approvals.Decision{ApprovalID: id, Approve: true, By: approver}); err != nil {
			t.Fatal(err)
		}
		if got := cardsFor(f.claim(t, "teams"), id); len(got) != 0 {
			t.Errorf("%d cards for a decided approval, want none", len(got))
		}
	})

	t.Run("an approval past its expiry gets no card", func(t *testing.T) {
		id := f.open(t, time.Hour)
		f.clock.Add(time.Hour) // expires_at is now, which isn't after now
		if got := cardsFor(f.claim(t, "teams"), id); len(got) != 0 {
			t.Errorf("%d cards, want none", len(got))
		}
		if n := f.count(t, `SELECT count(*) FROM approvals.notification WHERE approval_id = $1`, id); n != 0 {
			t.Errorf("%d notification rows for an approval past its expiry, want none", n)
		}
	})

	t.Run("each approver gets a card, and channels are apart", func(t *testing.T) {
		f.exec(t, `INSERT INTO registry.group_member (group_id, principal_id, source, issuer, seen_at)
			SELECT id, $1, 'declared', '', now() FROM registry."group" WHERE key = 'finance-leads'`, maya)
		t.Cleanup(func() {
			_, _ = f.d.Pool.Exec(context.Background(), `DELETE FROM registry.group_member WHERE principal_id = $1 AND source = 'declared'`, maya)
		})
		id := f.open(t, 24*time.Hour) // the pool is Jordan Blake and Maya Chen
		teams := cardsFor(f.claim(t, "teams"), id)
		var to []uuid.UUID
		for _, c := range teams {
			var who uuid.UUID
			if err := f.d.Pool.QueryRow(t.Context(), `SELECT approver_id FROM approvals.notification WHERE id = $1`, c.NotificationID).Scan(&who); err != nil {
				t.Fatal(err)
			}
			to = append(to, who)
		}
		slices.SortFunc(to, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
		if !slices.Equal(to, []uuid.UUID{maya, approver}) {
			t.Errorf("the teams cards went to %v, want Maya Chen and Jordan Blake", to)
		}
		console := cardsFor(f.claim(t, "console"), id)
		if len(console) != 2 || console[0].NotificationID == teams[0].NotificationID || console[1].NotificationID == teams[1].NotificationID {
			t.Errorf("the console channel claimed %d cards, want 2 of its own", len(console))
		}
	})

	t.Run("no channel", func(t *testing.T) {
		if _, err := f.svc.Claim(t.Context(), ""); err == nil {
			t.Error("Claim with no channel succeeded")
		}
	})
}
