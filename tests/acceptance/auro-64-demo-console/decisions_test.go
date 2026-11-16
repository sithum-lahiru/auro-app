//go:build acceptance

package democonsole

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

const decisionsPath = "/api/v1/decisions"

// latestInWindow is what the list holds with no filters: every row of the last 30
// days that no other row supersedes.
func latestInWindow(t *testing.T, d *dbtest.DB) []string {
	t.Helper()
	return allStrings(t, d, `
		SELECT d.id::text FROM decisions.decision d
		WHERE d."at" >= now() - interval '30 days' AND d."at" < now()
		  AND NOT EXISTS (SELECT 1 FROM decisions.decision s WHERE s.supersedes_id = d.id)`)
}

// namedDecision is a seeded gateway decision with a winning rule, and the names
// the registry holds for what it refers to.
type namedDecision struct {
	id, reason, actorID string
	actorName           *string
	ruleID, ruleKey     string
	ruleDescription     *string
	policyID, policyKey *string
}

// Requirement: List decisions.
func TestListDecisions(t *testing.T) {
	e := newEnv(t)
	auditor := e.auditor(t)

	t.Run("all three entry points", func(t *testing.T) {
		items := listAll[decisionSummary](t, e, auditor, decisionsPath, nil)
		for _, want := range []string{"gateway", "hook", "connect"} {
			if !slices.ContainsFunc(items, func(d decisionSummary) bool { return d.EntryPoint == want }) {
				t.Errorf("no item has entryPoint %s", want)
			}
		}
		wantNewestFirst(t, "the decision list", items)
	})

	t.Run("names, not just ids", func(t *testing.T) {
		rows := collect(t, e.db, func(row pgx.CollectableRow) (namedDecision, error) {
			var n namedDecision
			err := row.Scan(&n.id, &n.reason, &n.actorID, &n.actorName,
				&n.ruleID, &n.ruleKey, &n.ruleDescription, &n.policyID, &n.policyKey)
			return n, err
		}, `
			SELECT d.id::text, d.reason, d.actor_id::text, p.display_name,
			       r.id::text, r.key, r.description, pol.id::text, pol.key
			FROM decisions.decision d
			JOIN registry.principal p ON p.id = d.actor_id
			JOIN registry.rule r ON r.id = d.winning_rule_id
			LEFT JOIN registry.policy pol ON pol.id = d.winning_policy_id
			WHERE d.entry_point = 'gateway' AND d.id::text = ANY($1)
			  AND d."at" >= now() - interval '30 days' AND d."at" < now()
			  AND NOT EXISTS (SELECT 1 FROM decisions.decision s WHERE s.supersedes_id = d.id)`,
			e.seededDecisions)
		if len(rows) == 0 {
			t.Fatal("the seed has no gateway decision with a winning rule in the last 30 days")
		}

		items := map[string]decisionSummary{}
		for _, item := range listAll[decisionSummary](t, e, auditor, decisionsPath, url.Values{"entryPoint": {"gateway"}}) {
			items[strings.ToLower(item.ID)] = item
		}
		named := false
		for _, row := range rows {
			item, ok := items[strings.ToLower(row.id)]
			if !ok {
				t.Errorf("the seeded gateway decision %s isn't listed", row.id)
				continue
			}
			what := "decision " + row.id + "'s "
			wantRef(t, what+"actor", item.Actor, row.actorID)
			if item.Actor != nil {
				wantOptional(t, what+"actor.displayName", item.Actor.DisplayName, row.actorName)
			}
			if item.Rule == nil {
				t.Errorf("%srule is absent, want %s", what, row.ruleKey)
			} else {
				if !sameID(item.Rule.ID, row.ruleID) || item.Rule.Key != row.ruleKey {
					t.Errorf("%srule is %s %q, want %s %q", what, item.Rule.ID, item.Rule.Key, row.ruleID, row.ruleKey)
				}
				wantOptional(t, what+"rule.description", item.Rule.Description, row.ruleDescription)
			}
			switch {
			case row.policyID == nil && item.Policy != nil:
				t.Errorf("%spolicy is %q, want it absent", what, item.Policy.Key)
			case row.policyID != nil && item.Policy == nil:
				t.Errorf("%spolicy is absent, want %q", what, *row.policyKey)
			case row.policyID != nil && (!sameID(item.Policy.ID, *row.policyID) || item.Policy.Key != *row.policyKey):
				t.Errorf("%spolicy is %s %q, want %s %q", what, item.Policy.ID, item.Policy.Key, *row.policyID, *row.policyKey)
			}
			if item.Reason != row.reason {
				t.Errorf("%sreason is %q, want the stored %q", what, item.Reason, row.reason)
			}
			if row.actorName != nil && row.ruleDescription != nil && row.policyKey != nil {
				named = true
			}
		}
		if !named {
			t.Error("no seeded gateway decision with a winning rule has an actor with a display name, a rule " +
				"with a description and a policy, so no item can carry all of actor.displayName, rule.key, " +
				"rule.description, policy.key and the reason")
		}
	})

	t.Run("a superseded observation is hidden", func(t *testing.T) {
		actor := newPrincipal(t, e.db, "agent", "Northwind Tenancy Copilot")
		now := time.Now().UTC()
		first := insertDecision(t, e.db, decisionRow{
			at: now.Add(-2 * time.Hour), entryPoint: "connect", kind: "observation",
			identification: "observed", result: "deny", actorID: actor,
		})
		later := insertDecision(t, e.db, decisionRow{
			at: now.Add(-time.Hour), entryPoint: "connect", kind: "observation",
			identification: "observed", result: "allow", actorID: actor, supersedesID: first,
		})

		ids := idsOf(t, listAll[decisionSummary](t, e, auditor, decisionsPath, nil))
		if !containsID(ids, later) {
			t.Errorf("the later row %s isn't listed", later)
		}
		if containsID(ids, first) {
			t.Errorf("the superseded row %s is listed", first)
		}
		wantNoRepeats(t, "the decision list", ids)
		wantSameIDs(t, "the decision list against the latest row of each chain in the last 30 days",
			ids, latestInWindow(t, e.db))
	})

	t.Run("filter by entry point and result", func(t *testing.T) {
		actor := newPrincipal(t, e.db, "person", "Northwind Housing Officer")
		now := time.Now().UTC()
		hookDeny := insertDecision(t, e.db, decisionRow{at: now.Add(-50 * time.Minute), entryPoint: "hook", result: "deny", actorID: actor})
		hookAllow := insertDecision(t, e.db, decisionRow{at: now.Add(-49 * time.Minute), entryPoint: "hook", result: "allow", actorID: actor})
		gatewayDeny := insertDecision(t, e.db, decisionRow{at: now.Add(-48 * time.Minute), entryPoint: "gateway", result: "deny", actorID: actor})

		items := listAll[decisionSummary](t, e, auditor, decisionsPath, url.Values{"entryPoint": {"hook"}, "result": {"deny"}})
		for _, item := range items {
			if item.EntryPoint != "hook" || item.Result != "deny" {
				t.Errorf("decision %s has entryPoint %s and result %s, want hook and deny", item.ID, item.EntryPoint, item.Result)
			}
		}
		ids := idsOf(t, items)
		if !containsID(ids, hookDeny) {
			t.Errorf("the hook deny %s isn't listed", hookDeny)
		}
		for _, id := range []string{hookAllow, gatewayDeny} {
			if containsID(ids, id) {
				t.Errorf("%s is listed, but it isn't a hook deny", id)
			}
		}
	})

	t.Run("an unknown filter value", func(t *testing.T) {
		resp := e.get(t, decisionsPath+"?result=maybe", &auditor)
		wantProblem(t, resp, http.StatusBadRequest, "invalid-request")
		wantNoData(t, resp)
	})

	// Not a scenario: the requirement's sentence that from is 30 days before now
	// and to is now when they are absent.
	t.Run("the window defaults to the last 30 days", func(t *testing.T) {
		actor := newPrincipal(t, e.db, "person", "Northwind Lettings Officer")
		now := time.Now().UTC()
		tooOld := insertDecision(t, e.db, decisionRow{at: now.Add(-31 * 24 * time.Hour), actorID: actor})
		inside := insertDecision(t, e.db, decisionRow{at: now.Add(-29 * 24 * time.Hour), actorID: actor})
		future := insertDecision(t, e.db, decisionRow{at: now.Add(time.Hour), actorID: actor})

		ids := idsOf(t, listAll[decisionSummary](t, e, auditor, decisionsPath, nil))
		if !containsID(ids, inside) {
			t.Errorf("the decision of 29 days ago, %s, isn't listed", inside)
		}
		if containsID(ids, tooOld) {
			t.Errorf("the decision of 31 days ago, %s, is listed", tooOld)
		}
		if containsID(ids, future) {
			t.Errorf("the decision an hour from now, %s, is listed", future)
		}
	})

	// Not a scenario: the requirement's sentence that the list filters by kind.
	t.Run("filter by kind", func(t *testing.T) {
		actor := newPrincipal(t, e.db, "agent", "Northwind Maintenance Agent")
		now := time.Now().UTC()
		observation := insertDecision(t, e.db, decisionRow{
			at: now.Add(-40 * time.Minute), entryPoint: "connect", kind: "observation",
			identification: "observed", actorID: actor,
		})
		decision := insertDecision(t, e.db, decisionRow{at: now.Add(-39 * time.Minute), entryPoint: "connect", actorID: actor})

		items := listAll[decisionSummary](t, e, auditor, decisionsPath, url.Values{"kind": {"observation"}})
		for _, item := range items {
			if item.Kind != "observation" {
				t.Errorf("decision %s has kind %s, want observation", item.ID, item.Kind)
			}
		}
		ids := idsOf(t, items)
		if !containsID(ids, observation) {
			t.Errorf("the observation %s isn't listed", observation)
		}
		if containsID(ids, decision) {
			t.Errorf("the decision %s is listed under kind=observation", decision)
		}
	})
}
