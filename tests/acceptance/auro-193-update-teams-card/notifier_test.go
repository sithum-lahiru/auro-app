//go:build acceptance

package updatecard

import (
	"fmt"
	"mime"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// cardUpdateFields are CardUpdate's fields, exactly as design.md writes the
// model, sorted.
var cardUpdateFields = sorted([]string{
	"notificationId", "approvalId", "refs", "status", "decidedBy", "decidedAt",
	"actor", "onBehalfOf", "action", "resource", "rule",
})

// Requirement: The notifier updates each card once its approval closes. Each
// scenario has a database of its own, because a notifier keeps the lock for as
// long as it runs. "An updater with no sender" is marked "(unit test)", so it
// isn't here.
//
// Where a scenario counts every request at /api/update-card, it relies on
// design.md: the seed's notifications all have empty refs, so none is ever
// updated, and the seed's own approvals don't close while a scenario runs.
func TestTheNotifierUpdatesEachCardOnceItsApprovalCloses(t *testing.T) {
	t.Run("approved in the console", func(t *testing.T) {
		e := newEnv(t)
		stub := newBotStub(t, e.clock)
		n := e.notifier(t, stub)
		jordan := e.signIn(t, keyJordan, "approver")
		approval, notification := e.jordansCard(t, n, stub)

		// T is the decision's time, a minute after the card was sent.
		e.clock.Advance(time.Minute)
		at := e.clock.Now()
		e.approve(t, approval, &jordan, "")
		e.mustTick(t, n)

		got := stub.atPath(pathUpdate)
		if len(got) != 1 {
			t.Fatalf("the stub received %d requests at %s, want exactly 1:\n%s\nlog:\n%s",
				len(got), pathUpdate, stub.describe(), e.log.tail())
		}
		update := wantUpdateRequest(t, stub, got[0])
		if !strings.EqualFold(str(update["notificationId"]), notification.String()) {
			t.Errorf("notificationId is %v, want Jordan's notification's id, %s", update["notificationId"], notification)
		}
		if !strings.EqualFold(str(update["approvalId"]), approval.String()) {
			t.Errorf("approvalId is %v, want %s", update["approvalId"], approval)
		}
		wantStubRefs(t, update["refs"])
		if update["status"] != "approved" {
			t.Errorf("status is %v, want approved", update["status"])
		}
		e.wantJordan(t, "decidedBy", update["decidedBy"])
		wantInstant(t, "decidedAt", update["decidedAt"], at)
		e.wantSceneFour(t, update)

		if row := e.notificationOf(t, approval, e.ids.jordan); row.updateSentAt == nil {
			t.Error("Jordan's notification row has update_sent_at null, want it set")
		}
	})

	t.Run("denied in the console", func(t *testing.T) {
		e := newEnv(t)
		stub := newBotStub(t, e.clock)
		n := e.notifier(t, stub)
		jordan := e.signIn(t, keyJordan, "approver")
		approval, _ := e.jordansCard(t, n, stub)

		e.deny(t, approval, &jordan, "")
		e.mustTick(t, n)

		update := onlyUpdate(t, e, stub, approval)
		if update["status"] != "denied" {
			t.Errorf("status is %v, want denied", update["status"])
		}
		e.wantJordan(t, "decidedBy", update["decidedBy"])
	})

	t.Run("expired", func(t *testing.T) {
		e := newEnv(t)
		stub := newBotStub(t, e.clock)
		n := e.notifier(t, stub)
		approval, _ := e.jordansCard(t, n, stub)

		// Past its expires_at, and well inside UpdateWithin of it.
		e.clock.Set(e.expiresAt(t, approval).Add(time.Second))
		e.mustTick(t, n)

		if status := e.statusOf(t, approval); status != "expired" {
			t.Errorf("the approval is %s, want expired", status)
		}
		update := onlyUpdate(t, e, stub, approval)
		if update["status"] != "expired" {
			t.Errorf("status is %v, want expired", update["status"])
		}
		wantAbsent(t, update, "decidedBy", "decidedAt")
	})

	t.Run("decided on the card", func(t *testing.T) {
		e := newEnv(t)
		stub := newBotStub(t, e.clock)
		n := e.notifier(t, stub)
		approval, notification := e.jordansCard(t, n, stub)

		wantSummary(t, e.press(t, "approve", notification), approval, "approved", e.ids.jordan, keyJordan)
		// Ten more ticks, a notifier's Every apart.
		for range 10 {
			e.clock.Advance(3 * time.Second)
			e.mustTick(t, n)
		}

		got := stub.atPath(pathUpdate)
		if len(got) != 1 {
			t.Fatalf("the stub received %d update requests, want exactly 1:\n%s\nlog:\n%s",
				len(got), stub.describe(), e.log.tail())
		}
		update := wantUpdateRequest(t, stub, got[0])
		if !strings.EqualFold(str(update["notificationId"]), notification.String()) {
			t.Errorf("the update is for notification %v, want Jordan's, %s", update["notificationId"], notification)
		}
		if update["status"] != "approved" {
			t.Errorf("status is %v, want approved", update["status"])
		}
		e.wantJordan(t, "decidedBy", update["decidedBy"])

		row := e.notificationOf(t, approval, e.ids.jordan)
		if row.respondedAt == nil {
			t.Error("Jordan's notification row has responded_at null, want the press recorded")
		}
		if row.updateSentAt == nil {
			t.Error("Jordan's notification row has update_sent_at null, want it set")
		}
	})

	t.Run("a second approver", func(t *testing.T) {
		e := newEnv(t)
		stub := newBotStub(t, e.clock)
		n := e.notifier(t, stub)
		e.joinGroup(t, keyMaya, gateApprovers)

		o := e.sceneFour(e.clock.Now())
		jordans := e.sendCard(t, n, stub, o, true)
		if pool, want := e.approvers(t, o.ID), sorted([]string{e.ids.jordan.String(), e.ids.maya.String()}); !slices.Equal(pool, want) {
			t.Fatalf("setup: approval %s's pool is %q, want Jordan Blake and Maya Chen, %q", o.ID, pool, want)
		}
		mayas := e.notificationOf(t, o.ID, e.ids.maya)
		if mayas.deliveredAt == nil {
			t.Fatalf("setup: Maya Chen's card wasn't delivered in the same tick as Jordan's\n%s", stub.describe())
		}

		wantSummary(t, e.press(t, "approve", jordans), o.ID, "approved", e.ids.jordan, keyJordan)
		e.mustTick(t, n)

		got := stub.atPath(pathUpdate)
		if len(got) != 2 {
			t.Fatalf("the stub received %d update requests, want exactly 2:\n%s\nlog:\n%s",
				len(got), stub.describe(), e.log.tail())
		}
		var ids []string
		for _, req := range got {
			update := wantUpdateRequest(t, stub, req)
			id := strings.ToLower(str(update["notificationId"]))
			ids = append(ids, id)
			if update["status"] != "approved" {
				t.Errorf("the update for notification %s has status %v, want approved", id, update["status"])
			}
			e.wantJordan(t, "the decidedBy of the update for notification "+id, update["decidedBy"])
		}
		if want := sorted([]string{jordans.String(), strings.ToLower(mayas.id)}); !slices.Equal(sorted(ids), want) {
			t.Errorf("the updates are for notifications %q, want one for Jordan's and one for Maya's, %q", sorted(ids), want)
		}
	})

	t.Run("a card that was never delivered", func(t *testing.T) {
		e := newEnv(t)
		stub := newBotStub(t, e.clock)
		n := e.notifier(t, stub)
		jordan := e.signIn(t, keyJordan, "approver")

		o := e.sceneFour(e.clock.Now())
		stub.script(pathCard, o.ID, unreachableAnswer)
		e.sendCard(t, n, stub, o, false)
		e.approve(t, o.ID, &jordan, "")
		e.mustTick(t, n)

		if got := stub.atPath(pathUpdate); len(got) != 0 {
			t.Errorf("the stub received %d update requests, want none:\n%s", len(got), stub.describe())
		}
	})

	t.Run("no updater", func(t *testing.T) {
		e := newEnv(t)
		stub := newBotStub(t, e.clock)
		n := e.notifier(t, stub)
		n.Updater = nil
		jordan := e.signIn(t, keyJordan, "approver")

		approval, _ := e.jordansCard(t, n, stub)
		e.approve(t, approval, &jordan, "")
		e.mustTick(t, n)

		if got := stub.atPath(pathUpdate); len(got) != 0 {
			t.Errorf("a notifier with a Sender and a Teller and no Updater sent %d requests to %s, want none:\n%s",
				len(got), pathUpdate, stub.describe())
		}
		if row := e.notificationOf(t, approval, e.ids.jordan); row.updateSentAt != nil {
			t.Errorf("Jordan's notification row has update_sent_at %s, want null", row.updateSentAt)
		}
	})

	t.Run("an update holds metadata only", func(t *testing.T) {
		const refCanary, findingCanary, noteCanary = "canary-ref-193", "canary-hmac-193", "canary-note-193"
		e := newEnv(t)
		stub := newBotStub(t, e.clock)
		n := e.notifier(t, stub)
		jordan := e.signIn(t, keyJordan, "approver")

		o := e.sceneFour(e.clock.Now())
		notification := e.sendCard(t, n, stub, o, true, pendingDecision(o,
			`{"correlation_id": "`+refCanary+`"}`,
			`{"arguments_hmac": "`+findingCanary+`"}`))
		if count := countRows(t, e.db, `
			SELECT count(*) FROM decisions.decision
			WHERE id = $1::uuid AND result = 'pending' AND approval_id = $2::uuid
			  AND refs ->> 'correlation_id' = $3::text AND findings ->> 'arguments_hmac' = $4::text`,
			o.PendingDecisionID.String(), o.ID.String(), refCanary, findingCanary); count != 1 {
			t.Fatalf("setup: %d pending decisions carry the two canaries, want 1", count)
		}
		e.deny(t, o.ID, &jordan, noteCanary)
		if note := queryString(t, e.db, `
			SELECT coalesce(note, '') FROM approvals.approval WHERE id = $1::uuid`, o.ID.String()); note != noteCanary {
			t.Fatalf("setup: the approval's note is %q, want %q", note, noteCanary)
		}
		e.mustTick(t, n)

		got := stub.updatesFor(o.ID)
		if len(got) != 1 {
			t.Fatalf("the stub received %d update requests for the approval, want 1:\n%s\nlog:\n%s",
				len(got), stub.describe(), e.log.tail())
		}
		update := wantUpdateRequest(t, stub, got[0])
		body := string(got[0].body)
		for _, canary := range []string{refCanary, findingCanary, noteCanary} {
			if strings.Contains(body, canary) {
				t.Errorf("the update holds %s:\n%s", canary, body)
			}
		}
		// The pending reason, anywhere but the rule's own line: CardUpdate carries
		// the rule, and a rule's description may say what the reason says.
		values := map[string]string{}
		stringsAt(update, "update", values)
		for path, value := range values {
			if path != "update.rule.description" && strings.Contains(value, sceneReason) {
				t.Errorf("the update's %s holds the pending reason, %q:\n%s", path, sceneReason, body)
			}
		}

		doc := openAPI(t)
		if names := propertyNames(t, doc, "CardUpdate"); !slices.Equal(names, cardUpdateFields) {
			t.Errorf("the contract's CardUpdate has the fields %q, want design.md's %q", names, cardUpdateFields)
		}
		if extra := undeclaredKeys(doc, schemaRef("CardUpdate"), update, "update"); len(extra) > 0 {
			t.Errorf("the update holds keys outside CardUpdate's fields: %q\n%s", extra, body)
		}

		// The capture both handlers and the notifier log to.
		out := e.log.String()
		for what, value := range map[string]string{
			"the note":         noteCanary,
			"Jordan's subject": e.subjectOf(t, keyJordan),
		} {
			if strings.Contains(out, value) {
				t.Errorf("the log holds %s (%s)", what, value)
			}
		}
		lines := linesHolding(e.log.events("approvals.card_updated"), notification.String())
		if len(lines) != 1 {
			t.Errorf("%d approvals.card_updated lines hold Jordan's notification id, %s, want exactly 1:\n%s",
				len(lines), notification, e.log.tail())
			return
		}
		if !holdsID(lines[0], o.ID.String()) {
			t.Errorf("the approvals.card_updated line doesn't hold the approval id %s: %v", o.ID, lines[0])
		}
		if delivered, ok := lines[0]["delivered"]; !ok || delivered != true {
			t.Errorf("the approvals.card_updated line has delivered %v, want true: %v", delivered, lines[0])
		}
	})
}

// wantUpdateRequest wants req to be an update as teamsbot.Client sends one: a
// POST of JSON with the stub's notify token as its bearer token. It returns the
// CardUpdate.
func wantUpdateRequest(t *testing.T, stub *botStub, req botRequest) map[string]any {
	t.Helper()
	if req.method != http.MethodPost {
		t.Errorf("the update went as %s %s, want POST %s", req.method, req.path, pathUpdate)
	}
	if req.authorization != "Bearer "+stub.token {
		t.Errorf("the update's Authorization is %q, want the notify token as a bearer token", req.authorization)
	}
	if mediaType, _, err := mime.ParseMediaType(req.contentType); err != nil || mediaType != "application/json" {
		t.Errorf("the update's Content-Type is %q, want application/json", req.contentType)
	}
	if req.json == nil {
		t.Fatalf("the update's body is not a JSON object:\n%s", req.body)
	}
	return req.json
}

// onlyUpdate is the one update the stub received for the approval, failing the
// test unless there is exactly one.
func onlyUpdate(t *testing.T, e *env, stub *botStub, approval uuid.UUID) map[string]any {
	t.Helper()
	got := stub.updatesFor(approval)
	if len(got) != 1 {
		t.Fatalf("the stub received %d update requests for approval %s, want exactly 1:\n%s\nlog:\n%s",
			len(got), approval, stub.describe(), e.log.tail())
	}
	return wantUpdateRequest(t, stub, got[0])
}

// wantStubRefs wants v to be the refs the stub gave Jordan's card, exactly.
func wantStubRefs(t *testing.T, v any) {
	t.Helper()
	want := map[string]any{"conversation": "c-193", "activity": "a-193"}
	if !reflect.DeepEqual(v, want) {
		t.Errorf("refs is %v, want the card's, %s", v, stubRefs)
	}
}

// wantJordan wants v to be a PrincipalRef to Jordan Blake: his id, and the name
// the seed gives him, which the card shows.
func (e *env) wantJordan(t *testing.T, what string, v any) {
	t.Helper()
	ref, _ := v.(map[string]any)
	if !refersTo(v, e.ids.jordan, keyJordan) || ref == nil || ref["displayName"] != e.ids.jordanName {
		t.Errorf("%s is %v, want Jordan Blake: id %s and displayName %q", what, v, e.ids.jordan, e.ids.jordanName)
	}
}

// wantSceneFour wants an update to name what scene 4's card named: the intake
// agent, write, the case system and case-writes-need-approval.
func (e *env) wantSceneFour(t *testing.T, update map[string]any) {
	t.Helper()
	if !refersTo(update["actor"], e.ids.intakeAgent, keyIntakeAgent) {
		t.Errorf("actor is %v, want the intake agent (%s, %s)", update["actor"], keyIntakeAgent, e.ids.intakeAgent)
	}
	if update["action"] != sceneAction {
		t.Errorf("action is %v, want %s", update["action"], sceneAction)
	}
	if !refersTo(update["resource"], e.ids.caseSystem, keyCaseSystem) {
		t.Errorf("resource is %v, want the case system (%s, %s)", update["resource"], keyCaseSystem, e.ids.caseSystem)
	}
	if !refersTo(update["rule"], e.ids.writesRule, keyWritesGate) {
		t.Errorf("rule is %v, want %s (%s)", update["rule"], keyWritesGate, e.ids.writesRule)
	}
}

// wantAbsent wants each key absent from body, or null.
func wantAbsent(t *testing.T, body map[string]any, keys ...string) {
	t.Helper()
	for _, key := range keys {
		if v, ok := body[key]; ok && v != nil {
			t.Errorf("%s is %v, want none", key, v)
		}
	}
}

// stringsAt collects every string in v, at any depth, by its path from path.
func stringsAt(v any, path string, out map[string]string) {
	switch x := v.(type) {
	case string:
		out[path] = x
	case map[string]any:
		for key, value := range x {
			stringsAt(value, path+"."+key, out)
		}
	case []any:
		for i, value := range x {
			stringsAt(value, fmt.Sprintf("%s[%d]", path, i), out)
		}
	}
}
