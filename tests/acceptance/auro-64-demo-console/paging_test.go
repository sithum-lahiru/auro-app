//go:build acceptance

package democonsole

import (
	"net/http"
	"net/url"
	"testing"
	"time"
)

// Requirement: Paging.
func TestPaging(t *testing.T) {
	e := newEnv(t)
	auditor := e.auditor(t)

	// Next month has a partition, AURO-67's migration makes three ahead, and holds
	// no seeded row, because the seed stamps decisions inside the current month.
	from, to := monthStart(1), monthStart(2)
	window := url.Values{"from": {from.Format(time.RFC3339)}, "to": {to.Format(time.RFC3339)}}
	actor := newPrincipal(t, e.db, "agent", "Northwind Rent Arrears Agent")
	inserted := insertDecisions(t, e.db, from.Add(24*time.Hour), 120, actor)

	t.Run("following the cursor", func(t *testing.T) {
		q := cloneQuery(window)
		q.Set("limit", "50")
		var seen []decisionSummary
		for i, want := range []int{50, 50, 20} {
			p := getPage[decisionSummary](t, e, auditor, decisionsPath, q)
			if len(p.Items) != want {
				t.Fatalf("page %d holds %d items, want %d", i+1, len(p.Items), want)
			}
			seen = append(seen, p.Items...)
			if i == 2 {
				if p.NextCursor != nil {
					t.Errorf("the third page has nextCursor %q, want none", *p.NextCursor)
				}
				break
			}
			if p.NextCursor == nil {
				t.Fatalf("page %d has no nextCursor", i+1)
			}
			q.Set("cursor", *p.NextCursor)
		}
		ids := idsOf(t, seen)
		wantNoRepeats(t, "the three pages", ids)
		wantSameIDs(t, "the three pages against the 120 inserted", ids, inserted)
		wantNewestFirst(t, "the three pages", seen)
	})

	t.Run("a limit of zero", func(t *testing.T) {
		wantProblem(t, e.get(t, decisionsPath+"?limit=0", &auditor), http.StatusBadRequest, "invalid-request")
	})

	t.Run("a limit above the cap", func(t *testing.T) {
		resp := e.get(t, decisionsPath+"?limit=201", &auditor)
		wantProblem(t, resp, http.StatusBadRequest, "invalid-request")
		wantNoData(t, resp)
	})

	t.Run("a cursor Auro didn't write", func(t *testing.T) {
		wantProblem(t, e.get(t, decisionsPath+"?cursor=not-a-cursor", &auditor), http.StatusBadRequest, "invalid-request")
	})

	// Not a scenario: the requirement's sentence that limit defaults to 50.
	t.Run("the limit defaults to 50", func(t *testing.T) {
		p := getPage[decisionSummary](t, e, auditor, decisionsPath, window)
		if len(p.Items) != 50 {
			t.Errorf("the first page of 120 holds %d items with no limit, want 50", len(p.Items))
		}
		if p.NextCursor == nil {
			t.Error("the first page of 120 has no nextCursor")
		}
	})

	// Not a scenario: the requirement's sentence that every list in this change
	// refuses a limit outside 1 to 200 and a cursor Auro didn't write. AURO-85's
	// design.md also has AURO-64 lock a limit of 1,000 over HTTP.
	t.Run("every list refuses the same values", func(t *testing.T) {
		for _, list := range []struct{ name, path string }{
			{"decisions", decisionsPath},
			{"approvals", approvalsPath},
			{"evidence packs", packsPath},
		} {
			for _, query := range []string{"limit=0", "limit=201", "limit=1000", "limit=abc", "cursor=not-a-cursor"} {
				t.Run(list.name+" "+query, func(t *testing.T) {
					resp := e.get(t, list.path+"?"+query, &auditor)
					wantProblem(t, resp, http.StatusBadRequest, "invalid-request")
					wantNoData(t, resp)
				})
			}
		}
	})

	// Not a scenario: the requirement's sentence that every list pages by cursor,
	// with nextCursor absent on the last page, and the List approvals and Evidence
	// packs requirements' "newest first", by requestedAt or createdAt, then id. Two
	// rows of each share an instant, so only the id orders them.
	t.Run("approvals and evidence packs follow their cursor", func(t *testing.T) {
		now := time.Now().UTC().Truncate(time.Second)
		ago := []time.Duration{3 * time.Hour, 2 * time.Hour, 2 * time.Hour}

		var cancelled []string
		for _, d := range ago {
			cancelled = append(cancelled, insertApproval(t, e.db, approvalRow{
				status: "cancelled", requestedAt: now.Add(-d), expiresAt: now.Add(-d + time.Hour), actorID: actor,
			}))
		}
		approvals := walkPages[approvalSummary](t, e, auditor, approvalsPath, url.Values{"status": {"cancelled"}}, 2)
		ids := idsOf(t, approvals)
		wantNoRepeats(t, "the cancelled approvals", ids)
		wantSameIDs(t, "the cancelled approvals", ids,
			allStrings(t, e.db, `SELECT id::text FROM approvals.approval WHERE status = 'cancelled'`))
		wantNewestFirst(t, "the cancelled approvals", approvals)
		for _, id := range cancelled {
			if !containsID(ids, id) {
				t.Errorf("the cancelled approval %s isn't listed", id)
			}
		}

		for _, d := range ago {
			insertPack(t, e.db, packRow{status: "queued", createdAt: now.Add(-d)})
		}
		packs := walkPages[evidencePack](t, e, auditor, packsPath, nil, 2)
		ids = idsOf(t, packs)
		wantNoRepeats(t, "the evidence packs", ids)
		wantSameIDs(t, "the evidence packs", ids, allStrings(t, e.db, `SELECT id::text FROM evidence.pack`))
		wantNewestFirst(t, "the evidence packs", packs)
	})
}
