package teamsbot_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/approvals"
	"github.com/Type-B-Digital/auro/internal/registry"
	"github.com/Type-B-Digital/auro/internal/teamsbot"
)

func fullUpdate() approvals.CardUpdate {
	jordan, maya, helper, update, rule := "Jordan Blake", "Maya Chen", "Applicant helper", "Update a case", "Case updates need approval."
	decided := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	return approvals.CardUpdate{
		NotificationID: uuid.Must(uuid.NewV7()),
		ApprovalID:     uuid.Must(uuid.NewV7()),
		Refs:           map[string]string{"conversation": "c-193", "activity": "a-193"},
		Status:         "approved",
		ClosedAt:       decided,
		DecidedBy:      &registry.PrincipalRef{ID: uuid.Must(uuid.NewV7()), Type: "person", DisplayName: &jordan},
		DecidedAt:      &decided,
		Actor:          registry.PrincipalRef{ID: uuid.Must(uuid.NewV7()), Type: "vendor_agent", DisplayName: &helper},
		OnBehalfOf:     &registry.PrincipalRef{ID: uuid.Must(uuid.NewV7()), Type: "person", DisplayName: &maya},
		Action:         "call",
		Resource:       &registry.ResourceRef{ID: uuid.Must(uuid.NewV7()), Type: "tool", DisplayName: &update},
		Rule:           &registry.RuleRef{ID: uuid.Must(uuid.NewV7()), Key: "case-updates-need-approval", Description: &rule},
	}
}

func TestUpdateCard(t *testing.T) {
	t.Run("an update, delivered", func(t *testing.T) {
		b := &bot{status: http.StatusOK, body: `{"delivered": true, "refs": {"conversation": "c-193", "activity": "a-193"}}`}
		delivered, err := teamsbot.New(b.serve(t)+"/", token).UpdateCard(t.Context(), fullUpdate())
		if err != nil || !delivered {
			t.Fatalf("got %v %v, want delivered", delivered, err)
		}
		if b.got.Method != http.MethodPost || b.got.URL.Path != "/api/update-card" {
			t.Errorf("sent %s %s, want POST /api/update-card", b.got.Method, b.got.URL.Path)
		}
		if b.got.Header.Get("Authorization") != "Bearer "+token || b.got.Header.Get("Content-Type") != "application/json" {
			t.Errorf("headers %v, want the notify token and JSON", b.got.Header)
		}
		var sent map[string]any
		if err := json.Unmarshal(b.sent, &sent); err != nil {
			t.Fatalf("the body isn't JSON: %v", err)
		}
		want := []string{"action", "actor", "approvalId", "decidedAt", "decidedBy", "notificationId", "onBehalfOf", "refs", "resource", "rule", "status"}
		if got := keys(sent); !slices.Equal(got, want) {
			t.Errorf("the update's keys are %v, want %v", got, want)
		}
		if sent["status"] != "approved" || sent["decidedAt"] != "2026-12-01T09:00:00Z" {
			t.Errorf("status %v and decidedAt %v, want approved and the decision's time", sent["status"], sent["decidedAt"])
		}
	})

	t.Run("an expiry leaves the decider out", func(t *testing.T) {
		b := &bot{status: http.StatusOK, body: `{"delivered": true, "refs": {}}`}
		u := fullUpdate()
		u.Status, u.DecidedBy, u.DecidedAt = "expired", nil, nil
		if _, err := teamsbot.New(b.serve(t), token).UpdateCard(t.Context(), u); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b.sent), "decidedBy") || strings.Contains(string(b.sent), "decidedAt") {
			t.Errorf("the body %s names a decider, want none for an expiry", b.sent)
		}
	})

	t.Run("a card the channel can't change", func(t *testing.T) {
		b := &bot{status: http.StatusOK, body: `{"delivered": false, "refs": {}}`}
		if delivered, err := teamsbot.New(b.serve(t), token).UpdateCard(t.Context(), fullUpdate()); err != nil || delivered {
			t.Errorf("got %v %v, want not delivered, and no error", delivered, err)
		}
	})

	t.Run("each refusal names its status, never the body", func(t *testing.T) {
		const secret = "northwind-secret-193"
		for _, status := range []int{http.StatusNotFound, http.StatusInternalServerError} {
			b := &bot{status: status, body: secret}
			_, err := teamsbot.New(b.serve(t), token).UpdateCard(t.Context(), fullUpdate())
			var got *approvals.StatusError
			if !errors.As(err, &got) || got.Status != status {
				t.Errorf("%d: got %v, want a StatusError of %d", status, err, status)
			} else if strings.Contains(err.Error(), "northwind-secret") {
				t.Errorf("%d: the error holds the body: %v", status, err)
			}
		}
	})

	t.Run("a success that isn't a CardDelivery", func(t *testing.T) {
		for _, body := range []string{`not json`, `{"refs": {}}`, `{"delivered": true}`} {
			b := &bot{status: http.StatusOK, body: body}
			if _, err := teamsbot.New(b.serve(t), token).UpdateCard(t.Context(), fullUpdate()); !errors.Is(err, approvals.ErrBadAnswer) {
				t.Errorf("%s: got %v, want ErrBadAnswer", body, err)
			}
		}
	})
}
