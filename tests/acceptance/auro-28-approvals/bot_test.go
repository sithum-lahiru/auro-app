//go:build acceptance

package approvalsservice

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// Requirement: The bot answers only for the card's approver.
func TestTheBotAnswersOnlyForTheCardsApprover(t *testing.T) {
	e := newEnv(t)
	jordanSubject := e.subjectOf(t, keyJordan)
	priyaSubject := e.subjectOf(t, keyPriya)
	token := botHeader(e.botToken)

	// jordansCard is scene 4's approval, and a teams notification of it to Jordan
	// Blake, as the notifier records a card.
	jordansCard := func(t *testing.T) (approval, notification uuid.UUID) {
		t.Helper()
		approval = e.openScene4(t)
		return approval, e.addNotification(t, approval, e.ids.jordan)
	}

	t.Run("Jordan's card", func(t *testing.T) {
		approval, notification := jordansCard(t)
		resp := e.bot(t, "approve", notification, token, cardResponse(issuerURL, jordanSubject, "act-41", "conv-41"))
		wantSummary(t, resp, approval, "approved", e.ids.jordan, keyJordan)

		var responded, matches bool
		var recorded string
		err := e.db.Pool.QueryRow(t.Context(), `
			SELECT responded_at IS NOT NULL, coalesce(response = $2::text::jsonb, false), coalesce(response::text, 'null')
			FROM approvals.notification WHERE id = $1`,
			notification.String(), `{"verb": "approve", "answer_ref": "act-41", "conversation_ref": "conv-41"}`,
		).Scan(&responded, &matches, &recorded)
		if err != nil {
			t.Fatalf("read the notification: %v", err)
		}
		if !responded {
			t.Error("the notification's responded_at is null, want it set")
		}
		if !matches {
			t.Errorf(`the notification's response is %s, want {"verb": "approve", "answer_ref": "act-41", "conversation_ref": "conv-41"}`, recorded)
		}
	})

	t.Run("someone else's identity", func(t *testing.T) {
		approval, notification := jordansCard(t)
		for _, who := range []struct{ what, subject string }{
			{"Priya Nair's identity", priyaSubject},
			{"an identity no principal holds", "northwind-nobody-" + randomHex(8)},
		} {
			resp := e.bot(t, "approve", notification, token, cardResponse(issuerURL, who.subject, "act-42", "conv-42"))
			wantProblem(t, "the bot with "+who.what, resp, http.StatusForbidden, "not-an-approver")
		}
		e.wantStatusOf(t, approval, "pending")
	})

	t.Run("the wrong token", func(t *testing.T) {
		_, notification := jordansCard(t)
		body := cardResponse(issuerURL, jordanSubject, "act-43", "conv-43")
		jordan := e.signIn(t, keyJordan, "approver")
		withSession := botHeader("")
		withSession.Set("Cookie", sessionCookie+"="+jordan.cookie)

		wantProblem(t, "no token", e.bot(t, "approve", notification, botHeader(""), body), http.StatusUnauthorized, "no-session")
		wantProblem(t, "a wrong token", e.bot(t, "approve", notification, botHeader("northwind-wrong-"+randomHex(24)), body),
			http.StatusUnauthorized, "no-session")
		wantProblem(t, "Jordan's console session and no token", e.bot(t, "approve", notification, withSession, body),
			http.StatusUnauthorized, "no-session")
	})

	t.Run("on the public listener", func(t *testing.T) {
		approval, notification := jordansCard(t)
		resp := serve(t.Context(), e.public, publicURL+notificationPath(notification, "approve"), token,
			mustJSON(t, cardResponse(issuerURL, jordanSubject, "act-44", "conv-44")))
		wantProblem(t, "the bot on the public listener", resp, http.StatusNotFound, "not-found")
		e.wantStatusOf(t, approval, "pending")
	})

	t.Run("no such card, and a bad hash", func(t *testing.T) {
		_, notification := jordansCard(t)
		wantProblem(t, "a notification id with no row",
			e.bot(t, "approve", newID(), token, cardResponse(issuerURL, jordanSubject, "act-45", "conv-45")),
			http.StatusNotFound, "not-found")
		wantProblem(t, "an answerRef of 257 characters",
			e.bot(t, "approve", notification, token, cardResponse(issuerURL, jordanSubject, strings.Repeat("a", 257), "conv-45")),
			http.StatusBadRequest, "invalid-request")
		wantProblem(t, "an empty conversationRef",
			e.bot(t, "approve", notification, token, cardResponse(issuerURL, jordanSubject, "act-45", "")),
			http.StatusBadRequest, "invalid-request")
	})
}
