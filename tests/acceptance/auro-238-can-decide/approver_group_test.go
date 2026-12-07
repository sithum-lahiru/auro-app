//go:build acceptance

package candecide

import (
	"slices"
	"testing"
)

// Requirement: The approver group on an approval.
//
// The requirement's sentence gives a GroupRef the group's id, key and
// displayName, so wherever a scenario names the group's key the test also wants
// finance-leads' id beside it.
func TestTheApproverGroupOnAnApproval(t *testing.T) {
	e := newEnv(t)
	jordan := e.signIn(t, keyJordan, "approver")

	t.Run("the seeded approval", func(t *testing.T) {
		got := e.listed(t, jordan, nil, e.scene4)
		e.wantFinanceLeads(t, "scene 4's approval", got, financeLeadsName)
	})

	t.Run("opened by the Authorizer", func(t *testing.T) {
		id := e.open(t, e.opening())
		got := e.listed(t, jordan, nil, id)
		e.wantFinanceLeads(t, "the approval Open opened with Approvers "+keyFinanceLeads, got, "")
	})

	t.Run("opened before", func(t *testing.T) {
		id := e.insertFromBefore(t)
		got := e.listed(t, jordan, nil, id)
		if v, present := got["approverGroup"]; present {
			t.Errorf("the approval with no approver_group_id has the property approverGroup, %s, want none", describe(v))
		}
		e.wantCanDecide(t, "the approval with no approver_group_id, listed for Jordan Blake", got, id, true)
	})

	t.Run("in the contract", func(t *testing.T) {
		summary := jsonSchema(t, "ApprovalSummary.json")
		props, ok := summary["properties"].(map[string]any)
		if !ok {
			t.Fatalf("ApprovalSummary.json's properties are %s, want an object", describe(summary["properties"]))
		}
		required := stringList(summary["required"])

		canDecide, present := props["canDecide"]
		switch shape, _ := canDecide.(map[string]any); {
		case !present:
			t.Error("ApprovalSummary.json has no canDecide property")
		case shape["type"] != "boolean":
			t.Errorf("ApprovalSummary.json's canDecide is %s, want a boolean", describe(canDecide))
		}
		if !slices.Contains(required, "canDecide") {
			t.Errorf("ApprovalSummary.json requires %q, want canDecide among them", required)
		}

		group, present := props["approverGroup"]
		switch {
		case !present:
			t.Error("ApprovalSummary.json has no approverGroup property")
		case !refersTo(group, "GroupRef.json"):
			t.Errorf("ApprovalSummary.json's approverGroup is %s, want a reference to GroupRef.json", describe(group))
		}
		if slices.Contains(required, "approverGroup") {
			t.Errorf("ApprovalSummary.json requires approverGroup, want it optional")
		}

		ref := jsonSchema(t, "GroupRef.json")
		refRequired := stringList(ref["required"])
		for _, name := range []string{"id", "key"} {
			if !slices.Contains(refRequired, name) {
				t.Errorf("GroupRef.json requires %q, want %s among them", refRequired, name)
			}
		}
	})
}
