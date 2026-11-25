//go:build acceptance

package notifyrequester

import (
	"log/slog"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/approvals"
)

// requesterNoticeFields are RequesterNotice's fields, exactly as design.md writes
// the model, sorted.
var requesterNoticeFields = sorted([]string{
	"noticeId", "approvalId", "recipient", "status", "decidedBy", "decidedAt",
	"actor", "action", "resource", "retryExpiresAt",
})

// Requirement: The notifier tells the person while asking again still works.
// Each scenario has a database of its own, because a notifier keeps the lock for
// as long as it runs.
func TestTheNotifierTellsThePersonWhileAskingAgainStillWorks(t *testing.T) {
	t.Run("Maya is told", func(t *testing.T) {
		e := newEnv(t)
		stub := newBotStub(t, e.clock)
		n := e.notifier(t, e.service, stub)
		jordan := e.signIn(t, keyJordan, "approver")
		id := e.openMaya(t)

		// T is the decision's time, after the approval was requested.
		e.clock.Advance(time.Minute)
		at := e.clock.Now()
		e.approve(t, id, &jordan, "")
		e.mustTick(t, n)

		got := stub.atPath(pathNotice)
		if len(got) != 1 {
			t.Fatalf("the stub received %d requests at %s, want exactly 1:\n%s\nlog:\n%s",
				len(got), pathNotice, stub.describe(), e.log.tail())
		}
		req := got[0]
		if req.method != http.MethodPost {
			t.Errorf("the notice went as %s %s, want POST %s", req.method, req.path, pathNotice)
		}
		if req.authorization != "Bearer "+stub.token {
			t.Errorf("the request's Authorization is %q, want the notify token as a bearer token", req.authorization)
		}
		if mediaType, _, err := mime.ParseMediaType(req.contentType); err != nil || mediaType != "application/json" {
			t.Errorf("the request's Content-Type is %q, want application/json", req.contentType)
		}
		notice := req.json
		if notice == nil {
			t.Fatalf("the request's body is not a JSON object:\n%s", req.body)
		}

		row := e.onlyNotice(t, id)
		if !strings.EqualFold(str(notice["noticeId"]), row.id) {
			t.Errorf("noticeId is %v, want the notice row's id, %s", notice["noticeId"], row.id)
		}
		if !strings.EqualFold(str(notice["approvalId"]), id.String()) {
			t.Errorf("approvalId is %v, want %s", notice["approvalId"], id)
		}

		identities := e.identities(t, e.ids.maya)
		if seeded := issuerURL + " " + e.subjectOf(t, keyMaya); !slices.Contains(identities, seeded) {
			t.Fatalf("setup: Maya Chen's identities %q don't include her seeded one, %q", identities, seeded)
		}
		if recipient, ok := identityList(notice["recipient"]); !ok || !slices.Equal(sorted(recipient), identities) {
			t.Errorf("recipient is %v, want Maya Chen's seeded identity, %q", notice["recipient"], identities)
		}

		if notice["status"] != "approved" {
			t.Errorf("status is %v, want approved", notice["status"])
		}
		if !refersTo(notice["decidedBy"], e.ids.jordan, keyJordan) {
			t.Errorf("decidedBy is %v, want Jordan Blake (%s, %s)", notice["decidedBy"], keyJordan, e.ids.jordan)
		}
		wantInstant(t, "decidedAt", notice["decidedAt"], at)
		if !refersTo(notice["actor"], e.ids.applicantHelper, keyApplicantHelper) {
			t.Errorf("actor is %v, want the Applicant helper (%s, %s)", notice["actor"], keyApplicantHelper, e.ids.applicantHelper)
		}
		if notice["action"] != mayaAction {
			t.Errorf("action is %v, want %s", notice["action"], mayaAction)
		}
		if !refersTo(notice["resource"], e.ids.updateCase, keyUpdateCase) {
			t.Errorf("resource is %v, want %s (%s)", notice["resource"], keyUpdateCase, e.ids.updateCase)
		}
		wantInstant(t, "retryExpiresAt", notice["retryExpiresAt"], at.Add(retryWindow))

		row = e.onlyNotice(t, id)
		if row.channel == nil || *row.channel != "teams" {
			t.Errorf("the notice row's channel is %v, want teams", deref(row.channel))
		}
		if row.sentAt == nil || row.deliveredAt == nil {
			t.Errorf("the notice row has sent_at %v and delivered_at %v, want both set", row.sentAt, row.deliveredAt)
		}
		if match, refs := e.refsAre(t, row.id, `{"conversation": "c-163"}`); !match {
			t.Errorf(`the notice row's refs are %s, want {"conversation": "c-163"}`, refs)
		}
	})

	t.Run("a deny", func(t *testing.T) {
		e := newEnv(t)
		stub := newBotStub(t, e.clock)
		n := e.notifier(t, e.service, stub)
		jordan := e.signIn(t, keyJordan, "approver")
		id := e.openMaya(t)
		e.deny(t, id, &jordan, "")
		e.mustTick(t, n)

		got := stub.noticesFor(id)
		if len(got) != 1 {
			t.Fatalf("the stub received %d notice requests for the approval, want 1:\n%s\nlog:\n%s",
				len(got), stub.describe(), e.log.tail())
		}
		if status := got[0].json["status"]; status != "denied" {
			t.Errorf("status is %v, want denied", status)
		}
		if expiry, ok := got[0].json["retryExpiresAt"]; ok && expiry != nil {
			t.Errorf("the denied notice has retryExpiresAt %v, want none", expiry)
		}
	})

	t.Run("a failed send is retried", func(t *testing.T) {
		e := newEnv(t)
		stub := newBotStub(t, e.clock)
		n := e.notifier(t, e.service, stub)
		jordan := e.signIn(t, keyJordan, "approver")
		id := e.openMaya(t)
		stub.script(id, failedAnswer, toldAnswer)
		e.approve(t, id, &jordan, "")

		_ = e.tick(t, n) // the stub answers 500, which Once may or may not report
		if got := len(stub.noticesFor(id)); got != 1 {
			t.Fatalf("after the first tick the stub has %d notice requests for the approval, want 1:\n%s", got, stub.describe())
		}
		e.clock.Advance(3 * time.Second)
		e.mustTick(t, n)

		got := stub.noticesFor(id)
		if len(got) != 2 {
			t.Fatalf("the stub received %d notice requests for the approval, want 2:\n%s\nlog:\n%s",
				len(got), stub.describe(), e.log.tail())
		}
		first, second := str(got[0].json["noticeId"]), str(got[1].json["noticeId"])
		if first == "" || !strings.EqualFold(first, second) {
			t.Errorf("the two requests carry noticeId %q and %q, want the same one", first, second)
		}
		row := e.onlyNotice(t, id)
		if !strings.EqualFold(first, row.id) {
			t.Errorf("the requests carry noticeId %q, want the notice row's id, %s", first, row.id)
		}
		if row.sentAt == nil {
			t.Error("the notice row's sent_at is null, want it sent")
		}
	})

	t.Run("too late to ask again", func(t *testing.T) {
		e := newEnv(t)
		stub := newBotStub(t, e.clock)
		n := e.notifier(t, e.service, stub)
		jordan := e.signIn(t, keyJordan, "approver")
		id := e.openMaya(t)
		stub.script(id, failedAnswer)
		at := e.clock.Now()
		e.approve(t, id, &jordan, "")
		window := at.Add(retryWindow)

		// 24 ticks 40 seconds apart take the clock to T plus 16 minutes, and none
		// lands on T plus 15 minutes exactly.
		_ = e.tick(t, n)
		for range 24 {
			e.clock.Advance(40 * time.Second)
			_ = e.tick(t, n)
		}
		if got := len(stub.noticesFor(id)); got == 0 {
			t.Fatalf("setup: the stub received no notice request for the approval while the clock moved 16 minutes, "+
				"so none was answered 500:\n%s\nlog:\n%s", stub.describe(), e.log.tail())
		}
		stub.script(id, toldAnswer)
		_ = e.tick(t, n)

		for _, req := range stub.noticesFor(id) {
			if req.at.After(window) {
				t.Errorf("a notice request reached the stub at %s, after T plus 15 minutes, %s:\n%s",
					req.at.Format(time.RFC3339), window.Format(time.RFC3339), stub.describe())
			}
		}
		if row := e.onlyNotice(t, id); row.sentAt != nil {
			t.Errorf("the notice row's sent_at is %s, want null", row.sentAt)
		}
	})

	t.Run("already asked again", func(t *testing.T) {
		e := newEnv(t)
		stub := newBotStub(t, e.clock)
		n := e.notifier(t, e.service, stub)
		jordan := e.signIn(t, keyJordan, "approver")
		id := e.openMaya(t)
		e.approve(t, id, &jordan, "")
		e.clock.Advance(time.Second)
		e.useToken(t, id)
		e.mustTick(t, n)

		if got := stub.noticesFor(id); len(got) != 0 {
			t.Errorf("the stub received %d notice requests for the approval, want none:\n%s", len(got), stub.describe())
		}
		if row := e.onlyNotice(t, id); row.sentAt != nil {
			t.Errorf("the notice row's sent_at is %s, want null", row.sentAt)
		}
	})

	t.Run("a person the channel can't reach", func(t *testing.T) {
		e := newEnv(t)
		stub := newBotStub(t, e.clock)
		n := e.notifier(t, e.service, stub)
		jordan := e.signIn(t, keyJordan, "approver")
		id := e.openMaya(t)
		stub.script(id, unreachableAnswer)
		e.approve(t, id, &jordan, "")

		e.mustTick(t, n)
		for range 5 {
			e.clock.Advance(time.Minute)
			e.mustTick(t, n)
		}

		if got := len(stub.noticesFor(id)); got != 1 {
			t.Errorf("the stub received %d notice requests for the approval, want only the one:\n%s", got, stub.describe())
		}
		row := e.onlyNotice(t, id)
		if row.sentAt == nil || row.deliveredAt != nil {
			t.Errorf("the notice row has sent_at %v and delivered_at %v, want sent_at set and delivered_at null",
				row.sentAt, row.deliveredAt)
		}
	})

	t.Run("no teller", func(t *testing.T) {
		e := newEnv(t)
		stub := newBotStub(t, e.clock)
		n := e.notifier(t, e.service, stub)
		n.Teller = nil
		jordan := e.signIn(t, keyJordan, "approver")
		id := e.openMaya(t)
		e.approve(t, id, &jordan, "")
		e.mustTick(t, n)

		if got := stub.atPath(pathNotice); len(got) != 0 {
			t.Errorf("a notifier with a Sender and no Teller sent %d requests to %s, want none:\n%s",
				len(got), pathNotice, stub.describe())
		}
		if row := e.onlyNotice(t, id); row.sentAt != nil {
			t.Errorf("the notice row's sent_at is %s, want it unsent", row.sentAt)
		}
	})

	t.Run("a notice holds metadata only", func(t *testing.T) {
		const refCanary, findingCanary, noteCanary = "canary-ref-163", "canary-hmac-163", "canary-note-163"
		e := newEnv(t)
		stub := newBotStub(t, e.clock)
		n := e.notifier(t, e.service, stub)
		jordan := e.signIn(t, keyJordan, "approver")

		o := e.mayasOpening(e.clock.Now())
		e.open(t, o, mayasPendingDecision(o,
			`{"correlation_id": "`+refCanary+`"}`,
			`{"arguments_hmac": "`+findingCanary+`"}`))
		if count := countRows(t, e.db, `
			SELECT count(*) FROM decisions.decision
			WHERE id = $1 AND result = 'pending' AND approval_id = $2
			  AND refs ->> 'correlation_id' = $3 AND findings ->> 'arguments_hmac' = $4`,
			o.PendingDecisionID.String(), o.ID.String(), refCanary, findingCanary); count != 1 {
			t.Fatalf("setup: %d pending decisions carry the two canaries, want 1", count)
		}
		e.approve(t, o.ID, &jordan, noteCanary)
		if note := queryString(t, e.db, `SELECT coalesce(note, '') FROM approvals.approval WHERE id = $1`, o.ID.String()); note != noteCanary {
			t.Fatalf("setup: the approval's note is %q, want %q", note, noteCanary)
		}
		e.mustTick(t, n)

		got := stub.noticesFor(o.ID)
		if len(got) != 1 {
			t.Fatalf("the stub received %d notice requests for the approval, want 1:\n%s\nlog:\n%s",
				len(got), stub.describe(), e.log.tail())
		}
		body := string(got[0].body)
		for _, canary := range []string{refCanary, findingCanary, noteCanary} {
			if strings.Contains(body, canary) {
				t.Errorf("the notice holds %s:\n%s", canary, body)
			}
		}

		doc := openAPI(t)
		if names := propertyNames(t, doc, "RequesterNotice"); !slices.Equal(names, requesterNoticeFields) {
			t.Errorf("the contract's RequesterNotice has the fields %q, want design.md's %q", names, requesterNoticeFields)
		}
		if extra := undeclaredKeys(doc, schemaRef("RequesterNotice"), got[0].json, "notice"); len(extra) > 0 {
			t.Errorf("the notice holds keys outside RequesterNotice's fields: %q\n%s", extra, body)
		}
	})

	t.Run("one replica tells", func(t *testing.T) {
		e := newEnv(t)
		stub := newBotStub(t, e.clock)
		// Two replicas: each its own Service, pools and Notifier, on one database
		// and one bot.
		replicas := []struct {
			name string
			n    *approvals.Notifier
		}{
			{"the first notifier", e.notifier(t, approvals.NewService(e.newPool(t), e.clock.Now), stub)},
			{"the second notifier", e.notifier(t, approvals.NewService(e.newPool(t), e.clock.Now), stub)},
		}
		jordan := e.signIn(t, keyJordan, "approver")
		id := e.openMaya(t)
		e.approve(t, id, &jordan, "")

		for round := 1; round <= 2; round++ {
			for _, r := range replicas {
				if _, err := r.n.Once(t.Context()); err != nil {
					t.Fatalf("%s's tick %d failed: %v\nlog:\n%s", r.name, round, err, e.log.tail())
				}
			}
		}

		if got := len(stub.noticesFor(id)); got != 1 {
			t.Errorf("the stub received %d notice requests for the approval, want exactly 1:\n%s", got, stub.describe())
		}
	})

	t.Run("the logs", func(t *testing.T) {
		const note = "canary-note-163"
		e := newEnv(t)
		stub := newBotStub(t, e.clock)
		capture := &lockedBuffer{}
		n := e.notifier(t, e.service, stub)
		n.Logger = slog.New(slog.NewJSONHandler(capture, &slog.HandlerOptions{Level: slog.LevelDebug}))
		jordan := e.signIn(t, keyJordan, "approver")

		// "Maya is told", with Jordan's note on the approve, so the capture has a
		// note it could leak.
		told := e.openMaya(t)
		e.approve(t, told, &jordan, note)
		e.mustTick(t, n)
		if got := len(stub.noticesFor(told)); got != 1 {
			t.Fatalf("setup: \"Maya is told\" sent %d notice requests, want 1:\n%s\nlog:\n%s",
				got, stub.describe(), capture.String())
		}

		// "a failed send is retried".
		retried := e.openMaya(t)
		stub.script(retried, failedAnswer, toldAnswer)
		e.approve(t, retried, &jordan, "")
		_ = e.tick(t, n)
		e.clock.Advance(3 * time.Second)
		e.mustTick(t, n)
		if got := len(stub.noticesFor(retried)); got != 2 {
			t.Fatalf("setup: \"a failed send is retried\" sent %d notice requests, want 2:\n%s\nlog:\n%s",
				got, stub.describe(), capture.String())
		}

		toldNotice, retriedNotice := e.onlyNotice(t, told).id, e.onlyNotice(t, retried).id
		for _, c := range []struct {
			what     string
			notice   string
			approval uuid.UUID
		}{
			{"\"Maya is told\"'s notice", toldNotice, told},
			{"\"a failed send is retried\"'s notice", retriedNotice, retried},
		} {
			lines := linesHolding(capture.events("approvals.told"), c.notice)
			if len(lines) != 1 {
				t.Errorf("%d approvals.told lines hold %s, %s, want exactly 1:\n%s", len(lines), c.what, c.notice, capture.String())
				continue
			}
			if !holdsID(lines[0], c.approval.String()) {
				t.Errorf("the approvals.told line of %s doesn't hold the approval id %s: %v", c.what, c.approval, lines[0])
			}
			if delivered, ok := lines[0]["delivered"]; !ok || delivered != true {
				t.Errorf("the approvals.told line of %s has delivered %v, want true: %v", c.what, delivered, lines[0])
			}
		}

		failed := capture.events("approvals.tell_failed")
		if lines := linesHolding(failed, retriedNotice); len(lines) != 1 {
			t.Errorf("%d approvals.tell_failed lines hold \"a failed send is retried\"'s notice, want exactly 1:\n%s",
				len(lines), capture.String())
		} else if !holdsStatus(lines[0], http.StatusInternalServerError) {
			t.Errorf("the approvals.tell_failed line doesn't hold status 500: %v", lines[0])
		}
		if lines := linesHolding(failed, toldNotice); len(lines) != 0 {
			t.Errorf("%d approvals.tell_failed lines hold \"Maya is told\"'s notice, want none: %v", len(lines), lines)
		}

		mayaName := queryString(t, e.db, `SELECT coalesce(display_name, '') FROM registry.principal WHERE id = $1`, e.ids.maya.String())
		if mayaName == "" {
			t.Fatal("setup: Maya Chen's principal has no display_name to look for")
		}
		secrets := map[string]string{
			"Maya's name":      mayaName,
			"the note":         note,
			"the notify token": stub.token,
		}
		for _, subject := range allStrings(t, e.db, `
			SELECT subject FROM registry.principal_identity WHERE principal_id = $1`, e.ids.maya.String()) {
			secrets["Maya's subject "+subject] = subject
		}
		out := capture.String()
		for what, value := range secrets {
			if strings.Contains(out, value) {
				t.Errorf("the notifier's log holds %s (%s)", what, value)
			}
		}
	})
}

