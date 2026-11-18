//go:build acceptance

package authorizerapprovals

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/policy"
)

// Requirement: A retry that names its approval is allowed once.
func TestARetryThatNamesItsApprovalIsAllowedOnce(t *testing.T) {
	t.Run("the retry", func(t *testing.T) {
		e := newEnv(t)
		if got := queryString(t, e.db, `SELECT type::text FROM registry.principal WHERE id = $1::uuid`, e.ids.helper.String()); got != "vendor_agent" {
			t.Fatalf("setup: the Applicant helper's principal is a %s, want the seed's vendor_agent", got)
		}
		approval := e.approved(t, e.scene4Binding())
		s := e.service(e.gated(e.updates))

		// scene4's actor has type agent, as extmcp sends it.
		r := e.scene4()
		r.ApprovalToken = policy.Token(approval.String())
		d, err := decide(t, s, r)
		if !e.wantAllow(t, "the retry", d, err, approval) {
			return
		}
		used := e.wantUsedBy(t, "the retry", approval, d.ID)
		if used.usedAt != nil && !used.usedAt.Equal(e.at) {
			t.Errorf("the token's used_at is %s, want T, %s", used.usedAt, e.at)
		}
	})

	t.Run("the approval's id in upper case", func(t *testing.T) {
		e := newEnv(t)
		// An id with a letter in it, so upper-casing it changes it.
		id := newID()
		for strings.ToUpper(id.String()) == id.String() {
			id = newID()
		}
		approval := e.approvedAs(t, id, e.scene4Binding())
		s := e.service(e.gated(e.updates))

		r := e.scene4()
		r.ApprovalToken = policy.Token(strings.ToUpper(approval.String()))
		d, err := decide(t, s, r)
		if e.wantAllow(t, "the retry with the approval's id upper-cased", d, err, approval) {
			e.wantUsedBy(t, "the retry with the approval's id upper-cased", approval, d.ID)
		}
	})

	t.Run("the same token again", func(t *testing.T) {
		e := newEnv(t)
		approval := e.approved(t, e.scene4Binding())
		s := e.service(e.gated(e.updates))
		r := e.scene4()
		r.ApprovalToken = policy.Token(approval.String())

		first, err := decide(t, s, r)
		if !e.wantAllow(t, "the retry", first, err, approval) {
			return
		}
		again, err := decide(t, s, r)
		e.wantInvalid(t, "the retry decided a second time", again, err)
		e.wantUsedBy(t, "after the second retry", approval, first.ID)
	})

	t.Run("tokens that aren't valid", func(t *testing.T) {
		e := newEnv(t)
		s := e.service(e.gated(e.updates))

		// Each case names a token for an approval of its own, which must stay
		// unused, so no case leans on another's.
		type tryCase struct {
			what     string
			approval uuid.UUID
			token    string
			change   func(*policy.Request)
		}
		var cases []tryCase

		for _, c := range []struct {
			what  string
			token func(uuid.UUID) string
		}{
			{"tok-0001", func(uuid.UUID) string { return "tok-0001" }},
			{"urn:uuid: followed by the approval's id", func(id uuid.UUID) string { return "urn:uuid:" + id.String() }},
			{"the approval's id in braces", func(id uuid.UUID) string { return "{" + id.String() + "}" }},
			{"a random UUID", func(uuid.UUID) string { return uuid.NewString() }},
		} {
			approval := e.approved(t, e.scene4Binding())
			cases = append(cases, tryCase{what: c.what, approval: approval, token: c.token(approval)})
		}

		lapsed := e.approved(t, e.scene4Binding())
		e.setTokenExpiry(t, lapsed, e.at.Add(-time.Second))
		cases = append(cases, tryCase{
			what:     "the approval's id after its token's expires_at is set to T minus one second",
			approval: lapsed,
			token:    lapsed.String(),
		})
		for _, status := range []string{"pending", "denied"} {
			approval := e.approved(t, e.scene4Binding())
			e.setStatus(t, approval, status)
			cases = append(cases, tryCase{
				what:     "the approval's id when its status is " + status,
				approval: approval,
				token:    approval.String(),
			})
		}

		jordan := e.jordan.as(policy.PrincipalPerson)
		for _, c := range []struct {
			what   string
			change func(*policy.Request)
		}{
			{"the actor changed to the intake agent", func(r *policy.Request) { r.Actor = e.intake.as(policy.PrincipalAgent) }},
			{"the person changed to Jordan Blake", func(r *policy.Request) { r.OnBehalfOf = &jordan }},
			{"the person changed to none", func(r *policy.Request) { r.OnBehalfOf = nil }},
			{"the action changed to read", func(r *policy.Request) { r.Action = policy.ActionRead }},
			{"the resource changed to the tool search_cases", func(r *policy.Request) { r.Resource = caseTool(toolSearchCases) }},
			{"the person changed to someone nobody has seen", func(r *policy.Request) {
				p := unseen()
				r.OnBehalfOf = &p
			}},
		} {
			approval := e.approved(t, e.scene4Binding())
			cases = append(cases, tryCase{
				what:     "the approval's id, with " + c.what,
				approval: approval,
				token:    approval.String(),
				change:   c.change,
			})
		}

		nobody := e.approved(t, e.scene4Binding().forPerson(nil))
		cases = append(cases, tryCase{
			what:     "the approval's id, with the person changed to someone nobody has seen, against an approved approval opened with no person",
			approval: nobody,
			token:    nobody.String(),
			change: func(r *policy.Request) {
				p := unseen()
				r.OnBehalfOf = &p
			},
		})

		for _, c := range cases {
			r := e.scene4()
			r.ApprovalToken = policy.Token(c.token)
			if c.change != nil {
				c.change(&r)
			}
			d, err := decide(t, s, r)
			e.wantInvalid(t, "scene 4's request with "+c.what, d, err)
			e.wantUnused(t, c.what, c.approval)
		}
		wantNotLogged(t, e.log, "authorizer.approval_raced")
	})
}
