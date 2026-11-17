//go:build acceptance

package approvalsservice

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Requirement: Approvals log ids, never identities or content.
func TestApprovalsLogIdsNeverIdentitiesOrContent(t *testing.T) {
	t.Run("the canaries", func(t *testing.T) {
		const note = "canary-note-41"
		e := newEnv(t)
		stub := newBotStub(t)
		n := e.notifier(t, e.service, stub)
		jordan := e.signIn(t, keyJordan, "approver")
		subject := e.subjectOf(t, keyJordan)

		// "one card": the notifier sends Jordan the card for scene 4's approval.
		carded := e.openScene4(t)
		e.mustTick(t, n)
		if got := len(stub.requestsFor(carded)); got != 1 {
			t.Fatalf("the stub received %d cards for the approval, want 1:\n%s", got, stub.describe())
		}
		notification := e.onlyNotification(t, carded)

		// "Jordan's card": the bot answers that card, as Jordan.
		resp := e.bot(t, "approve", notification, botHeader(e.botToken), cardResponse(issuerURL, subject, "act-41", "conv-41"))
		wantSummary(t, resp, carded, "approved", e.ids.jordan, keyJordan)
		if got := e.tokens(t, carded); got != 1 {
			t.Fatalf("setup: %d token rows for the approved approval, want 1", got)
		}

		// "Jordan denies, with a note", the note being the canary.
		denied := e.openScene4(t)
		resp = e.decide(t, "deny", denied, &jordan, map[string]any{"note": note})
		wantSummary(t, resp, denied, "denied", e.ids.jordan, keyJordan)

		e.wantDecided(t, carded, "approved", "teams")
		e.wantDecided(t, denied, "denied", "console")

		secrets := map[string]string{
			"the note":         note,
			"Jordan's subject": subject,
			"the bot's token":  e.botToken,
			"the notify token": stub.token,
		}
		botHash := sha256.Sum256([]byte(e.botToken))
		addEncodings(secrets, "the bot token's SHA-256", botHash[:])
		for _, hash := range e.tokenHashes(t) {
			addEncodings(secrets, "a token hash", hash)
		}
		out := e.log.String()
		for what, value := range secrets {
			if strings.Contains(out, value) {
				t.Errorf("the log holds %s (%s)", what, value)
			}
		}
	})
}

// wantDecided wants exactly one approvals.decided line for the approval, with
// its id, status, the deciding principal, Jordan Blake, and channel.
func (e *env) wantDecided(t *testing.T, approval uuid.UUID, status, channel string) {
	t.Helper()
	var lines []map[string]any
	for _, line := range e.log.events("approvals.decided") {
		if strings.EqualFold(str(line["approval_id"]), approval.String()) {
			lines = append(lines, line)
		}
	}
	if len(lines) != 1 {
		t.Errorf("%d approvals.decided lines carry approval_id %s, want exactly 1:\n%s", len(lines), approval, e.log.tail())
		return
	}
	line := lines[0]
	if line["status"] != status {
		t.Errorf("approvals.decided for %s has status %v, want %s", approval, line["status"], status)
	}
	if !strings.EqualFold(str(line["decided_by"]), e.ids.jordan.String()) {
		t.Errorf("approvals.decided for %s has decided_by %v, want Jordan Blake's id, %s", approval, line["decided_by"], e.ids.jordan)
	}
	if line["channel"] != channel {
		t.Errorf("approvals.decided for %s has channel %v, want %s", approval, line["channel"], channel)
	}
}

// tokenHashes are every approvals.token row's token_hash.
func (e *env) tokenHashes(t *testing.T) [][]byte {
	t.Helper()
	rows, err := e.db.Pool.Query(t.Context(), `SELECT token_hash FROM approvals.token`)
	if err != nil {
		t.Fatalf("read the token hashes: %v", err)
	}
	hashes, err := pgx.CollectRows(rows, pgx.RowTo[[]byte])
	if err != nil {
		t.Fatalf("read the token hashes: %v", err)
	}
	return hashes
}

// addEncodings adds a hash to secrets in each way a line could write it.
func addEncodings(secrets map[string]string, what string, hash []byte) {
	for how, encoded := range map[string]string{
		"hex":             hex.EncodeToString(hash),
		"upper-case hex":  strings.ToUpper(hex.EncodeToString(hash)),
		"base64":          base64.StdEncoding.EncodeToString(hash),
		"unpadded base64": base64.RawStdEncoding.EncodeToString(hash),
		"base64url":       base64.URLEncoding.EncodeToString(hash),
		"raw base64url":   base64.RawURLEncoding.EncodeToString(hash),
	} {
		secrets[what+" in "+how+" ("+hex.EncodeToString(hash)[:8]+")"] = encoded
	}
}
