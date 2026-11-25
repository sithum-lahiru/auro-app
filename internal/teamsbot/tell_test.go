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

func fullNotice() approvals.Notice {
	jordan, helper, update := "Jordan Blake", "Applicant helper", "Update a case"
	expires := time.Date(2026, 11, 25, 9, 15, 0, 0, time.UTC)
	return approvals.Notice{
		NoticeID:       uuid.Must(uuid.NewV7()),
		ApprovalID:     uuid.Must(uuid.NewV7()),
		Recipient:      []approvals.Identity{{Issuer: "https://login.northwind.test", Subject: "northwind-maya"}},
		Status:         "approved",
		DecidedBy:      registry.PrincipalRef{ID: uuid.Must(uuid.NewV7()), Type: "person", DisplayName: &jordan},
		DecidedAt:      time.Date(2026, 11, 25, 9, 0, 0, 0, time.UTC),
		Actor:          registry.PrincipalRef{ID: uuid.Must(uuid.NewV7()), Type: "vendor_agent", DisplayName: &helper},
		Action:         "call",
		Resource:       &registry.ResourceRef{ID: uuid.Must(uuid.NewV7()), Type: "tool", DisplayName: &update},
		RetryExpiresAt: &expires,
	}
}

func TestTell(t *testing.T) {
	t.Run("a notice, delivered", func(t *testing.T) {
		b := &bot{status: http.StatusOK, body: `{"delivered": true, "refs": {"conversation": "c-163", "activity": "a-163"}}`}
		n := fullNotice()
		delivered, refs, err := teamsbot.New(b.serve(t)+"/", token).Tell(t.Context(), n)
		if err != nil || !delivered || refs["conversation"] != "c-163" || refs["activity"] != "a-163" {
			t.Fatalf("got %v %v %v, want delivered with the bot's refs", delivered, refs, err)
		}
		if b.got.Method != http.MethodPost || b.got.URL.Path != "/api/notify-requester" {
			t.Errorf("sent %s %s, want POST /api/notify-requester", b.got.Method, b.got.URL.Path)
		}
		if b.got.Header.Get("Authorization") != "Bearer "+token || b.got.Header.Get("Content-Type") != "application/json" {
			t.Errorf("headers %v, want the notify token and JSON", b.got.Header)
		}
		var sent map[string]any
		if err := json.Unmarshal(b.sent, &sent); err != nil {
			t.Fatalf("the body isn't JSON: %v", err)
		}
		want := []string{"action", "actor", "approvalId", "decidedAt", "decidedBy", "noticeId", "recipient", "resource", "retryExpiresAt", "status"}
		if got := keys(sent); !slices.Equal(got, want) {
			t.Errorf("the notice's keys are %v, want %v", got, want)
		}
		if sent["status"] != "approved" || sent["retryExpiresAt"] != "2026-11-25T09:15:00Z" {
			t.Errorf("status %v and retryExpiresAt %v, want approved and the token's expiry", sent["status"], sent["retryExpiresAt"])
		}
	})

	t.Run("a deny leaves the retry window out", func(t *testing.T) {
		b := &bot{status: http.StatusOK, body: `{"delivered": true, "refs": {}}`}
		n := fullNotice()
		n.Status, n.RetryExpiresAt, n.Resource = "denied", nil, nil
		if _, _, err := teamsbot.New(b.serve(t), token).Tell(t.Context(), n); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b.sent), "retryExpiresAt") || strings.Contains(string(b.sent), `"resource"`) {
			t.Errorf("the body %s holds a retry window or a resource, want neither", b.sent)
		}
	})

	t.Run("each refusal names its status, never the body", func(t *testing.T) {
		const secret = "northwind-secret-163"
		for _, status := range []int{http.StatusNotFound, http.StatusInternalServerError} {
			b := &bot{status: status, body: secret}
			_, _, err := teamsbot.New(b.serve(t), token).Tell(t.Context(), fullNotice())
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
			if _, _, err := teamsbot.New(b.serve(t), token).Tell(t.Context(), fullNotice()); !errors.Is(err, approvals.ErrBadAnswer) {
				t.Errorf("%s: got %v, want ErrBadAnswer", body, err)
			}
		}
	})
}