// identityList is a recipient list as "issuer subject" strings, and whether it
// is a list at all.
func identityList(v any) ([]string, bool) {
	entries, ok := v.([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, 0, len(entries))
	for _, entry := range entries {
		ref, _ := entry.(map[string]any)
		out = append(out, str(ref["issuer"])+" "+str(ref["subject"]))
	}
	return out, true
}

// deref is *s, or "null" for nil.
func deref(s *string) string {
	if s == nil {
		return "null"
	}
	return strconv.Quote(*s)
}

// linesHolding are the log lines that hold id as a value, at any depth.
func linesHolding(lines []map[string]any, id string) []map[string]any {
	var out []map[string]any
	for _, line := range lines {
		if holdsID(line, id) {
			out = append(out, line)
		}
	}
	return out
}

// holdsID reports whether a log line holds id, in any case, as a value at any
// depth.
func holdsID(line map[string]any, id string) bool {
	return holds(line, func(v any) bool {
		s, ok := v.(string)
		return ok && strings.EqualFold(s, id)
	})
}

// holdsStatus reports whether a log line holds an HTTP status as a value at any
// depth, as a number or its text.
func holdsStatus(line map[string]any, status int) bool {
	return holds(line, func(v any) bool {
		switch x := v.(type) {
		case float64:
			return x == float64(status)
		case string:
			return x == strconv.Itoa(status)
		}
		return false
	})
}

// holds reports whether v, or any value inside it, matches.
func holds(v any, match func(any) bool) bool {
	if match(v) {
		return true
	}
	switch x := v.(type) {
	case map[string]any:
		for _, value := range x {
			if holds(value, match) {
				return true
			}
		}
	case []any:
		for _, value := range x {
			if holds(value, match) {
				return true
			}
		}
	}
	return false
}
