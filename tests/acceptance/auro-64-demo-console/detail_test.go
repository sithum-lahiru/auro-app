//go:build acceptance

package democonsole

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// getDetail wants a 200 with a DecisionDetail for id, whose history and
// dataClasses are arrays and whose failure is there.
func getDetail(t *testing.T, e *env, s session, id string) decisionDetail {
	t.Helper()
	resp := e.get(t, decisionsPath+"/"+id, &s)
	wantStatus(t, resp, http.StatusOK)
	wantMediaType(t, resp, "application/json")
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(resp.body, &raw); err != nil {
		t.Fatalf("the detail of %s isn't a JSON object: %v\n%s", id, err, resp.body)
	}
	wantArray(t, "the detail's history", raw["history"])
	wantArray(t, "the detail's dataClasses", raw["dataClasses"])
	var d decisionDetail
	if err := json.Unmarshal(resp.body, &d); err != nil {
		t.Fatalf("the detail of %s has the wrong shape: %v\n%s", id, err, resp.body)
	}
	if !sameID(d.ID, id) {
		t.Errorf("asked for %s, got the detail of %s", id, d.ID)
	}
	if d.Failure == nil {
		t.Errorf("the detail of %s has no failure flag", id)
	}
	return d
}

// pendingDecision is a seeded pending decision and the approval it links to.
type pendingDecision struct {
	id, approvalID, status, actorID string
	expiresAt                       time.Time
}

