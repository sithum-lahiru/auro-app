//go:build acceptance

package approvalsservice

import (
	"context"
	"mime"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/approvals"
)

// approvalCardFields are ApprovalCard's fields, exactly as design.md writes the
// model, sorted.
var approvalCardFields = sorted([]string{
	"notificationId", "approvalId", "recipient", "actor", "onBehalfOf", "action",
	"resource", "rule", "reason", "requestedAt", "expiresAt", "inboxUrl",
})

// cardPublicURL is the console's origin that "one card" gives its notifier, as
// Notifier.PublicURL. Northwind's, and fictional.
const cardPublicURL = "https://auro.northwind.test"

// Requirement: The notifier sends each approver one card. Each scenario has a
// database of its own, because a notifier keeps the lock for as long as it runs.
func TestTheNotifierSendsEachApproverOneCard(t *testing.T) {
	t.Run("one card", func(t *testing.T) {
		e := newEnv(t)
		stub := newBotStub(t)
		n := e.notifier(t, e.service, stub)
		n.PublicURL = cardPublicURL
		o := e.sceneFour(e.clock.Now())
		e.mustOpen(t, o)
		e.mustTick(t, n)

		got := stub.requestsFor(o.ID)
		if len(got) != 1 {
			t.Fatalf("the stub received %d requests for the approval, want exactly 1:\n%s\nlog:\n%s",
				len(got), stub.describe(), e.log.tail())
		}
		req := got[0]
		if req.method != http.MethodPost || req.path != "/api/notify" {
			t.Errorf("the card went to %s %s, want POST /api/notify", req.method, req.path)
		}
		if req.authorization != "Bearer "+stub.token {
			t.Errorf("the request's Authorization is %q, want the notify token as a bearer token", req.authorization)
		}
		if mediaType, _, err := mime.ParseMediaType(req.contentType); err != nil || mediaType != "application/json" {
			t.Errorf("the request's Content-Type is %q, want application/json", req.contentType)
		}
		card := req.card
		if card == nil {
			t.Fatalf("the request's body is not a JSON object:\n%s", req.body)
		}

		rows := e.notificationsOf(t, o.ID)
		if len(rows) != 1 {
			t.Fatalf("%d notification rows for the approval, want exactly 1: %v", len(rows), rows)
		}
		row := rows[0]
		if !strings.EqualFold(row.approver, e.ids.jordan.String()) || row.channel != "teams" {
			t.Errorf("the notification is to %s on %q, want Jordan Blake, %s, on teams", row.approver, row.channel, e.ids.jordan)
		}
		if !strings.EqualFold(str(card["notificationId"]), row.id) {
			t.Errorf("notificationId is %v, want the new notification row's id, %s", card["notificationId"], row.id)
		}
		if !strings.EqualFold(str(card["approvalId"]), o.ID.String()) {
			t.Errorf("approvalId is %v, want %s", card["approvalId"], o.ID)
		}

		identities := e.identities(t, e.ids.jordan)
		if seeded := issuerURL + " " + e.subjectOf(t, keyJordan); !slices.Contains(identities, seeded) {
			t.Fatalf("setup: Jordan Blake's identities %q don't include his seeded one, %q", identities, seeded)
		}
		var recipient []string
		entries, isList := card["recipient"].([]any)
		for _, entry := range entries {
			ref, _ := entry.(map[string]any)
			recipient = append(recipient, str(ref["issuer"])+" "+str(ref["subject"]))
		}
		if !isList || !slices.Equal(sorted(recipient), identities) {
			t.Errorf("recipient is %v, want Jordan Blake's seeded identity, %q", card["recipient"], identities)
		}

		if !refersTo(card["actor"], e.ids.intakeAgent, keyIntakeAgent) {
			t.Errorf("actor is %v, want the intake agent (%s, %s)", card["actor"], keyIntakeAgent, e.ids.intakeAgent)
		}
		if card["action"] != sceneAction {
			t.Errorf("action is %v, want %s", card["action"], sceneAction)
		}
		if !refersTo(card["resource"], e.ids.caseSystem, keyCaseSystem) {
			t.Errorf("resource is %v, want the case system (%s, %s)", card["resource"], keyCaseSystem, e.ids.caseSystem)
		}
		if !refersTo(card["rule"], e.ids.rule, keyRule) {
			t.Errorf("rule is %v, want %s (%s)", card["rule"], keyRule, e.ids.rule)
		}
		if card["reason"] != sceneReason {
			t.Errorf("reason is %v, want the approval's, %q", card["reason"], sceneReason)
		}
		wantInstant(t, "requestedAt", card["requestedAt"], o.RequestedAt)
		wantInstant(t, "expiresAt", card["expiresAt"], o.RequestedAt.Add(sceneExpires))
		// The whole link, from the notifier's PublicURL: the console's inbox.
		if inbox := card["inboxUrl"]; inbox != "https://auro.northwind.test/approvals" {
			t.Errorf("inboxUrl is %v, want https://auro.northwind.test/approvals, the notifier's PublicURL plus /approvals", inbox)
		}

		var sent, delivered, refsMatch bool
		var refs string
		err := e.db.Pool.QueryRow(t.Context(), `
			SELECT sent_at IS NOT NULL, delivered_at IS NOT NULL, refs = $2::text::jsonb, refs::text
			FROM approvals.notification WHERE id::text = $1`, row.id, `{"conversation": "c-1"}`,
		).Scan(&sent, &delivered, &refsMatch, &refs)
		if err != nil {
			t.Fatalf("read the notification: %v", err)
		}
		if !sent || !delivered {
			t.Errorf("the notification has sent_at set %v and delivered_at set %v, want both set", sent, delivered)
		}
		if !refsMatch {
			t.Errorf(`the notification's refs are %s, want {"conversation": "c-1"}`, refs)
		}
	})

	t.Run("a failed send is retried", func(t *testing.T) {
		e := newEnv(t)
		stub := newBotStub(t)
		n := e.notifier(t, e.service, stub)
		o := e.sceneFour(e.clock.Now())
		stub.script(o.ID, failedAnswer, deliveredAnswer)
		e.mustOpen(t, o)

		_ = e.tick(t, n) // the stub answers 500, which Once may or may not report
		if got := len(stub.requestsFor(o.ID)); got != 1 {
			t.Fatalf("after the first tick the stub has %d requests for the approval, want 1:\n%s", got, stub.describe())
		}
		e.clock.Advance(3 * time.Second)
		e.mustTick(t, n)

		got := stub.requestsFor(o.ID)
		if len(got) != 2 {
			t.Fatalf("the stub received %d requests for the approval, want 2:\n%s\nlog:\n%s", len(got), stub.describe(), e.log.tail())
		}
		first, second := str(got[0].card["notificationId"]), str(got[1].card["notificationId"])
		if first == "" || !strings.EqualFold(first, second) {
			t.Errorf("the two requests carry notificationId %q and %q, want the same one", first, second)
		}
		var rows, sent int
		err := e.db.Pool.QueryRow(t.Context(), `
			SELECT count(*), count(*) FILTER (WHERE sent_at IS NOT NULL)
			FROM approvals.notification WHERE approval_id = $1 AND approver_id = $2`,
			o.ID.String(), e.ids.jordan.String()).Scan(&rows, &sent)
		if err != nil {
			t.Fatalf("count the notifications: %v", err)
		}
		if rows != 1 || sent != 1 {
			t.Errorf("%d notification rows for Jordan on the approval, %d sent; want one, sent", rows, sent)
		}
	})

	t.Run("an approver the channel can't reach", func(t *testing.T) {
		e := newEnv(t)
		stub := newBotStub(t)
		n := e.notifier(t, e.service, stub)
		o := e.sceneFour(e.clock.Now())
		stub.script(o.ID, unreachableAnswer)
		e.mustOpen(t, o)

		e.mustTick(t, n)
		for range 10 {
			e.clock.Advance(time.Minute)
			e.mustTick(t, n)
		}

		if got := len(stub.requestsFor(o.ID)); got != 1 {
			t.Errorf("the stub received %d requests for the approval, want only the one:\n%s", got, stub.describe())
		}
		notification := e.onlyNotification(t, o.ID)
		var sent, undelivered bool
		err := e.db.Pool.QueryRow(t.Context(), `
			SELECT sent_at IS NOT NULL, delivered_at IS NULL FROM approvals.notification WHERE id = $1`,
			notification.String()).Scan(&sent, &undelivered)
		if err != nil {
			t.Fatalf("read the notification: %v", err)
		}
		if !sent || !undelivered {
			t.Errorf("sent_at set is %v and delivered_at null is %v, want both true", sent, undelivered)
		}
	})

	t.Run("decided before it was sent", func(t *testing.T) {
		e := newEnv(t)
		stub := newBotStub(t)
		n := e.notifier(t, e.service, stub)
		jordan := e.signIn(t, keyJordan, "approver")
		o := e.sceneFour(e.clock.Now())
		stub.script(o.ID, failedAnswer)
		e.mustOpen(t, o)

		_ = e.tick(t, n) // the stub answers 500
		if got := len(stub.requestsFor(o.ID)); got != 1 {
			t.Fatalf("setup: after the first tick the stub has %d requests for the approval, want 1:\n%s", got, stub.describe())
		}
		wantSummary(t, e.decide(t, "approve", o.ID, &jordan, map[string]any{}), o.ID, "approved", e.ids.jordan, keyJordan)
		for range 10 {
			e.clock.Advance(time.Minute)
			e.mustTick(t, n)
		}

		if got := len(stub.requestsFor(o.ID)); got != 1 {
			t.Errorf("the stub received %d requests for the approval, want no second request:\n%s", got, stub.describe())
		}
	})

	t.Run("no sender", func(t *testing.T) {
		e := newEnv(t)
		jordan := e.signIn(t, keyJordan, "approver")
		n := e.notifier(t, e.service, nil)
		id := e.openScene4(t)
		e.mustTick(t, n)

		if rows := e.notificationsOf(t, id); len(rows) != 0 {
			t.Errorf("a notifier without a Sender wrote %d notification rows for the approval, want none: %v", len(rows), rows)
		}
		wantSummary(t, e.decide(t, "approve", id, &jordan, map[string]any{}), id, "approved", e.ids.jordan, keyJordan)
	})

	t.Run("a card holds metadata only", func(t *testing.T) {
		const refCanary, findingCanary = "canary-ref-41", "canary-hmac-41"
		e := newEnv(t)
		stub := newBotStub(t)
		n := e.notifier(t, e.service, stub)

		o := e.sceneFour(e.clock.Now())
		err := e.open(t, o, true, pendingDecision(o,
			`{"correlation_id": "`+refCanary+`"}`,
			`{"arguments_hmac": "`+findingCanary+`"}`))
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		if count := countRows(t, e.db, `
			SELECT count(*) FROM decisions.decision
			WHERE id = $1 AND result = 'pending' AND approval_id = $2
			  AND refs ->> 'correlation_id' = $3 AND findings ->> 'arguments_hmac' = $4`,
			o.PendingDecisionID.String(), o.ID.String(), refCanary, findingCanary); count != 1 {
			t.Fatalf("setup: %d pending decisions carry the two canaries, want 1", count)
		}

		e.mustTick(t, n)
		got := stub.requestsFor(o.ID)
		if len(got) != 1 {
			t.Fatalf("the stub received %d requests for the approval, want 1:\n%s\nlog:\n%s", len(got), stub.describe(), e.log.tail())
		}
		body := string(got[0].body)
		for _, canary := range []string{refCanary, findingCanary} {
			if strings.Contains(body, canary) {
				t.Errorf("the card holds %s, from the pending decision:\n%s", canary, body)
			}
		}

		doc := openAPI(t)
		if names := propertyNames(t, doc, "ApprovalCard"); !slices.Equal(names, approvalCardFields) {
			t.Errorf("the contract's ApprovalCard has the fields %q, want design.md's %q", names, approvalCardFields)
		}
		if names := propertyNames(t, doc, "IdentityRef"); !slices.Equal(names, []string{"issuer", "subject"}) {
			t.Errorf("the contract's IdentityRef has the fields %q, want issuer and subject", names)
		}
		if extra := undeclaredKeys(doc, schemaRef("ApprovalCard"), got[0].card, "card"); len(extra) > 0 {
			t.Errorf("the card holds keys outside ApprovalCard's fields: %q\n%s", extra, body)
		}
	})
}

// pendingDecision is scene 4's pending decision row, as AURO-30 writes it
// beside Open in the same transaction, with refs and findings as given, in
// JSON.
func pendingDecision(o approvals.Opening, refs, findings string) func(context.Context, pgx.Tx) error {
	return func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO decisions.decision
			  (id, seq, "at", entry_point, kind, actor_id, identification, action, resource_id, result, reason,
			   reason_code, winning_rule_id, winning_policy_id, apply_id, approval_id, refs, findings)
			VALUES
			  ($1, nextval('decisions.decision_seq'), $2, 'hook', 'decision', $3, 'signed', 'write', $4, 'pending', $5,
			   'approval_required', $6, $7, $8, $9, $10::text::jsonb, $11::text::jsonb)`,
			o.PendingDecisionID.String(), o.RequestedAt, o.ActorID.String(), o.ResourceID.String(), o.Reason,
			o.RuleID.String(), o.PolicyID.String(), o.ApplyID.String(), o.ID.String(), refs, findings)
		return err
	}
}
