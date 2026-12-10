//go:build acceptance

package agentdelegation

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/approvals"
)

// The resources the scenarios call, by registry key, and the tools' names on the
// case system.
const (
	modelX            = "model-x"
	resourceSearch    = "case-system.search-cases"
	resourceUpdate    = "case-system.update-case"
	toolSearchCases   = "search_cases"
	toolUpdateCase    = "update_case"
	reasonForbidden   = "forbidden"
	reasonNoPermit    = "no_permit"
	reasonUnknown     = "unknown_principal"
	reasonApprovalBad = "approval_invalid"
)

var (
	searchArguments = map[string]any{"query": "A-1042"}
	updateArguments = map[string]any{"case_id": "A-1042", "note": "Rent supplement approved"}
)

// modelCall is one say-hello request for model-x, what the stub upstream got for
// it, and its one decision row.
type modelCall struct {
	reply    reply
	upstream []stubRequest
	row      decisionRow
	rowOK    bool
}

func (s *stack) sayHelloAs(t *testing.T, what, token string, body map[string]any, header http.Header) modelCall {
	t.Helper()
	if body == nil {
		body = sayHello(modelX)
	}
	mark := s.settledDecisionMark(t)
	upstream := len(s.received(t, "models"))
	var c modelCall
	c.reply = s.chat(t, token, body, header)
	c.row, c.rowOK = s.oneRowWithin5s(t, what, mark, nil)
	c.upstream = s.receivedSince(t, "models", upstream)
	return c
}

// toolCall is one tools/call, the tools/call requests the stub case system got for
// it, and its one decision row.
type toolCall struct {
	reply     reply
	delivered []string
	row       decisionRow
	rowOK     bool
}

func (s *stack) callToolAs(t *testing.T, what, token, tool, resource string, arguments, meta map[string]any, header http.Header) toolCall {
	t.Helper()
	mark := s.settledDecisionMark(t)
	before := len(s.received(t, "case-system"))
	var c toolCall
	c.reply = s.callTool(t, token, tool, arguments, meta, header)
	c.row, c.rowOK = s.oneRowWithin5s(t, what, mark, forResource(resource))
	c.delivered = toolCalls(s.receivedSince(t, "case-system", before))
	return c
}

func wantStatus(t *testing.T, what string, r reply, status int) {
	t.Helper()
	if r.status != status {
		t.Errorf("%s: answered %s, want HTTP %d", what, r.show(), status)
	}
}

func wantModelError(t *testing.T, what string, r reply, typ, code string) {
	t.Helper()
	wantStatus(t, what, r, http.StatusForbidden)
	if typ != "" && r.errorField("type") != typ {
		t.Errorf("%s: error.type is %q, want %q\n%s", what, r.errorField("type"), typ, r.show())
	}
	if r.errorField("code") != code {
		t.Errorf("%s: error.code is %q, want %q\n%s", what, r.errorField("code"), code, r.show())
	}
}

func wantNoUpstream(t *testing.T, what string, got []stubRequest) {
	t.Helper()
	if len(got) != 0 {
		t.Errorf("%s: the stub upstream received %d requests, want none", what, len(got))
	}
}

func wantDelivered(t *testing.T, what, tool string, got []string, want bool) {
	t.Helper()
	has := slices.Contains(got, tool)
	if want && !has {
		t.Errorf("%s: the stub case system received no tools/call for %s; it got %q", what, tool, got)
	}
	if !want && len(got) != 0 {
		t.Errorf("%s: the stub case system received tools/call %q, want none", what, got)
	}
}

// rowWant is what a scenario says of a call's row. A field left as "-" isn't
// checked; "" means null.
type rowWant struct {
	actor, onBehalfOf, result, reasonCode, winningRule string
}

