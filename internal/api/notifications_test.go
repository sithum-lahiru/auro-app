package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/api"
)

// identityOf is the seed's identity of one person, as the bot verifies it.
func (e *deciding) identityOf(t *testing.T, person uuid.UUID) (issuer, subject string) {
	t.Helper()
	err := e.d.Pool.QueryRow(t.Context(), `SELECT issuer, subject FROM registry.principal_identity WHERE principal_id = $1`, person).
		Scan(&issuer, &subject)
	if err != nil {
		t.Fatal(err)
	}
	return issuer, subject
}

// card adds a sent teams card of the approval to one approver.
func (e *deciding) card(t *testing.T, approval, to uuid.UUID) uuid.UUID {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	_, err := e.d.Pool.Exec(t.Context(), `INSERT INTO approvals.notification (id, approval_id, approver_id, channel, refs, sent_at, created_at)
		VALUES ($1, $2, $3, 'teams', '{}', now(), now())`, id, approval, to)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// answer is the bot's body for one card: the identity it verified and the
// channel's two refs.
func answer(issuer, subject, answerRef, conversationRef string) string {
	b, _ := json.Marshal(map[string]any{
		"approver":  map[string]string{"issuer": issuer, "subject": subject},
		"answerRef": answerRef, "conversationRef": conversationRef,
	})
	return string(b)
}

// to sends one POST to h with these headers, and b's cookies when b isn't nil.
func (e *deciding) to(h http.Handler, b *browser, path, token, body string) *http.Response {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if b != nil {
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		for name, value := range b.cookies {
			req.AddCookie(&http.Cookie{Name: name, Value: value})
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Result()
}

func cardPath(id uuid.UUID, verb string) string {
	return "/api/v1/approval-notifications/" + id.String() + "/" + verb
}

func TestTheBotAnswersACard(t *testing.T) {
	e := newDeciding(t)
	now := time.Now().UTC()
	jordanIss, jordanSub := e.identityOf(t, seedJordan)
	_, priyaSub := e.identityOf(t, seedPriya)
	jordanSession := e.as(t, seedJordan, "approver")

	t.Run("Jordan's card", func(t *testing.T) {
		approval := e.open(t, now)
		card := e.card(t, approval, seedJordan)
		resp := e.to(e.internal, nil, cardPath(card, "approve"), e.botToken, answer(jordanIss, jordanSub, "act-41", "conv-41"))
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("answered %d: %s", resp.StatusCode, body(t, resp))
		}
		if s := e.status(t, approval); s != "approved" {
			t.Errorf("status is %q, want approved", s)
		}
		var n int
		err := e.d.Pool.QueryRow(t.Context(), `SELECT count(*) FROM approvals.notification WHERE id = $1 AND responded_at IS NOT NULL
			AND response = '{"verb": "approve", "answer_ref": "act-41", "conversation_ref": "conv-41"}'::jsonb`, card).Scan(&n)
		if err != nil || n != 1 {
			t.Errorf("the card's answer isn't recorded (%v)", err)
		}
		var decided, request int
		for _, line := range e.events(t, "approvals.decided") {
			if line["approval_id"] == approval.String() {
				decided++
				if line["channel"] != "teams" || line["decided_by"] != seedJordan.String() {
					t.Errorf("approvals.decided is %v, want channel teams and Jordan Blake", line)
				}
			}
		}
		for _, line := range e.events(t, "api.request") {
			if line["path"] == cardPath(card, "approve") {
				request++
				if line["principal_id"] != e.botID.String() {
					t.Errorf("api.request carries principal_id %v, want the bot's, %s", line["principal_id"], e.botID)
				}
			}
		}
		if decided != 1 || request != 1 {
			t.Errorf("%d approvals.decided and %d api.request lines for the card, want 1 each", decided, request)
		}
		if strings.Contains(e.logs.String(), jordanSub) || strings.Contains(e.logs.String(), e.botToken) {
			t.Error("the log holds Jordan's subject or the bot's token")
		}
	})

	t.Run("Jordan denies by card", func(t *testing.T) {
		approval := e.open(t, now)
		card := e.card(t, approval, seedJordan)
		resp := e.to(e.internal, nil, cardPath(card, "deny"), e.botToken, answer(jordanIss, jordanSub, "act-42", "conv-42"))
		if resp.StatusCode != http.StatusOK || e.status(t, approval) != "denied" {
			t.Errorf("answered %d with status %q, want 200 and denied", resp.StatusCode, e.status(t, approval))
		}
	})

	// The status table on the internal listener, row by row. Each row's request
	// would also fail every later row.
	t.Run("the status table, in order", func(t *testing.T) {
		pending := e.open(t, now)
		card := e.card(t, pending, seedJordan)
		decided := e.open(t, now)
		decidedCard := e.card(t, decided, seedJordan)
		if resp := e.to(e.internal, nil, cardPath(decidedCard, "deny"), e.botToken, answer(jordanIss, jordanSub, "act-43", "conv-43")); resp.StatusCode != http.StatusOK {
			t.Fatalf("setup: deny answered %d", resp.StatusCode)
		}
		lapsedCard := e.card(t, e.open(t, now.Add(-25*time.Hour)), seedJordan)
		missing := uuid.Must(uuid.NewV7())
		tooLong := answer(jordanIss, jordanSub, strings.Repeat("a", 257), "conv-44")
		emptyRef := answer(jordanIss, jordanSub, "act-44", "")

		for _, c := range []struct {
			what   string
			b      *browser
			path   string
			token  string
			body   string
			status int
			typ    string
		}{
			{"1. no token, with a bad body", nil, cardPath(card, "approve"), "", tooLong, 401, "no-session"},
			{"1. a wrong token", nil, cardPath(card, "approve"), "northwind-wrong", answer(jordanIss, jordanSub, "a", "c"), 401, "no-session"},
			{"1. Jordan's console session and no token", jordanSession, cardPath(card, "approve"), "", answer(jordanIss, jordanSub, "a", "c"), 401, "no-session"},
			{"2. an answerRef of 257 characters, on no such card", nil, cardPath(missing, "approve"), e.botToken, tooLong, 400, "invalid-request"},
			{"2. an empty conversationRef", nil, cardPath(card, "approve"), e.botToken, emptyRef, 400, "invalid-request"},
			{"2. a malformed id", nil, "/api/v1/approval-notifications/not-a-uuid/approve", e.botToken, answer(jordanIss, jordanSub, "a", "c"), 400, "invalid-request"},
			{"4. no such card, with Priya's identity", nil, cardPath(missing, "approve"), e.botToken, answer(jordanIss, priyaSub, "a", "c"), 404, "not-found"},
			{"5. Priya's identity, on a decided card", nil, cardPath(decidedCard, "approve"), e.botToken, answer(jordanIss, priyaSub, "a", "c"), 403, "not-an-approver"},
			{"5. an identity nobody holds", nil, cardPath(card, "approve"), e.botToken, answer(jordanIss, "northwind-nobody", "a", "c"), 403, "not-an-approver"},
			{"6. Jordan, on a decided card", nil, cardPath(decidedCard, "approve"), e.botToken, answer(jordanIss, jordanSub, "a", "c"), 409, "already-decided"},
			{"7. Jordan, on a lapsed card", nil, cardPath(lapsedCard, "approve"), e.botToken, answer(jordanIss, jordanSub, "a", "c"), 409, "expired"},
		} {
			wantRefused(t, c.what, e.to(e.internal, c.b, c.path, c.token, c.body), c.status, c.typ)
		}
		if s := e.status(t, pending); s != "pending" {
			t.Errorf("the pending approval is %q after every refusal, want pending", s)
		}
	})

	t.Run("each listener serves only its own", func(t *testing.T) {
		approval := e.open(t, now)
		card := e.card(t, approval, seedJordan)
		body := answer(jordanIss, jordanSub, "act-45", "conv-45")
		wantRefused(t, "the bot's answer on the public listener",
			e.to(e.h, nil, cardPath(card, "approve"), e.botToken, body), 404, "not-found")
		wantRefused(t, "the bot's answer on the public listener, with Jordan's session",
			e.to(e.h, jordanSession, cardPath(card, "approve"), "", body), 404, "not-found")
		wantRefused(t, "the console's approve on the internal listener",
			e.to(e.internal, nil, approvePath(approval), e.botToken, `{}`), 404, "not-found")
		if s := e.status(t, approval); s != "pending" {
			t.Errorf("status is %q, want pending", s)
		}
	})

	t.Run("no bot configured", func(t *testing.T) {
		approval := e.open(t, now)
		card := e.card(t, approval, seedJordan)
		bare := api.NewInternalHandler(api.Config{PublicURL: publicURL}, &api.Server{})
		wantRefused(t, "any token, with no bot configured",
			e.to(bare, nil, cardPath(card, "approve"), e.botToken, answer(jordanIss, jordanSub, "a", "c")), 401, "no-session")
	})
}