// Requirement: One decision in detail.
func TestOneDecisionInDetail(t *testing.T) {
	e := newEnv(t)
	auditor := e.auditor(t)

	t.Run("a pending decision and its approval", func(t *testing.T) {
		rows := collect(t, e.db, func(row pgx.CollectableRow) (pendingDecision, error) {
			var p pendingDecision
			err := row.Scan(&p.id, &p.approvalID, &p.status, &p.expiresAt, &p.actorID)
			return p, err
		}, `
			SELECT d.id::text, a.id::text, a.status, a.expires_at, a.actor_id::text
			FROM decisions.decision d
			JOIN approvals.approval a ON a.id = d.approval_id
			WHERE d.result = 'pending' AND d.id::text = ANY($1)`, e.seededDecisions)
		if len(rows) == 0 {
			t.Fatal("the seed has no pending decision linked to an approval")
		}
		for _, row := range rows {
			got := getDetail(t, e, auditor, row.id)
			what := "decision " + row.id + "'s "
			if got.Result != "pending" {
				t.Errorf("%sresult is %q, want pending", what, got.Result)
			}
			if got.ApprovalID == nil || !sameID(*got.ApprovalID, row.approvalID) {
				t.Errorf("%sapprovalId is %s, want %s", what, show(got.ApprovalID), row.approvalID)
			}
			if got.Approval == nil {
				t.Errorf("%sapproval is absent, want approval %s", what, row.approvalID)
				continue
			}
			if !sameID(got.Approval.ID, row.approvalID) {
				t.Errorf("%sapproval.id is %s, want %s", what, got.Approval.ID, row.approvalID)
			}
			if got.Approval.Status != row.status {
				t.Errorf("%sapproval.status is %q, want %q", what, got.Approval.Status, row.status)
			}
			wantInstant(t, what+"approval.expiresAt", got.Approval.ExpiresAt, row.expiresAt)
			wantRef(t, what+"approval.actor", got.Approval.Actor, row.actorID)
		}
	})

	t.Run("a corrected observation", func(t *testing.T) {
		actor := newPrincipal(t, e.db, "agent", "Northwind Tenancy Copilot")
		now := time.Now().UTC()
		chain := []decisionRow{
			{at: now.Add(-3 * time.Hour), result: "deny"},
			{at: now.Add(-2 * time.Hour), result: "deny"},
			{at: now.Add(-time.Hour), result: "allow"},
		}
		var ids []string
		for _, row := range chain {
			row.entryPoint, row.kind, row.identification, row.actorID = "connect", "observation", "observed", actor
			if len(ids) > 0 {
				row.supersedesID = ids[len(ids)-1]
			}
			ids = append(ids, insertDecision(t, e.db, row))
		}

		got := getDetail(t, e, auditor, ids[2])
		history := idsOf(t, got.History)
		if !slices.EqualFunc(history, ids[:2], sameID) {
			t.Errorf("history is %q, want the earlier rows of the chain, oldest first: %q", history, ids[:2])
		}
	})

	t.Run("an unknown id", func(t *testing.T) {
		resp := e.get(t, decisionsPath+"/"+newID(), &auditor)
		wantProblem(t, resp, http.StatusNotFound, "not-found")
		wantNoData(t, resp)
	})

	// Not a scenario: the requirement's sentence that history holds "the earlier
	// pending row when the decision closes an approval". Both rows carry the
	// approval's id, as docs/data-model.md has it.
	t.Run("the pending row an approval closed", func(t *testing.T) {
		actor := newPrincipal(t, e.db, "agent", "Northwind Repairs Agent")
		approver := newPrincipal(t, e.db, "person", "Northwind Housing Manager")
		now := time.Now().UTC().Truncate(time.Microsecond)
		decidedAt := now.Add(-90 * time.Minute)
		pendingID := newID()
		approval := insertApproval(t, e.db, approvalRow{
			status: "approved", requestedAt: now.Add(-2 * time.Hour), expiresAt: now.Add(time.Hour),
			decidedAt: &decidedAt, decidedByID: approver, actorID: actor, pendingDecisionID: pendingID,
		})
		insertDecision(t, e.db, decisionRow{
			id: pendingID, at: now.Add(-2 * time.Hour), result: "pending", actorID: actor, approvalID: approval,
		})
		allowed := insertDecision(t, e.db, decisionRow{
			at: now.Add(-time.Hour), result: "allow", actorID: actor, approvalID: approval,
		})

		got := getDetail(t, e, auditor, allowed)
		if history := idsOf(t, got.History); !slices.EqualFunc(history, []string{pendingID}, sameID) {
			t.Errorf("history is %q, want the pending row %s", history, pendingID)
		}
		if got.Approval == nil {
			t.Fatalf("approval is absent, want approval %s", approval)
		}
		if !sameID(got.Approval.ID, approval) || got.Approval.Status != "approved" {
			t.Errorf("approval is %s %q, want %s approved", got.Approval.ID, got.Approval.Status, approval)
		}
	})

	// Not a scenario: the requirement's list of what a detail adds to the summary,
	// with hash and prevHash as lower-case hex.
	t.Run("the detail's own fields", func(t *testing.T) {
		actor := newPrincipal(t, e.db, "agent", "Northwind Lettings Agent")
		person := newPrincipal(t, e.db, "person", "Northwind Tenant Liaison")
		resource := newResource(t, e.db, "Northwind Tenancy Assistant")
		routed := newResource(t, e.db, "Northwind Tenancy Assistant, private")
		apply := newApply(t, e.db)
		hash := sha256.Sum256([]byte("northwind acceptance record"))
		prev := sha256.Sum256([]byte("northwind acceptance previous record"))
		latency := int32(42)
		id := insertDecision(t, e.db, decisionRow{
			identification: "asserted", actorID: actor, onBehalfOfID: person,
			resourceID: resource, routedToID: routed, dataClasses: []string{"pii", "internal"},
			applyID: apply, latencyMs: &latency, failure: true, hash: hash[:], prevHash: prev[:],
		})

		got := getDetail(t, e, auditor, id)
		if got.Identification != "asserted" {
			t.Errorf("identification is %q, want asserted", got.Identification)
		}
		wantRef(t, "actor", got.Actor, actor)
		wantRef(t, "onBehalfOf", got.OnBehalfOf, person)
		wantRef(t, "resource", got.Resource, resource)
		wantRef(t, "routedTo", got.RoutedTo, routed)
		if got.ApplyID == nil || !sameID(*got.ApplyID, apply) {
			t.Errorf("applyId is %s, want %s", show(got.ApplyID), apply)
		}
		if got.LatencyMs == nil || *got.LatencyMs != 42 {
			t.Errorf("latencyMs is %s, want 42", show(got.LatencyMs))
		}
		if got.Failure != nil && !*got.Failure {
			t.Error("failure is false, want true")
		}
		if classes := slices.Sorted(slices.Values(got.DataClasses)); !slices.Equal(classes, []string{"internal", "pii"}) {
			t.Errorf("dataClasses is %q, want pii and internal", got.DataClasses)
		}
		for _, c := range []struct {
			name string
			got  *string
			want []byte
		}{
			{"hash", got.Hash, hash[:]},
			{"prevHash", got.PrevHash, prev[:]},
		} {
			if want := hex.EncodeToString(c.want); c.got == nil || *c.got != want {
				t.Errorf("%s is %s, want the lower-case hex %s", c.name, show(c.got), want)
			}
		}
		if len(got.History) != 0 {
			t.Errorf("history holds %d rows, want none for a decision with no chain", len(got.History))
		}
		if got.Approval != nil || got.ApprovalID != nil {
			t.Error("a decision with no approval carries one")
		}
	})
}
