package api_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/api"
)

// The bot's token and principal in these tests.
const gateToken = "northwind-teams-bot-token"

var gateBot = uuid.MustParse("00000000-0000-4000-8000-0000000000b0")

// a card's answer that validate accepts, for a card nobody has.
const gateBody = `{"approver": {"issuer": "https://login.northwind.test", "subject": "northwind-jordan"}, "answerRef": "act-1", "conversationRef": "conv-1"}`

func internalHandler(t *testing.T, bot *api.BotToken) (http.Handler, *bytes.Buffer) {
	t.Helper()
	logs := &bytes.Buffer{}
	cfg := api.Config{PublicURL: publicURL, Logger: slog.New(slog.NewJSONHandler(logs, nil)), TeamsBot: bot}
	return api.NewInternalHandler(cfg, &api.Server{}), logs
}

func postTo(h http.Handler, path string, header http.Header, body string) *http.Response {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for name, values := range header {
		req.Header[name] = values
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Result()
}

func TestTheBotsGate(t *testing.T) {
	h, logs := internalHandler(t, &api.BotToken{SHA256: sha256.Sum256([]byte(gateToken)), PrincipalID: gateBot})
	card := "/api/v1/approval-notifications/" + uuid.Must(uuid.NewV7()).String() + "/approve"

	for _, c := range []struct {
		what   string
		header http.Header
	}{
		{"no token", nil},
		{"a wrong token", bearer("northwind-wrong")},
		{"an empty token", bearer("")},
		{"a session cookie and no token", http.Header{"Cookie": {"auro_session=northwind-session"}}},
		{"another scheme", http.Header{"Authorization": {"Basic " + gateToken}}},
	} {
		status, typ := problemType(t, postTo(h, card, c.header, gateBody))
		if status != http.StatusUnauthorized || typ != "no-session" {
			t.Errorf("%s: answered %d %q, want 401 no-session", c.what, status, typ)
		}
	}

	t.Run("the bot's token reaches the operation", func(t *testing.T) {
		card := "/api/v1/approval-notifications/" + uuid.Must(uuid.NewV7()).String() + "/approve"
		// This Server has no approvals service, so the handler can't decide. What
		// matters is that the gate and the role table let the bot through, and that
		// its line says so.
		status, typ := problemType(t, postTo(h, card, bearer(gateToken), gateBody))
		if status == http.StatusUnauthorized || status == http.StatusForbidden || status == http.StatusNotFound {
			t.Errorf("answered %d %q, want the gate and the role table to let the bot's token through", status, typ)
		}
		var found bool
		for line := range strings.Lines(logs.String()) {
			var e map[string]any
			if err := json.Unmarshal([]byte(line), &e); err != nil {
				t.Fatal(err)
			}
			if e["msg"] == "api.request" && e["path"] == card {
				found = true
				if e["principal_id"] != gateBot.String() {
					t.Errorf("api.request carries principal_id %v, want the bot's, %s", e["principal_id"], gateBot)
				}
			}
		}
		if !found {
			t.Error("no api.request line for the bot's request")
		}
		if strings.Contains(logs.String(), gateToken) {
			t.Error("the log holds the bot's token")
		}
	})

	t.Run("nothing else is served here", func(t *testing.T) {
		for _, path := range []string{"/api/v1/me", "/api/v1/approvals/" + uuid.Must(uuid.NewV7()).String() + "/approve", "/healthz", "/"} {
			status, typ := problemType(t, postTo(h, path, bearer(gateToken), `{}`))
			if status != http.StatusNotFound || typ != "not-found" {
				t.Errorf("%s on the internal listener: answered %d %q, want 404 not-found", path, status, typ)
			}
		}
	})

	t.Run("no bot configured", func(t *testing.T) {
		bare, _ := internalHandler(t, nil)
		status, typ := problemType(t, postTo(bare, card, bearer(gateToken), gateBody))
		if status != http.StatusUnauthorized || typ != "no-session" {
			t.Errorf("answered %d %q, want 401 no-session", status, typ)
		}
	})
}

func TestTheBotsAnswersArentOnThePublicListener(t *testing.T) {
	f := newFixture(t, publicURL)
	card := "/api/v1/approval-notifications/" + uuid.Must(uuid.NewV7()).String() + "/approve"
	for _, header := range []http.Header{bearer(gateToken), nil} {
		status, typ := problemType(t, f.send(nil, http.MethodPost, card, header, gateBody))
		if status != http.StatusNotFound || typ != "not-found" {
			t.Errorf("with %v: answered %d %q, want 404 not-found", header, status, typ)
		}
	}
}
