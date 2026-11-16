//go:build acceptance

package copilotactivity

import (
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
)

// indexOne finds the index 1 as a number of its own, so 10 or 21 don't count.
var indexOne = regexp.MustCompile(`(^|[^0-9])1([^0-9]|$)`)

// Requirement: A batch Decide would refuse is refused before anything is written.
func TestABatchDecideWouldRefuseIsRefusedBeforeAnythingIsWritten(t *testing.T) {
	e := newEnv(t, nil)
	s := e.serve(t)

	t.Run("the person isn't a person", func(t *testing.T) {
		first, third := newPerson("first"), newPerson("third")
		app := &actor{Type: "app", Issuer: entraIssuer(tenant), Subject: "nw-oid-app-" + randomHex(6)}
		batch := []interaction{
			prompt("nw-thread-31", "nw-msg-31", first, at(0), atCheck("a1a1", labelPI)),
			prompt("nw-thread-32", "nw-msg-32", app, at(time.Minute), atCheck("b2b2", labelPI)),
			prompt("nw-thread-33", "nw-msg-33", third, at(2*time.Minute), atCheck("c3c3", labelPI)),
		}

		mark := e.authz.mark()
		resp := s.export(t, batch...)
		wantProblem(t, resp, http.StatusBadRequest, "invalid-request")
		detail, _ := problemOf(resp)["detail"].(string)
		if !indexOne.MatchString(detail) || !strings.Contains(detail, "person") {
			t.Errorf("the Problem's detail is %q, want it to name the index 1 and the field person", detail)
		}
		if strings.Contains(detail, app.Subject) || strings.Contains(detail, app.Issuer) {
			t.Errorf("the Problem's detail repeats a value from the request: %q", detail)
		}

		for _, sent := range batch {
			if _, ok := e.interaction(t, tenant, sent.ThreadRef, sent.MessageRef); ok {
				t.Errorf("connect.interaction has a row for %s, want none", sent.MessageRef)
			}
		}
		for _, who := range []*actor{first, app, third} {
			if n := e.identityCount(t, who.Issuer, who.Subject); n != 0 {
				t.Errorf("registry.principal_identity has %d rows for %s, want none: nothing is written", n, who.Subject)
			}
		}
		if calls := e.authz.since(mark); len(calls) != 0 {
			t.Errorf("the fake Authorizer received %d requests, want none", len(calls))
		}
	})
}

// Requirement: A failed decision stops the batch.
func TestAFailedDecisionStopsTheBatch(t *testing.T) {
	e := newEnv(t, nil)
	s := e.serve(t)

	who := newPerson("down")
	three := []interaction{
		prompt("nw-thread-42", "nw-msg-42a", who, at(time.Hour), atCheck("d4d4", labelPI)),
		prompt("nw-thread-42", "nw-msg-42b", who, at(time.Hour+time.Minute), atCheck("e5e5", labelPI)),
		prompt("nw-thread-42", "nw-msg-42c", who, at(time.Hour+2*time.Minute), atCheck("f6f6", labelPI)),
	}

	t.Run("the Authorizer refuses a request", func(t *testing.T) {
		refused := newPerson("refused")
		ref := "nw-ref-refused-" + randomHex(6)
		e.authz.failWith("nw-msg-41", codes.InvalidArgument)
		resp := s.export(t, prompt("nw-thread-41", "nw-msg-41", refused, at(0), atCheck(ref, labelPI)))
		e.authz.answerOK("nw-msg-41")

		wantProblem(t, resp, http.StatusInternalServerError, "internal")
		calls := e.authz.callsFor("nw-msg-41")
		if len(calls) != 1 || calls[0].code != codes.InvalidArgument {
			t.Fatalf("the fake Authorizer answered nw-msg-41 %d times, want once with INVALID_ARGUMENT\n%s",
				len(calls), e.authz.unseenReport())
		}
		row := e.mustInteraction(t, tenant, "nw-thread-41", "nw-msg-41")
		if row.provisionalID != "" || row.confirmedID != "" {
			t.Errorf("the row has provisional %q and confirmed %q, want no decision", row.provisionalID, row.confirmedID)
		}

		if !eventually(func() bool { return strings.Contains(normalised(s.r.output()), "invalidargument") }) {
			t.Errorf("the registry's log doesn't name the gRPC code INVALID_ARGUMENT:\n%s", s.r.tail())
		}
		out := s.r.output()
		for what, value := range map[string]string{
			"the person's subject":    refused.Subject,
			"the item's ref":          ref,
			"the label id":            labelPI,
			"a printed DecideRequest": "ENTRY_POINT_CONNECT",
		} {
			if strings.Contains(out, value) {
				t.Errorf("the registry's log holds %s, so it logged the request", what)
			}
		}
	})

	t.Run("the Authorizer is down", func(t *testing.T) {
		e.authz.failWith("nw-msg-42b", codes.Unavailable)
		resp := s.export(t, three...)
		e.authz.answerOK("nw-msg-42b")

		wantProblem(t, resp, http.StatusServiceUnavailable, "unavailable")
		if row := e.mustInteraction(t, tenant, "nw-thread-42", "nw-msg-42a"); row.provisionalID == "" {
			t.Errorf("the first interaction has no provisional_decision_id\n%s", e.authz.unseenReport())
		}
		if row := e.mustInteraction(t, tenant, "nw-thread-42", "nw-msg-42b"); row.provisionalID != "" || row.confirmedID != "" {
			t.Errorf("the second interaction has provisional %q and confirmed %q, want no decision", row.provisionalID, row.confirmedID)
		}
		if _, ok := e.interaction(t, tenant, "nw-thread-42", "nw-msg-42c"); ok {
			t.Error("the third interaction has a row, want none")
		}
	})

	t.Run("the retry", func(t *testing.T) {
		s.results(t, s.export(t, three...), 3)
		for _, sent := range three {
			if row := e.mustInteraction(t, tenant, sent.ThreadRef, sent.MessageRef); row.provisionalID == "" {
				t.Errorf("%s has no provisional_decision_id", sent.MessageRef)
			}
		}
		if calls := e.authz.callsFor("nw-msg-42a"); len(calls) != 1 {
			t.Errorf("the fake Authorizer received %d requests for the first interaction across both runs, want exactly 1", len(calls))
		}
	})
}

// normalised is s in lower case without underscores, hyphens or spaces, so that
// INVALID_ARGUMENT, InvalidArgument and invalid argument all read the same.
func normalised(s string) string {
	return strings.NewReplacer("_", "", "-", "", " ", "").Replace(strings.ToLower(s))
}
