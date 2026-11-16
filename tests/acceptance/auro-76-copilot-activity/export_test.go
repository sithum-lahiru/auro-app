//go:build acceptance

package copilotactivity

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Type-B-Digital/auro/internal/generated/authorizerpb"
)

// Requirement: An exported interaction is recorded once and decided once.
func TestAnExportedInteractionIsRecordedOnceAndDecidedOnce(t *testing.T) {
	e := newEnv(t, nil)
	s := e.serve(t)
	maya := person("nw-oid-maya")
	first := prompt("nw-thread-1", "nw-msg-1", maya, at(0), atCheck("a1b2", labelPI))

	t.Run("a new interaction", func(t *testing.T) {
		mark := e.authz.mark()
		got := s.results(t, s.export(t, first), 1)[0]
		if got.Status != "provisional" {
			t.Errorf("the result's status is %q, want provisional", got.Status)
		}
		if got.DecisionID == "" {
			t.Error("the result has no decisionId")
		}
		if n := e.keyCount(t, tenant, "nw-thread-1", "nw-msg-1"); n != 1 {
			t.Errorf("connect.interaction holds %d rows for nw-thread-1 and nw-msg-1, want 1", n)
		}
		row := e.mustInteraction(t, tenant, "nw-thread-1", "nw-msg-1")
		if row.matchMethod != "none" {
			t.Errorf("match_method is %q, want none", row.matchMethod)
		}
		if row.provisionalID != got.DecisionID {
			t.Errorf("provisional_decision_id is %q, want the result's decisionId %q", row.provisionalID, got.DecisionID)
		}
		if calls := e.authz.since(mark); len(calls) != 1 {
			t.Errorf("the fake Authorizer received %d requests, want exactly 1", len(calls))
		}
	})

	t.Run("what Decide names is committed first", func(t *testing.T) {
		stranger := newPerson("committed")
		if n := e.identityCount(t, stranger.Issuer, stranger.Subject); n != 0 {
			t.Fatalf("arranging: %d identities already match the person", n)
		}
		mark := e.authz.mark()
		resp := s.export(t, prompt("nw-thread-3", "nw-msg-3", stranger, at(time.Hour), atCheck("c3d4", labelPI)))
		calls := e.authz.since(mark)
		if len(calls) != 1 {
			t.Fatalf("the fake Authorizer received %d requests, want 1:\n%s", len(calls), resp.body)
		}
		call := calls[0]
		if behalf := call.req.GetOnBehalfOf(); behalf.GetSubject() != stranger.Subject {
			t.Fatalf("the request's on_behalf_of subject is %q, want the new person's", behalf.GetSubject())
		}
		if call.unseen != nil {
			t.Errorf("when the fake Authorizer got the request, its own connection couldn't see what it names: %v", call.unseen)
		}
		wantStatus(t, resp, http.StatusOK)
	})

	t.Run("what Decide is asked", func(t *testing.T) {
		calls := e.authz.callsFor("nw-msg-1")
		if len(calls) == 0 {
			t.Fatal("the fake Authorizer has no request for nw-msg-1; this scenario reads the one \"a new interaction\" caused")
		}
		req := calls[0].req
		row := e.mustInteraction(t, tenant, "nw-thread-1", "nw-msg-1")

		if got := req.GetEntryPoint(); got != authorizerpb.EntryPoint_ENTRY_POINT_CONNECT {
			t.Errorf("entry_point is %s, want ENTRY_POINT_CONNECT", got)
		}
		if got := req.GetKind(); got != authorizerpb.Kind_KIND_OBSERVATION {
			t.Errorf("kind is %s, want KIND_OBSERVATION", got)
		}
		if got := req.GetIdentification(); got != authorizerpb.Identification_IDENTIFICATION_OBSERVED {
			t.Errorf("identification is %s, want IDENTIFICATION_OBSERVED", got)
		}
		if got := req.GetAction(); got != authorizerpb.Action_ACTION_READ {
			t.Errorf("action is %s, want ACTION_READ", got)
		}
		wantPrincipal(t, "actor", req.GetActor(), authorizerpb.PrincipalType_PRINCIPAL_TYPE_VENDOR_AGENT, copilotIssuer, copilotSubject)
		wantPrincipal(t, "on_behalf_of", req.GetOnBehalfOf(), authorizerpb.PrincipalType_PRINCIPAL_TYPE_PERSON, maya.Issuer, maya.Subject)
		wantDataSource(t, req, applicantFiles)
		if got, want := labelsOf(req), []string{labelOf(tenant, labelPI)}; !slices.Equal(got, want) {
			t.Errorf("the labels are %q, want %q", got, want)
		}
		if got := req.GetRefs()["thread"]; got != "nw-thread-1" {
			t.Errorf("refs.thread is %q, want nw-thread-1", got)
		}
		if got := req.GetRefs()["message"]; got != "nw-msg-1" {
			t.Errorf("refs.message is %q, want nw-msg-1", got)
		}
		if got := req.GetInteractionId(); got != row.id {
			t.Errorf("interaction_id is %q, want the row's id %q", got, row.id)
		}
		if got := req.GetSupersedesId(); got != "" {
			t.Errorf("supersedes_id is %q, want none", got)
		}
	})

	t.Run("repeated labels", func(t *testing.T) {
		items := make([]item, 32)
		for i := range items {
			items[i] = atCheck(fmt.Sprintf("nw-ref-%02d-%s", i, randomHex(4)), labelPI)
		}
		read := prompt("nw-thread-2", "nw-msg-2", maya, at(2*time.Hour), items...)
		read.AppClass = "word"
		mark := e.authz.mark()
		s.results(t, s.export(t, read), 1)

		calls := e.authz.since(mark)
		if len(calls) != 1 {
			t.Fatalf("the fake Authorizer received %d requests, want 1", len(calls))
		}
		req := calls[0].req
		if got, want := labelsOf(req), []string{labelOf(tenant, labelPI)}; !slices.Equal(got, want) {
			t.Errorf("the labels are %q, want exactly %q", got, want)
		}
		if got, want := refKeys(req), []string{"app_class", "message", "thread"}; !slices.Equal(got, want) {
			t.Errorf("refs has the keys %q, want exactly %q", got, want)
		}
		if got := req.GetRefs()["app_class"]; got != "word" {
			t.Errorf("refs.app_class is %q, want word", got)
		}
		findings := findingsText(t, req)
		if strings.Contains(findings, labelPI) {
			t.Error("findings holds a label id")
		}
		for _, it := range items {
			if strings.Contains(findings, it.Ref) {
				t.Errorf("findings holds the item ref %s", it.Ref)
			}
		}
	})

	t.Run("the same interaction again", func(t *testing.T) {
		before := e.mustInteraction(t, tenant, "nw-thread-1", "nw-msg-1")
		if before.provisionalID == "" {
			t.Fatal("this scenario follows \"a new interaction\", which left nw-msg-1 undecided")
		}
		mark := e.authz.mark()
		wantStatus(t, s.export(t, first), http.StatusOK)

		if n := e.keyCount(t, tenant, "nw-thread-1", "nw-msg-1"); n != 1 {
			t.Errorf("connect.interaction holds %d rows for nw-thread-1 and nw-msg-1, want 1", n)
		}
		if after := e.mustInteraction(t, tenant, "nw-thread-1", "nw-msg-1"); after.provisionalID != before.provisionalID {
			t.Errorf("provisional_decision_id changed from %q to %q", before.provisionalID, after.provisionalID)
		}
		if calls := e.authz.since(mark); len(calls) != 0 {
			t.Errorf("the fake Authorizer received %d more requests, want none", len(calls))
		}
	})

	t.Run("an unknown person", func(t *testing.T) {
		stranger := newPerson("unknown")
		if n := e.identityCount(t, stranger.Issuer, stranger.Subject); n != 0 {
			t.Fatalf("arranging: %d identities already match the person", n)
		}
		s.results(t, s.export(t, prompt("nw-thread-4", "nw-msg-4", stranger, at(3*time.Hour), atCheck("e5f6", ""))), 1)

		var principalID, principalType, principalSource, kind string
		err := e.db.Pool.QueryRow(t.Context(), `
			SELECT p.id::text, p.type::text, p.source::text, i.kind
			FROM registry.principal_identity i
			JOIN registry.principal p ON p.id = i.principal_id
			WHERE i.issuer = $1 AND i.subject = $2`, stranger.Issuer, stranger.Subject).Scan(
			&principalID, &principalType, &principalSource, &kind)
		if err != nil {
			t.Fatalf("no identity for the person's issuer and subject: %v", err)
		}
		if principalType != "person" || principalSource != "observed" {
			t.Errorf("the principal is a %s %s, want an observed person", principalSource, principalType)
		}
		if kind != "oidc" {
			t.Errorf("the identity's kind is %q, want oidc", kind)
		}
		if row := e.mustInteraction(t, tenant, "nw-thread-4", "nw-msg-4"); row.personID != principalID {
			t.Errorf("the interaction's person_id is %q, want the new principal %q", row.personID, principalID)
		}
	})

	t.Run("a person the Authorizer recorded first", func(t *testing.T) {
		stranger := newPerson("recorded")
		principalID := e.observedPerson(t, stranger)
		people := e.personCount(t)

		s.results(t, s.export(t, prompt("nw-thread-6", "nw-msg-6", stranger, at(4*time.Hour), atCheck("a7b8", ""))), 1)
		if row := e.mustInteraction(t, tenant, "nw-thread-6", "nw-msg-6"); row.personID != principalID {
			t.Errorf("the interaction's person_id is %q, want the existing principal %q", row.personID, principalID)
		}
		if after := e.personCount(t); after != people {
			t.Errorf("registry.principal holds %d people, want still %d", after, people)
		}
	})

	t.Run("no mapped resource", func(t *testing.T) {
		mark := e.authz.mark()
		email := item{Ref: "c9d0", LabelAtCheck: labelPI}
		s.results(t, s.export(t, prompt("nw-thread-7", "nw-msg-7", maya, at(5*time.Hour), email)), 1)

		calls := e.authz.since(mark)
		if len(calls) != 1 {
			t.Fatalf("the fake Authorizer received %d requests, want 1", len(calls))
		}
		if res := calls[0].req.GetResource(); res != nil {
			t.Errorf("the request has resource %s %q, want none", res.GetType(), res.GetKey())
		}
		if _, ok := e.interaction(t, tenant, "nw-thread-7", "nw-msg-7"); !ok {
			t.Error("the interaction isn't recorded")
		}
	})

	t.Run("the resource is the first item that has one", func(t *testing.T) {
		mark := e.authz.mark()
		email := item{Ref: "e1f2", LabelAtCheck: labelGeneral}
		file := atCheck("a3b4", "")
		s.results(t, s.export(t, prompt("nw-thread-8", "nw-msg-8", maya, at(6*time.Hour), email, file)), 1)

		calls := e.authz.since(mark)
		if len(calls) != 1 {
			t.Fatalf("the fake Authorizer received %d requests, want 1", len(calls))
		}
		wantDataSource(t, calls[0].req, applicantFiles)
	})

	t.Run("an export after its audit", func(t *testing.T) {
		stranger := newPerson("audit-first")
		audited := prompt("nw-thread-5", "nw-msg-5", stranger, at(7*time.Hour), atRead("c5d6", ""))
		s.results(t, s.audit(t, audited), 1)
		before := e.mustInteraction(t, tenant, "nw-thread-5", "nw-msg-5")
		if before.status != "unmatched" || before.confirmedID == "" || before.provisionalID != "" {
			t.Fatalf("arranging: the audit left the row %q with confirmed %q and provisional %q, want unmatched, set and unset",
				before.status, before.confirmedID, before.provisionalID)
		}

		exported := prompt("nw-thread-5", "nw-msg-5", stranger, at(7*time.Hour), atCheck("c5d6", labelPI))
		mark := e.authz.mark()
		wantStatus(t, s.export(t, exported), http.StatusOK)

		if calls := e.authz.since(mark); len(calls) != 0 {
			t.Errorf("the fake Authorizer received %d requests, want none", len(calls))
		}
		after := e.mustInteraction(t, tenant, "nw-thread-5", "nw-msg-5")
		if after.status != "unmatched" {
			t.Errorf("the row's status is %q, want still unmatched", after.status)
		}
		if after.provisionalID != "" {
			t.Errorf("the row has provisional_decision_id %q, want none", after.provisionalID)
		}
		if after.confirmedID != before.confirmedID {
			t.Errorf("confirmed_decision_id changed from %q to %q", before.confirmedID, after.confirmedID)
		}
		if !itemsHold(t, after.items, "label_at_check", labelPI) {
			t.Errorf("no item holds label_at_check %s: %s", labelPI, after.items)
		}
	})
}
