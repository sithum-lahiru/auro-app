//go:build acceptance

package candecide

import (
	"net/http"
	"net/url"
	"slices"
	"testing"
)

// Requirement: Whether the signed-in person can decide an approval.
//
// The subtests share one seeded database, except "a decided approval" and
// "pending, past its expiry", which change scene 4's approval and so take one of
// their own. Scene 4's pool was written by the seed, so Maya Chen joining
// finance-leads in "the actor" and "the person acted for" doesn't change it.
func TestWhetherTheSignedInPersonCanDecideAnApproval(t *testing.T) {
	e := newEnv(t)
	jordan := e.signIn(t, keyJordan, "approver")
	maya := e.signIn(t, keyMaya, "admin")

	t.Run("someone in the pool", func(t *testing.T) {
		got := e.listed(t, jordan, nil, e.scene4)
		e.wantCanDecide(t, "scene 4's approval, listed for Jordan Blake", got, e.scene4, true)
	})

	t.Run("an admin outside the group", func(t *testing.T) {
		if slices.Contains(e.activePeople(t, keyFinanceLeads), keyMaya) {
			t.Fatalf("setup: Maya Chen is an active member of %s on the seeded database, want her outside it", keyFinanceLeads)
		}
		got := e.listed(t, maya, nil, e.scene4)
		e.wantCanDecide(t, "scene 4's approval, listed for Maya Chen", got, e.scene4, false)
	})

	t.Run("the actor", func(t *testing.T) {
		e.joinGroup(t, keyMaya, keyFinanceLeads)
		o := e.opening()
		o.ActorID = e.ids.jordan
		id := e.open(t, o)
		e.wantInPool(t, id, e.ids.maya, keyMaya)

		e.wantCanDecide(t, "the approval Jordan Blake asked for, listed for Jordan", e.listed(t, jordan, nil, id), id, false)
		e.wantCanDecide(t, "the approval Jordan Blake asked for, listed for Maya Chen", e.listed(t, maya, nil, id), id, true)
	})

	t.Run("the person acted for", func(t *testing.T) {
		e.joinGroup(t, keyMaya, keyFinanceLeads)
		o := e.opening()
		mayaID := e.ids.maya
		o.OnBehalfOfID = &mayaID
		id := e.open(t, o)
		e.wantInPool(t, id, e.ids.jordan, keyJordan)

		e.wantCanDecide(t, "the intake agent's approval for Maya Chen, listed for Maya", e.listed(t, maya, nil, id), id, false)
		e.wantCanDecide(t, "the intake agent's approval for Maya Chen, listed for Jordan Blake", e.listed(t, jordan, nil, id), id, true)
	})

	t.Run("a decided approval", func(t *testing.T) {
		fresh := newEnv(t)
		jordan := fresh.signIn(t, keyJordan, "approver")

		resp := fresh.post(t, approvalPath(fresh.scene4, "approve"), jordan, []byte(`{}`))
		fresh.wantOK(t, "Jordan Blake's approve of scene 4's approval", resp)
		answer := object(t, "the approve response", resp.body)
		if answer["status"] != "approved" {
			t.Fatalf("setup: the approve response's status is %s, want approved:\n%s", describe(answer["status"]), resp.body)
		}
		fresh.wantCanDecide(t, "the approve response", answer, fresh.scene4, false)

		got := fresh.listed(t, jordan, url.Values{"status": {"approved"}}, fresh.scene4)
		fresh.wantCanDecide(t, "scene 4's approval, listed with status=approved for Jordan Blake", got, fresh.scene4, false)
	})

	t.Run("pending, past its expiry", func(t *testing.T) {
		fresh := newEnv(t)
		jordan := fresh.signIn(t, keyJordan, "approver")
		fresh.expireWithoutSweep(t, fresh.scene4)

		got := fresh.listed(t, jordan, nil, fresh.scene4)
		if got["status"] != "pending" {
			t.Errorf("scene 4's approval is listed with status %s, want pending", describe(got["status"]))
		}
		fresh.wantCanDecide(t, "scene 4's approval, a minute past its expiry, listed for Jordan Blake", got, fresh.scene4, false)
	})

	t.Run("the decision detail", func(t *testing.T) {
		decision := e.pendingDecisionOf(t, e.scene4)
		jordanAdmin := e.signIn(t, keyJordan, "admin")

		for _, reader := range []struct {
			who  string
			s    session
			want bool
		}{
			{"Jordan Blake", jordanAdmin, true},
			{"Maya Chen", maya, false},
		} {
			what := "scene 4's pending decision, read by " + reader.who
			resp := e.get(t, decisionsPath+"/"+decision, reader.s)
			e.wantOK(t, what, resp)
			detail := object(t, what, resp.body)
			approval, ok := detail["approval"].(map[string]any)
			if !ok {
				t.Errorf("%s has approval %s, want scene 4's approval %s", what, describe(detail["approval"]), e.scene4)
				continue
			}
			if !sameID(approval["id"], e.scene4) {
				t.Errorf("%s has approval.id %s, want scene 4's approval %s", what, describe(approval["id"]), e.scene4)
			}
			e.wantCanDecide(t, what+": its approval", approval, e.scene4, reader.want)
		}
	})

	t.Run("still refused", func(t *testing.T) {
		resp := e.post(t, approvalPath(e.scene4, "approve"), maya, []byte(`{}`))
		wantProblem(t, "Maya Chen's approve of scene 4's approval", resp, http.StatusForbidden, "not-an-approver")
		if got := e.statusOf(t, e.scene4); got != "pending" {
			t.Errorf("scene 4's approval is %s after Maya Chen's approve, want still pending", got)
		}
	})
}