func wantRow(t *testing.T, what string, d decisionRow, w rowWant) {
	t.Helper()
	for _, f := range []struct{ name, got, want string }{
		{"actor_id", d.actor, w.actor},
		{"on_behalf_of_id", d.onBehalfOf, w.onBehalfOf},
		{"result", d.result, w.result},
		{"reason_code", d.reasonCode, w.reasonCode},
		{"winning_rule_id", d.winningRule, w.winningRule},
	} {
		if f.want == "-" || f.got == f.want {
			continue
		}
		want := "the principal or rule keyed " + f.want
		if f.want == "" {
			want = "null"
		}
		if f.name == "result" || f.name == "reason_code" {
			want = f.want
		}
		t.Errorf("%s: the row's %s is %q, want %s (row %v)", what, f.name, f.got, want, d)
	}
}

// Requirement: An agent is refused what the person it acts for may not do.
func TestAnAgentIsRefusedWhatThePersonItActsForMayNotDo(t *testing.T) {
	s := endToEnd(t)

	t.Run("the model route", func(t *testing.T) {
		c := s.sayHelloAs(t, "the model route", s.personToken(t, keyPriya, keyIntakeAgent), nil, nil)
		wantModelError(t, "the model route", c.reply, "auro_denied", reasonForbidden)
		wantNoUpstream(t, "the model route", c.upstream)
		if c.rowOK {
			wantRow(t, "the model route", c.row, rowWant{keyIntakeAgent, keyPriya, "deny", reasonForbidden, ruleNoModelX})
		}
	})

	t.Run("the same call for someone who may", func(t *testing.T) {
		c := s.sayHelloAs(t, "for maya.chen", s.personToken(t, keyMaya, keyIntakeAgent), nil, nil)
		wantStatus(t, "for maya.chen", c.reply, http.StatusOK)
		if len(c.upstream) == 0 {
			t.Errorf("for maya.chen: the stub upstream received no request")
		}
		if c.rowOK {
			wantRow(t, "for maya.chen", c.row, rowWant{keyIntakeAgent, keyMaya, "allow", "-", "-"})
		}
	})

	t.Run("the MCP route", func(t *testing.T) {
		c := s.callToolAs(t, "the MCP route", s.personToken(t, keyPriya, keyIntakeAgent),
			toolSearchCases, resourceSearch, searchArguments, nil, nil)
		if !c.reply.isError() {
			t.Errorf("the MCP route: the result isn't an error: %s", c.reply.show())
		} else if !strings.Contains(c.reply.words(), ruleNoSearch) {
			t.Errorf("the MCP route: the error's text doesn't name %s: %q", ruleNoSearch, c.reply.words())
		}
		wantDelivered(t, "the MCP route", toolSearchCases, c.delivered, false)
		if c.rowOK {
			wantRow(t, "the MCP route", c.row, rowWant{keyIntakeAgent, keyPriya, "deny", "-", ruleNoSearch})
		}
	})

	t.Run("the MCP route for someone who may", func(t *testing.T) {
		c := s.callToolAs(t, "the MCP route for maya.chen", s.personToken(t, keyMaya, keyIntakeAgent),
			toolSearchCases, resourceSearch, searchArguments, nil, nil)
		wantDelivered(t, "the MCP route for maya.chen", toolSearchCases, c.delivered, true)
		if c.rowOK {
			wantRow(t, "the MCP route for maya.chen", c.row, rowWant{"-", keyMaya, "allow", "-", "-"})
		}
	})
}

