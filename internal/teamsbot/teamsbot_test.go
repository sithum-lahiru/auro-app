package teamsbot_test

import (
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/approvals"
	"github.com/Type-B-Digital/auro/internal/registry"
	"github.com/Type-B-Digital/auro/internal/teamsbot"
)

const token = "northwind-notify-token"

// bot is a stand-in for the Teams bot that answers status and body, and keeps
// the last request.
type bot struct {
	status int
	body   string
	got    *http.Request
	sent   []byte
}

func (b *bot) serve(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b.got = r
		b.sent, _ = io.ReadAll(r.Body)
		w.WriteHeader(b.status)
		_, _ = io.WriteString(w, b.body)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func fullCard() approvals.Card {
	name, desc := "Intake agent", "Writes to the case system need a Finance lead's approval."
	person, system := "Maya Chen", "Case system"
	return approvals.Card{
		NotificationID: uuid.Must(uuid.NewV7()),
		ApprovalID:     uuid.Must(uuid.NewV7()),
		Recipient:      []approvals.Identity{{Issuer: "https://login.northwind.test", Subject: "northwind-jordan"}},
		Actor:          registry.PrincipalRef{ID: uuid.Must(uuid.NewV7()), Type: "agent", DisplayName: &name},
		OnBehalfOf:     &registry.PrincipalRef{ID: uuid.Must(uuid.NewV7()), Type: "person", DisplayName: &person},
		Action:         "write",
		Resource:       &registry.ResourceRef{ID: uuid.Must(uuid.NewV7()), Type: "system", DisplayName: &system},
		Rule:           &registry.RuleRef{ID: uuid.Must(uuid.NewV7()), Key: "case-writes-need-approval", Description: &desc},
		Reason:         desc,
		RequestedAt:    time.Date(2026, 11, 17, 9, 0, 0, 0, time.UTC),
		ExpiresAt:      time.Date(2026, 11, 18, 9, 0, 0, 0, time.UTC),
		InboxURL:       "https://auro.northwind.test/approvals",
	}
}

func keys(m map[string]any) []string { return slices.Sorted(maps.Keys(m)) }

func TestSend(t *testing.T) {
	t.Run("a card, delivered", func(t *testing.T) {
		b := &bot{status: http.StatusOK, body: `{"delivered": true, "refs": {"conversation": "c-1", "activity": "a-1"}}`}
		c := teamsbot.New(b.serve(t)+"/", token) // a trailing slash is fine
		card := fullCard()
		delivered, refs, err := c.Send(t.Context(), card)
		if err != nil || !delivered || refs["conversation"] != "c-1" || refs["activity"] != "a-1" {
			t.Fatalf("got %v, %v, %v", delivered, refs, err)
		}
		if b.got.Method != http.MethodPost || b.got.URL.Path != "/api/notify" {
			t.Errorf("sent to %s %s, want POST /api/notify", b.got.Method, b.got.URL.Path)
		}
		if b.got.Header.Get("Authorization") != "Bearer "+token || b.got.Header.Get("Content-Type") != "application/json" {
			t.Errorf("headers %v, want the notify token as a bearer token, and JSON", b.got.Header)
		}
		var sent map[string]any
		if err := json.Unmarshal(b.sent, &sent); err != nil {
			t.Fatal(err)
		}
		want := []string{"action", "actor", "approvalId", "expiresAt", "inboxUrl", "notificationId", "onBehalfOf",
			"reason", "recipient", "requestedAt", "resource", "rule"}
		if got := keys(sent); !slices.Equal(got, want) {
			t.Errorf("the card's keys are %v, want ApprovalCard's %v", got, want)
		}
		for field, fields := range map[string][]string{
			"actor": {"displayName", "id", "type"}, "onBehalfOf": {"displayName", "id", "type"},
			"resource": {"displayName", "id", "type"}, "rule": {"description", "id", "key"},
		} {
			if got := keys(sent[field].(map[string]any)); !slices.Equal(got, fields) {
				t.Errorf("%s's keys are %v, want %v", field, got, fields)
			}
		}
		if r := sent["recipient"].([]any); len(r) != 1 || !slices.Equal(keys(r[0].(map[string]any)), []string{"issuer", "subject"}) {
			t.Errorf("recipient is %v, want one issuer and subject", sent["recipient"])
		}
		if sent["approvalId"] != card.ApprovalID.String() || sent["inboxUrl"] != card.InboxURL || sent["requestedAt"] != "2026-11-17T09:00:00Z" {
			t.Errorf("the card is %v", sent)
		}
	})

	t.Run("the optional references are left out when there are none", func(t *testing.T) {
		b := &bot{status: http.StatusOK, body: `{"delivered": false, "refs": {}}`}
		card := fullCard()
		card.OnBehalfOf, card.Resource, card.Rule, card.Actor.DisplayName = nil, nil, nil, nil
		delivered, refs, err := teamsbot.New(b.serve(t), token).Send(t.Context(), card)
		if err != nil || delivered || refs == nil || len(refs) != 0 {
			t.Fatalf("got %v, %v, %v, want not delivered, no refs and no error", delivered, refs, err)
		}
		var sent map[string]any
		_ = json.Unmarshal(b.sent, &sent)
		for _, absent := range []string{"onBehalfOf", "resource", "rule"} {
			if _, ok := sent[absent]; ok {
				t.Errorf("the card has %s, want it left out", absent)
			}
		}
		if _, ok := sent["actor"].(map[string]any)["displayName"]; ok {
			t.Error("the actor has a displayName, want it left out")
		}
	})

	t.Run("a refusal names its status, never the body", func(t *testing.T) {
		const secret = "the Northwind bot is down: northwind-secret-41"
		b := &bot{status: http.StatusBadGateway, body: secret}
		_, _, err := teamsbot.New(b.serve(t), token).Send(t.Context(), fullCard())
		var status *approvals.StatusError
		if !errors.As(err, &status) || status.Status != http.StatusBadGateway {
			t.Fatalf("got %v, want a StatusError of 502", err)
		}
		if strings.Contains(err.Error(), "northwind-secret") {
			t.Errorf("the error holds the body: %v", err)
		}
	})

	t.Run("a success that isn't a CardDelivery", func(t *testing.T) {
		for _, body := range []string{`not json`, `{"refs": {}}`, `{"delivered": true}`, `{"delivered": "yes", "refs": {}}`} {
			b := &bot{status: http.StatusOK, body: body}
			if _, _, err := teamsbot.New(b.serve(t), token).Send(t.Context(), fullCard()); !errors.Is(err, approvals.ErrBadAnswer) {
				t.Errorf("%s: got %v, want ErrBadAnswer", body, err)
			}
		}
	})

	t.Run("a bot that can't be reached", func(t *testing.T) {
		srv := httptest.NewServer(http.NotFoundHandler())
		url := srv.URL
		srv.Close()
		_, _, err := teamsbot.New(url, token).Send(t.Context(), fullCard())
		var status *approvals.StatusError
		if err == nil || errors.As(err, &status) || errors.Is(err, approvals.ErrBadAnswer) {
			t.Errorf("got %v, want an error of its own", err)
		}
	})

	if got := teamsbot.New("http://teams-bot:8080", token).Channel(); got != "teams" {
		t.Errorf("the channel is %q, want teams", got)
	}
}
