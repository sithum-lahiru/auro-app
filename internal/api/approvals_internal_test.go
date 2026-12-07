package api

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/approvals"
	"github.com/Type-B-Digital/auro/internal/auth"
	"github.com/Type-B-Digital/auro/internal/registry"
)

// approvalSummary carries the approver group and canDecide across, and leaves
// approverGroup out for an approval opened before AURO-238.
func TestApprovalSummaryMapsTheGroupAndCanDecide(t *testing.T) {
	name := "Finance leads"
	group := registry.GroupRef{ID: uuid.Must(uuid.NewV7()), Key: "finance-leads", DisplayName: &name}

	got := approvalSummary(approvals.Summary{ApproverGroup: &group, CanDecide: true})
	if g := got.ApproverGroup; g == nil || g.Id != group.ID || g.Key != "finance-leads" || g.DisplayName == nil || *g.DisplayName != name {
		t.Errorf("approverGroup is %+v, want %+v", g, group)
	}
	if !got.CanDecide {
		t.Error("canDecide is false, want true")
	}

	before := approvalSummary(approvals.Summary{})
	if before.ApproverGroup != nil || before.CanDecide {
		t.Errorf("an approval with no group has approverGroup %+v and canDecide %t, want nil and false", before.ApproverGroup, before.CanDecide)
	}
}

// viewer is the session's principal at the server's clock, and with no
// session it fails closed rather than reading for nobody.
func TestTheViewerIsTheSessionsPrincipal(t *testing.T) {
	at := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	s := &Server{now: func() time.Time { return at }}
	jordan := uuid.Must(uuid.NewV7())

	v, err := s.viewer(withSession(t.Context(), auth.Session{PrincipalID: jordan}))
	if err != nil || v.PrincipalID != jordan || !v.At.Equal(at) {
		t.Errorf("the viewer is %+v, %v, want %s at %s", v, err, jordan, at)
	}
	if _, err := s.viewer(t.Context()); err == nil {
		t.Error("a read with no session has a viewer, want an error")
	}
}