// Requirement: A person doesn't lend an agent their rights.
func TestAPersonDoesntLendAnAgentTheirRights(t *testing.T) {
	s := endToEnd(t)

	t.Run("a vendor agent calls a model for Maya", func(t *testing.T) {
		what := "the Applicant helper for maya.chen"
		c := s.sayHelloAs(t, what, s.personToken(t, keyMaya, keyApplicantHelper), nil, nil)
		wantModelError(t, what, c.reply, "", reasonNoPermit)
		wantNoUpstream(t, what, c.upstream)
		if c.rowOK {
			wantRow(t, what, c.row, rowWant{keyApplicantHelper, keyMaya, "deny", reasonNoPermit, "-"})
		}
	})

	t.Run("an approval for Maya doesn't let the agent act alone", func(t *testing.T) {
		// GIVEN: the call for Maya is held as pending, and its approval approved.
		held := s.callToolAs(t, "the call for maya.chen", s.personToken(t, keyMaya, keyIntakeAgent),
			toolUpdateCase, resourceUpdate, updateArguments, nil, nil)
		if !held.rowOK || held.row.result != "pending" || held.row.approval == "" {
			t.Fatalf("setup: update_case for maya.chen wasn't held as pending with an approval: row %v, answer %s",
				held.row, held.reply.show())
		}
		approval := s.approve(t, held.row.approval)
		retry := http.Header{"X-Auro-Approval-Token": {approval.String()}}

		alone := s.callToolAs(t, "the retry acting alone", s.validToken(t, keyIntakeAgent, nil),
			toolUpdateCase, resourceUpdate, updateArguments, nil, retry)
		if !alone.reply.isError() {
			t.Errorf("the retry acting alone: the result isn't an error: %s", alone.reply.show())
		}
		wantDelivered(t, "the retry acting alone", toolUpdateCase, alone.delivered, false)
		if s.tokenUsed(t, approval) {
			t.Errorf("the retry acting alone: approval %s's token was used, want it unused", approval)
		}
		if alone.rowOK {
			wantRow(t, "the retry acting alone", alone.row, rowWant{keyIntakeAgent, "", "deny", reasonApprovalBad, "-"})
		}

		forMaya := s.callToolAs(t, "the retry for maya.chen", s.personToken(t, keyMaya, keyIntakeAgent),
			toolUpdateCase, resourceUpdate, updateArguments, nil, retry)
		wantDelivered(t, "the retry for maya.chen", toolUpdateCase, forMaya.delivered, true)
		if forMaya.rowOK {
			wantRow(t, "the retry for maya.chen", forMaya.row, rowWant{"-", keyMaya, "allow", "-", "-"})
		}
	})
}

// approve approves a pending approval with a live token, as AURO-30's suite
// approves one: approved by Jordan Blake now, and one token row whose token_hash
// is approvals.TokenHash of its id, unused, expiring in 15 minutes.
func (s *stack) approve(t *testing.T, id string) uuid.UUID {
	t.Helper()
	parsed, err := uuid.Parse(id)
	if err != nil {
		t.Fatalf("setup: the pending row's approval_id %q isn't a UUID: %v", id, err)
	}
	s.exec(t, `
		UPDATE approvals.approval
		SET status = 'approved', decided_at = now(), decided_by_id = (SELECT id FROM registry.principal WHERE key = $2), updated_at = now()
		WHERE id = $1::uuid AND status = 'pending'`, id, keyJordan)
	hash := approvals.TokenHash(parsed)
	s.exec(t, `
		INSERT INTO approvals.token (id, approval_id, token_hash, issued_at, expires_at)
		VALUES (gen_random_uuid(), $1::uuid, $2::bytea, now(), now() + interval '15 minutes')`, id, hash[:])
	if got := s.column(t, `SELECT status FROM approvals.approval WHERE id = $1::uuid`, id); len(got) != 1 || got[0] != "approved" {
		t.Fatalf("setup: approval %s is %v after approving it, want approved", id, got)
	}
	return parsed
}

// tokenUsed reports whether an approval's token has used_at or used_by_decision_id.
func (s *stack) tokenUsed(t *testing.T, approval uuid.UUID) bool {
	t.Helper()
	got := s.column(t, `
		SELECT (used_at IS NOT NULL OR used_by_decision_id IS NOT NULL)::text
		FROM approvals.token WHERE approval_id = $1::uuid`, approval.String())
	if len(got) != 1 {
		t.Fatalf("approval %s has %d token rows, want the one it was given", approval, len(got))
	}
	return got[0] == "true"
}

