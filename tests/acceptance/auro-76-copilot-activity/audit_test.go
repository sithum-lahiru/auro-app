//go:build acceptance

package copilotactivity

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
)

// Requirement: The audit confirms, matches or stands alone.
//
// Each scenario has a person of its own, and an hour of its own, so no other
// scenario's rows are candidates for its person-and-time match.
func TestTheAuditConfirmsMatchesOrStandsAlone(t *testing.T) {
	e := newEnv(t, nil)
	s := e.serve(t)

	maya := newPerson("maya")
	confirmedAudit := prompt("nw-thread-1", "nw-msg-1", maya, at(0), atRead("a1b2", labelPI))

	matchedBy := newPerson("matched")
	matchedAudit := prompt("nw-thread-9", "nw-msg-9", matchedBy, at(time.Hour+90*time.Second), atRead("b2c3", labelPI))

	noMatch := prompt("nw-thread-20", "nw-msg-20", newPerson("alone"), at(6*time.Hour), atRead("f6a7", labelPI))

	t.Run("confirmed by ids", func(t *testing.T) {
		s.results(t, s.export(t, prompt("nw-thread-1", "nw-msg-1", maya, at(0), atCheck("a1b2", labelPI))), 1)
		exported := e.mustInteraction(t, tenant, "nw-thread-1", "nw-msg-1")
		if exported.status != "provisional" || exported.provisionalID == "" {
			t.Fatalf("arranging: the export left the row %q with provisional %q", exported.status, exported.provisionalID)
		}

		mark := e.authz.mark()
		got := s.results(t, s.audit(t, confirmedAudit), 1)[0]
		if got.Status != "confirmed" {
			t.Errorf("the result's status is %q, want confirmed", got.Status)
		}
		row := e.mustInteraction(t, tenant, "nw-thread-1", "nw-msg-1")
		if row.matchMethod != "ids" {
			t.Errorf("match_method is %q, want ids", row.matchMethod)
		}
		if !row.confirmedAt {
			t.Error("confirmed_at isn't set")
		}
		if row.confirmedID == "" {
			t.Error("confirmed_decision_id isn't set")
		}

		calls := e.authz.since(mark)
		if len(calls) != 1 {
			t.Fatalf("the fake Authorizer received %d requests, want 1", len(calls))
		}
		req := calls[0].req
		if got := req.GetSupersedesId(); got == "" || got != row.provisionalID {
			t.Errorf("supersedes_id is %q, want provisional_decision_id %q", got, row.provisionalID)
		}
		if got := labelsOf(req); !slices.Contains(got, labelOf(tenant, labelPI)) {
			t.Errorf("the labels are %q, want %s among them", got, labelOf(tenant, labelPI))
		}
		if row.confirmedID != calls[0].decisionID {
			t.Errorf("confirmed_decision_id is %q, want the decision the request got, %q", row.confirmedID, calls[0].decisionID)
		}
	})

	t.Run("matched by person and time", func(t *testing.T) {
		s.results(t, s.export(t, prompt("nw-thread-8", "nw-msg-8", matchedBy, at(time.Hour), atCheck("b2c3", labelPI))), 1)
		earlier := e.mustInteraction(t, tenant, "nw-thread-8", "nw-msg-8")
		if earlier.status != "provisional" || earlier.provisionalID == "" {
			t.Fatalf("arranging: the export left the row %q with provisional %q", earlier.status, earlier.provisionalID)
		}

		mark := e.authz.mark()
		s.results(t, s.audit(t, matchedAudit), 1)
		calls := e.authz.since(mark)
		if len(calls) != 1 {
			t.Fatalf("the fake Authorizer received %d requests, want 1", len(calls))
		}
		call := calls[0]
		if got := call.req.GetSupersedesId(); got != earlier.provisionalID {
			t.Errorf("supersedes_id is %q, want the provisional row's provisional_decision_id %q", got, earlier.provisionalID)
		}

		audit := e.mustInteraction(t, tenant, "nw-thread-9", "nw-msg-9")
		if audit.status != "unverified" || audit.matchMethod != "user_time" {
			t.Errorf("the audit's row is %q by %q, want unverified by user_time", audit.status, audit.matchMethod)
		}
		if audit.confirmedID == "" || audit.confirmedID != call.decisionID {
			t.Errorf("the audit's row has confirmed_decision_id %q, want the new decision %q", audit.confirmedID, call.decisionID)
		}
		if got := call.req.GetInteractionId(); got != audit.id {
			t.Errorf("interaction_id is %q, want the audit's row %q", got, audit.id)
		}

		after := e.mustInteraction(t, tenant, "nw-thread-8", "nw-msg-8")
		if after.status != "unverified" || after.matchMethod != "user_time" {
			t.Errorf("the provisional row is now %q by %q, want unverified by user_time", after.status, after.matchMethod)
		}
		if after.confirmedID != audit.confirmedID {
			t.Errorf("the provisional row has confirmed_decision_id %q, want the audit row's %q", after.confirmedID, audit.confirmedID)
		}
	})

	t.Run("two candidates", func(t *testing.T) {
		who := newPerson("two")
		when := 2 * time.Hour
		s.results(t, s.export(t,
			prompt("nw-thread-12", "nw-msg-12", who, at(when-30*time.Second), atCheck("c3d4", labelPI)),
			prompt("nw-thread-13", "nw-msg-13", who, at(when-90*time.Second), atCheck("d4e5", labelPI)),
		), 2)
		near := e.mustInteraction(t, tenant, "nw-thread-12", "nw-msg-12")
		far := e.mustInteraction(t, tenant, "nw-thread-13", "nw-msg-13")
		if near.provisionalID == "" || far.provisionalID == "" {
			t.Fatal("arranging: the export left a candidate without a provisional decision")
		}

		mark := e.authz.mark()
		s.results(t, s.audit(t, prompt("nw-thread-14", "nw-msg-14", who, at(when), atRead("c3d4", labelPI))), 1)
		calls := e.authz.since(mark)
		if len(calls) != 1 {
			t.Fatalf("the fake Authorizer received %d requests, want 1", len(calls))
		}
		if got := calls[0].req.GetSupersedesId(); got != near.provisionalID {
			t.Errorf("supersedes_id is %q, want the 30-second row's %q (the 90-second row's is %q)",
				got, near.provisionalID, far.provisionalID)
		}
		if got := e.mustInteraction(t, tenant, "nw-thread-12", "nw-msg-12"); got.status != "unverified" {
			t.Errorf("the 30-second row is %q, want unverified", got.status)
		}
		got := e.mustInteraction(t, tenant, "nw-thread-13", "nw-msg-13")
		if got.status != "provisional" || got.confirmedID != "" {
			t.Errorf("the 90-second row is %q with confirmed_decision_id %q, want still provisional with none",
				got.status, got.confirmedID)
		}
	})

	t.Run("a tie", func(t *testing.T) {
		who := newPerson("tie")
		when := 3 * time.Hour
		s.results(t, s.export(t,
			prompt("nw-thread-15", "nw-msg-15", who, at(when-60*time.Second), atCheck("e5f6", labelPI)),
			prompt("nw-thread-16", "nw-msg-16", who, at(when+60*time.Second), atCheck("f6a7", labelPI)),
		), 2)
		earlier := e.mustInteraction(t, tenant, "nw-thread-15", "nw-msg-15")
		later := e.mustInteraction(t, tenant, "nw-thread-16", "nw-msg-16")
		if earlier.provisionalID == "" || later.provisionalID == "" {
			t.Fatal("arranging: the export left a candidate without a provisional decision")
		}
		rowsBefore := []string{e.interactionJSON(t, earlier.id), e.interactionJSON(t, later.id)}

		mark := e.authz.mark()
		s.results(t, s.audit(t, prompt("nw-thread-17", "nw-msg-17", who, at(when), atRead("e5f6", labelPI))), 1)
		audit := e.mustInteraction(t, tenant, "nw-thread-17", "nw-msg-17")
		if audit.status != "unmatched" || audit.matchMethod != "none" {
			t.Errorf("the audit's row is %q by %q, want unmatched by none", audit.status, audit.matchMethod)
		}
		calls := e.authz.since(mark)
		if len(calls) != 1 {
			t.Fatalf("the fake Authorizer received %d requests, want 1", len(calls))
		}
		if got := calls[0].req.GetSupersedesId(); got != "" {
			t.Errorf("supersedes_id is %q, want none", got)
		}
		rowsAfter := []string{e.interactionJSON(t, earlier.id), e.interactionJSON(t, later.id)}
		if !slices.Equal(rowsAfter, rowsBefore) {
			t.Errorf("the provisional rows changed:\nbefore %q\n after %q", rowsBefore, rowsAfter)
		}
	})

	t.Run("an audit with no person", func(t *testing.T) {
		who := newPerson("nobody")
		when := 4 * time.Hour
		s.results(t, s.export(t, prompt("nw-thread-18", "nw-msg-18", who, at(when-30*time.Second), atCheck("a8b9", labelPI))), 1)
		provisional := e.mustInteraction(t, tenant, "nw-thread-18", "nw-msg-18")
		if provisional.provisionalID == "" {
			t.Fatal("arranging: the export left the row without a provisional decision")
		}
		rowBefore := e.interactionJSON(t, provisional.id)

		mark := e.authz.mark()
		s.results(t, s.audit(t, prompt("nw-thread-19", "nw-msg-19", nil, at(when), atRead("a8b9", labelPI))), 1)
		if audit := e.mustInteraction(t, tenant, "nw-thread-19", "nw-msg-19"); audit.status != "unmatched" {
			t.Errorf("the audit's row is %q, want unmatched", audit.status)
		}
		calls := e.authz.since(mark)
		if len(calls) != 1 {
			t.Fatalf("the fake Authorizer received %d requests, want 1", len(calls))
		}
		if got := calls[0].req.GetSupersedesId(); got != "" {
			t.Errorf("supersedes_id is %q, want none", got)
		}
		if got := e.interactionJSON(t, provisional.id); got != rowBefore {
			t.Errorf("the provisional row changed:\nbefore %s\n after %s", rowBefore, got)
		}
	})

	t.Run("person and time, the audit again", func(t *testing.T) {
		earlier := e.mustInteraction(t, tenant, "nw-thread-8", "nw-msg-8")
		audit := e.mustInteraction(t, tenant, "nw-thread-9", "nw-msg-9")
		if audit.confirmedID == "" {
			t.Fatal("this scenario follows \"matched by person and time\", which left nw-msg-9 undecided")
		}
		rowsBefore := []string{e.interactionJSON(t, earlier.id), e.interactionJSON(t, audit.id)}
		count := e.interactionCount(t)

		mark := e.authz.mark()
		wantStatus(t, s.audit(t, matchedAudit), http.StatusOK)
		if calls := e.authz.since(mark); len(calls) != 0 {
			t.Errorf("the fake Authorizer received %d requests, want none", len(calls))
		}
		if got := e.interactionCount(t); got != count {
			t.Errorf("connect.interaction holds %d rows, want still %d", got, count)
		}
		rowsAfter := []string{e.interactionJSON(t, earlier.id), e.interactionJSON(t, audit.id)}
		if !slices.Equal(rowsAfter, rowsBefore) {
			t.Errorf("the rows changed:\nbefore %q\n after %q", rowsBefore, rowsAfter)
		}
	})

	t.Run("person and time after a failed decision", func(t *testing.T) {
		// Its own account, so that the scenario's nw-thread-9 and nw-msg-9 are new.
		const account = "northwind-tenant-retry"
		who := newPerson("retry")
		when := 5 * time.Hour
		s.results(t, s.batch(t, kindExport, account, prompt("nw-thread-8", "nw-msg-8", who, at(when), atCheck("b9c0", labelPI))), 1)
		earlier := e.mustInteraction(t, account, "nw-thread-8", "nw-msg-8")
		if earlier.provisionalID == "" {
			t.Fatal("arranging: the export left the row without a provisional decision")
		}
		audit := prompt("nw-thread-9", "nw-msg-9", who, at(when+90*time.Second), atRead("b9c0", labelPI))

		e.authz.failWith("nw-msg-9", codes.Unavailable)
		failed := s.batch(t, kindAudit, account, audit)
		e.authz.answerOK("nw-msg-9")
		wantProblem(t, failed, http.StatusServiceUnavailable, "unavailable")

		mark := e.authz.mark()
		s.results(t, s.batch(t, kindAudit, account, audit), 1)

		if n := e.keyCount(t, account, "nw-thread-9", "nw-msg-9"); n != 1 {
			t.Errorf("connect.interaction holds %d rows for nw-thread-9 and nw-msg-9, want 1", n)
		}
		calls := e.authz.since(mark)
		if len(calls) != 1 {
			t.Fatalf("the fake Authorizer received %d requests on the second run, want 1", len(calls))
		}
		if got := calls[0].req.GetSupersedesId(); got != earlier.provisionalID {
			t.Errorf("supersedes_id is %q, want the provisional row's provisional_decision_id %q", got, earlier.provisionalID)
		}
		first := e.mustInteraction(t, account, "nw-thread-8", "nw-msg-8")
		second := e.mustInteraction(t, account, "nw-thread-9", "nw-msg-9")
		if first.status != "unverified" || second.status != "unverified" {
			t.Errorf("the rows are %q and %q, want both unverified", first.status, second.status)
		}
		if second.confirmedID == "" || first.confirmedID != second.confirmedID {
			t.Errorf("the rows' confirmed_decision_id are %q and %q, want the same one", first.confirmedID, second.confirmedID)
		}
	})

	t.Run("no match", func(t *testing.T) {
		mark := e.authz.mark()
		s.results(t, s.audit(t, noMatch), 1)
		row := e.mustInteraction(t, tenant, "nw-thread-20", "nw-msg-20")
		if row.status != "unmatched" || row.matchMethod != "none" {
			t.Errorf("the row is %q by %q, want unmatched by none", row.status, row.matchMethod)
		}
		calls := e.authz.since(mark)
		if len(calls) != 1 {
			t.Fatalf("the fake Authorizer received %d requests, want 1", len(calls))
		}
		if got := calls[0].req.GetSupersedesId(); got != "" {
			t.Errorf("supersedes_id is %q, want none", got)
		}
	})

	t.Run("the audit again", func(t *testing.T) {
		var ids, before []string
		for _, sent := range []interaction{noMatch, confirmedAudit} {
			row := e.mustInteraction(t, tenant, sent.ThreadRef, sent.MessageRef)
			if row.confirmedID == "" {
				t.Fatalf("%s has no confirmed_decision_id; this scenario follows \"no match\" and \"confirmed by ids\"", sent.MessageRef)
			}
			ids = append(ids, row.id)
			before = append(before, e.interactionJSON(t, row.id))
		}

		mark := e.authz.mark()
		wantStatus(t, s.audit(t, noMatch, confirmedAudit), http.StatusOK)
		if calls := e.authz.since(mark); len(calls) != 0 {
			t.Errorf("the fake Authorizer received %d requests, want none", len(calls))
		}
		for i, id := range ids {
			if got := e.interactionJSON(t, id); got != before[i] {
				t.Errorf("the row changed:\nbefore %s\n after %s", before[i], got)
			}
		}
	})
}
