//go:build acceptance

package democonsole

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

const approvalsPath = "/api/v1/approvals"

// pendingApproval is a seeded pending approval, with what the inbox shows of it.
type pendingApproval struct {
	id, actorID, action string
	actorName           *string
	resourceID          *string
	ruleID, ruleKey     *string
	expiresAt           time.Time
}

// Requirement: List approvals.
func TestListApprovals(t *testing.T) {
	e := newEnv(t)
	approver := e.approver(t)

	t.Run("the pending inbox", func(t *testing.T) {
		rows := collect(t, e.db, func(row pgx.CollectableRow) (pendingApproval, error) {
			var p pendingApproval
			err := row.Scan(&p.id, &p.actorID, &p.actorName, &p.action, &p.resourceID, &p.ruleID, &p.ruleKey, &p.expiresAt)
			return p, err
		}, `
			SELECT a.id::text, a.actor_id::text, p.display_name, a.action::text,
			       a.resource_id::text, a.rule_id::text, r.key, a.expires_at
			FROM approvals.approval a
			JOIN registry.principal p ON p.id = a.actor_id
			LEFT JOIN registry.rule r ON r.id = a.rule_id
			WHERE a.status = 'pending' AND a.id::text = ANY($1)`, e.seededApprovals)
		if len(rows) == 0 {
			t.Fatal("the seed has no pending approval")
		}

		items := listAll[approvalSummary](t, e, approver, approvalsPath, nil)
		byID := map[string]approvalSummary{}
		for _, item := range items {
			if item.Status != "pending" {
				t.Errorf("approval %s has status %q, want only pending ones with no status filter", item.ID, item.Status)
			}
			byID[strings.ToLower(item.ID)] = item
		}
		wantNewestFirst(t, "the pending inbox", items)

		shown := false
		for _, row := range rows {
			item, ok := byID[strings.ToLower(row.id)]
			if !ok {
				t.Errorf("the seeded pending approval %s isn't listed", row.id)
				continue
			}
			what := "approval " + row.id + "'s "
			wantRef(t, what+"actor", item.Actor, row.actorID)
			if item.Actor != nil {
				wantOptional(t, what+"actor.displayName", item.Actor.DisplayName, row.actorName)
			}
			if item.Action != row.action {
				t.Errorf("%saction is %q, want %q", what, item.Action, row.action)
			}
			if row.resourceID == nil {
				if item.Resource != nil {
					t.Errorf("%sresource is %s, want it absent", what, item.Resource.ID)
				}
			} else {
				wantRef(t, what+"resource", item.Resource, *row.resourceID)
			}
			switch {
			case row.ruleID == nil && item.Rule != nil:
				t.Errorf("%srule is %q, want it absent", what, item.Rule.Key)
			case row.ruleID != nil && item.Rule == nil:
				t.Errorf("%srule is absent, want %q", what, *row.ruleKey)
			case row.ruleID != nil && (!sameID(item.Rule.ID, *row.ruleID) || item.Rule.Key != *row.ruleKey):
				t.Errorf("%srule is %s %q, want %s %q", what, item.Rule.ID, item.Rule.Key, *row.ruleID, *row.ruleKey)
			}
			wantInstant(t, what+"expiresAt", item.ExpiresAt, row.expiresAt)
			if row.resourceID != nil && row.ruleID != nil {
				shown = true
			}
		}
		if !shown {
			t.Error("no seeded pending approval has a resource and a rule, so the inbox can't show them")
		}
	})

	t.Run("decided approvals", func(t *testing.T) {
		actor := newPrincipal(t, e.db, "agent", "Northwind Repairs Agent")
		tenant := newPrincipal(t, e.db, "person", "Northwind Tenancy Officer")
		decider := newPrincipal(t, e.db, "person", "Northwind Housing Manager")
		now := time.Now().UTC().Truncate(time.Microsecond)
		decidedAt := now.Add(-30 * time.Minute)
		approved := insertApproval(t, e.db, approvalRow{
			status: "approved", requestedAt: now.Add(-time.Hour), expiresAt: now.Add(time.Hour),
			decidedAt: &decidedAt, decidedByID: decider, actorID: actor, onBehalfOfID: tenant,
		})
		pending := insertApproval(t, e.db, approvalRow{
			status: "pending", requestedAt: now.Add(-20 * time.Minute), expiresAt: now.Add(time.Hour), actorID: actor,
		})

		items := listAll[approvalSummary](t, e, approver, approvalsPath, url.Values{"status": {"approved"}})
		var found *approvalSummary
		for i, item := range items {
			if item.Status != "approved" {
				t.Errorf("approval %s has status %q, want only approved ones", item.ID, item.Status)
			}
			if sameID(item.ID, pending) {
				t.Errorf("the pending approval %s is listed under status=approved", pending)
			}
			if sameID(item.ID, approved) {
				found = &items[i]
			}
		}
		if found == nil {
			t.Fatalf("the approved approval %s isn't listed", approved)
		}
		if found.DecidedAt == nil {
			t.Error("decidedAt is absent")
		} else {
			wantInstant(t, "decidedAt", *found.DecidedAt, decidedAt)
		}
		wantRef(t, "decidedBy", found.DecidedBy, decider)
		wantRef(t, "onBehalfOf", found.OnBehalfOf, tenant)
	})

	t.Run("an auditor reads approvals", func(t *testing.T) {
		s := e.auditor(t)
		wantStatus(t, e.get(t, approvalsPath, &s), http.StatusOK)
	})
}