// Requirement: Only the token names the person.
func TestOnlyTheTokenNamesThePerson(t *testing.T) {
	s := endToEnd(t)
	maya := personSubjects[keyMaya]

	t.Run("a person named only in headers and the body", func(t *testing.T) {
		what := "a valid token with the person in headers and the body"
		body := sayHello(modelX)
		body["user"] = maya
		c := s.sayHelloAs(t, what, s.validToken(t, keyIntakeAgent, nil), body, http.Header{
			"X-Auro-On-Behalf-Of": {keyMaya},
			"X-Auro-Person":       {maya},
		})
		if c.rowOK {
			wantRow(t, what, c.row, rowWant{keyIntakeAgent, "", "-", "-", "-"})
		}
	})

	t.Run("a header names someone else", func(t *testing.T) {
		what := "Priya's token with a header naming maya.chen"
		c := s.sayHelloAs(t, what, s.personToken(t, keyPriya, keyIntakeAgent), nil, http.Header{
			"X-Auro-On-Behalf-Of": {keyMaya},
		})
		wantModelError(t, what, c.reply, "", reasonForbidden)
		if c.rowOK {
			wantRow(t, what, c.row, rowWant{"-", keyPriya, "-", "-", ruleNoModelX})
		}
	})

	t.Run("a person named in an MCP call's _meta", func(t *testing.T) {
		what := "a valid token with the person in _meta and a header"
		c := s.callToolAs(t, what, s.validToken(t, keyIntakeAgent, nil),
			toolSearchCases, resourceSearch, searchArguments,
			map[string]any{"onBehalfOf": keyPriya},
			http.Header{"X-Auro-On-Behalf-Of": {keyPriya}})
		wantDelivered(t, what, toolSearchCases, c.delivered, true)
		if c.rowOK {
			wantRow(t, what, c.row, rowWant{"-", "", "allow", "-", "-"})
		}
	})
}

// Requirement: An agent can't act for a person Auro doesn't know.
func TestAnAgentCantActForAPersonAuroDoesntKnow(t *testing.T) {
	s := endToEnd(t)

	t.Run("an unregistered person", func(t *testing.T) {
		if got := s.column(t, `SELECT subject FROM registry.principal_identity WHERE subject = $1`, unregisteredSubject); len(got) != 0 {
			t.Fatalf("setup: the seed gives someone the subject %s", unregisteredSubject)
		}
		what := "a person's token for an unregistered subject"
		c := s.sayHelloAs(t, what, s.validToken(t, keyIntakeAgent, withSession(unregisteredSubject)), nil, nil)
		wantModelError(t, what, c.reply, "", reasonUnknown)
		wantNoUpstream(t, what, c.upstream)
		if c.rowOK {
			wantRow(t, what, c.row, rowWant{keyIntakeAgent, "-", "deny", reasonUnknown, ""})
		}
	})

	t.Run("a person's token naming an agent", func(t *testing.T) {
		if kind := s.column(t, `SELECT type::text FROM registry.principal WHERE key = $1`, keyApplicantHelper); len(kind) != 1 || kind[0] != "vendor_agent" {
			t.Fatalf("setup: the principal keyed %s is %v, want one vendor_agent", keyApplicantHelper, kind)
		}
		what := "a person's token whose sub is the Applicant helper"
		c := s.sayHelloAs(t, what, s.validToken(t, keyIntakeAgent, withSession(s.subjectOf(t, keyApplicantHelper))), nil, nil)
		wantModelError(t, what, c.reply, "", reasonUnknown)
		wantNoUpstream(t, what, c.upstream)
		if c.rowOK {
			wantRow(t, what, c.row, rowWant{keyIntakeAgent, "-", "deny", reasonUnknown, ""})
		}
	})
}
