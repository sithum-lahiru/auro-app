package connect

import (
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
)

var at = time.Date(2026, 11, 6, 8, 0, 0, 0, time.UTC)

func id(n byte) uuid.UUID { return uuid.UUID{15: n} }

func set(n byte) *uuid.UUID { v := id(n); return &v }

// candidate is a provisional export row of the same person, gap from the audit.
func candidate(n byte, gap time.Duration) row {
	when := at.Add(gap)
	return row{ID: id(n), Status: "provisional", OccurredAt: &when, ProvisionalDecisionID: set(100 + n)}
}

// Every row of design.md's export table and the audit's four rules.
func TestDecideFor(t *testing.T) {
	own := id(1)
	for name, c := range map[string]struct {
		kind       string
		own        row
		candidates []row
		want       outcome
	}{
		"export: a new row is decided as provisional": {
			kind: KindInteractionExport, own: row{ID: own, Status: "provisional"},
			want: outcome{decide: true, provisional: true},
		},
		"export: a row with its provisional decision isn't decided again": {
			kind: KindInteractionExport, own: row{ID: own, Status: "provisional", ProvisionalDecisionID: set(9)},
			want: outcome{found: id(9)},
		},
		"export: an audit's row isn't decided by an export": {
			kind: KindInteractionExport, own: row{ID: own, Status: "unmatched", ConfirmedDecisionID: set(9)},
			want: outcome{found: id(9)},
		},
		"export: an audit's row whose decision failed isn't decided by an export": {
			kind: KindInteractionExport, own: row{ID: own, Status: "unmatched"},
			want: outcome{},
		},
		"rule 1: a row with a confirmed decision is unchanged": {
			kind: KindAudit, own: row{ID: own, Status: "unverified", ConfirmedDecisionID: set(9)},
			candidates: []row{candidate(2, 0)},
			want:       outcome{found: id(9)},
		},
		"rule 2: the export's row by ids supersedes its provisional decision": {
			kind: KindAudit, own: row{ID: own, Status: "provisional", ProvisionalDecisionID: set(9)},
			want: outcome{decide: true, supersedes: id(9), status: "confirmed", method: "ids", rows: []uuid.UUID{own}},
		},
		"rule 2: an export row whose decision failed supersedes nothing": {
			kind: KindAudit, own: row{ID: own, Status: "provisional"},
			want: outcome{decide: true, status: "confirmed", method: "ids", rows: []uuid.UUID{own}},
		},
		"rule 3: the one candidate within 2 minutes": {
			kind: KindAudit, own: row{ID: own, Status: "unmatched"}, candidates: []row{candidate(2, -90*time.Second)},
			want: outcome{decide: true, supersedes: id(102), status: "unverified", method: "user_time", rows: []uuid.UUID{own, id(2)}},
		},
		"rule 3: the closest of two candidates": {
			kind: KindAudit, own: row{ID: own, Status: "unmatched"},
			candidates: []row{candidate(2, -90*time.Second), candidate(3, 30*time.Second)},
			want:       outcome{decide: true, supersedes: id(103), status: "unverified", method: "user_time", rows: []uuid.UUID{own, id(3)}},
		},
		"rule 4: a tie matches neither": {
			kind: KindAudit, own: row{ID: own, Status: "unmatched"},
			candidates: []row{candidate(2, -time.Minute), candidate(3, time.Minute)},
			want:       outcome{decide: true, status: "unmatched", method: "none", rows: []uuid.UUID{own}},
		},
		"rule 4: no candidate, as for an audit with no person": {
			kind: KindAudit, own: row{ID: own, Status: "unmatched"},
			want: outcome{decide: true, status: "unmatched", method: "none", rows: []uuid.UUID{own}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			got := decideFor(c.kind, c.own, c.candidates, at)
			if got.decide != c.want.decide || got.supersedes != c.want.supersedes || got.provisional != c.want.provisional ||
				got.status != c.want.status || got.method != c.want.method || got.found != c.want.found ||
				!slices.Equal(got.rows, c.want.rows) {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}
