package decisionlog_test

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
	"github.com/Type-B-Digital/auro/internal/decisionlog"
)

// The summary's decision counts (AURO-162). Every range is in January 2026,
// which no seeded week reaches, whatever day the tests run, so each count here
// is only the test's own rows.

// routedTo is a seeded resource, standing in for where a route rule sent a call.
var routedTo = uuid.MustParse("5eed0400-0000-4000-8000-000000000004")

func TestCounts(t *testing.T) {
	d := dbtest.New(t)
	d.Seed(t)
	r := decisionlog.NewReader(d.PoolAs(t, "auro_registry"))
	count := func(from, to time.Time) decisionlog.Counts {
		t.Helper()
		n, err := r.Counts(t.Context(), from, to)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	day := func(d int) time.Time { return time.Date(2026, 1, d, 0, 0, 0, 0, time.UTC) }

	t.Run("each count's meaning", func(t *testing.T) {
		at := day(5).Add(9 * time.Hour)
		for _, e := range []entry{
			{at: at},                 // an allowed decision: all only
			{at: at, result: "deny"}, // blocked
			{at: at, kind: "observation", result: "deny"}, // flagged
			{at: at, result: "pending"},                   // pending
			{at: at, routedTo: &routedTo},                 // rerouted, allowed
			{at: at, kind: "observation"},                 // an allowed observation: all only
			{at: at, result: "deny", routedTo: &routedTo}, // blocked and rerouted
		} {
			insert(t, d, e)
		}
		got := count(day(5), day(6))
		want := decisionlog.Counts{All: 7, Blocked: 2, Rerouted: 2, Flagged: 1, Pending: 1}
		if got != want {
			t.Errorf("got %+v, want %+v", got, want)
		}
	})

	t.Run("no two counts alike", func(t *testing.T) {
		// Each count different, so two fields swapped in Counts can't pass.
		at := day(16).Add(9 * time.Hour)
		add := func(n int, e entry) {
			for range n {
				insert(t, d, e)
			}
		}
		add(1, entry{at: at, result: "deny"})                      // blocked
		add(2, entry{at: at, routedTo: &routedTo})                 // rerouted
		add(3, entry{at: at, kind: "observation", result: "deny"}) // flagged
		add(4, entry{at: at, result: "pending"})                   // pending
		want := decisionlog.Counts{All: 10, Blocked: 1, Rerouted: 2, Flagged: 3, Pending: 4}
		if got := count(day(16), day(17)); got != want {
			t.Errorf("got %+v, want %+v", got, want)
		}
	})

	t.Run("observations are neither blocked, rerouted nor pending", func(t *testing.T) {
		at := day(7).Add(9 * time.Hour)
		for _, e := range []entry{
			{at: at, kind: "observation", result: "pending"},
			{at: at, kind: "observation", routedTo: &routedTo},
		} {
			insert(t, d, e)
		}
		if got, want := count(day(7), day(8)), (decisionlog.Counts{All: 2}); got != want {
			t.Errorf("got %+v, want %+v", got, want)
		}
	})

	t.Run("decisions are never flagged", func(t *testing.T) {
		insert(t, d, entry{at: day(9).Add(9 * time.Hour), result: "deny"})
		if got, want := count(day(9), day(10)), (decisionlog.Counts{All: 1, Blocked: 1}); got != want {
			t.Errorf("got %+v, want %+v", got, want)
		}
	})

	t.Run("a superseded row", func(t *testing.T) {
		at := day(12).Add(9 * time.Hour)
		flagged := insert(t, d, entry{at: at, kind: "observation", result: "deny"})
		insert(t, d, entry{at: at.Add(time.Minute), supersedesID: &flagged})
		if got, want := count(day(12), day(13)), (decisionlog.Counts{All: 1}); got != want {
			t.Errorf("got %+v, want %+v: only the decision that superseded the observation", got, want)
		}
	})

	t.Run("a chain that leaves the range", func(t *testing.T) {
		early := insert(t, d, entry{at: day(14).Add(23 * time.Hour), result: "deny"})
		insert(t, d, entry{at: day(15).Add(time.Hour), supersedesID: &early})
		if got, want := count(day(14), day(15)), (decisionlog.Counts{}); got != want {
			t.Errorf("got %+v, want nothing: the row in range was superseded after it", got)
		}
	})

	t.Run("half-open", func(t *testing.T) {
		from, to := day(20), day(21)
		insert(t, d, entry{at: from.Add(-time.Microsecond)})
		insert(t, d, entry{at: from})
		insert(t, d, entry{at: to.Add(-time.Microsecond)})
		insert(t, d, entry{at: to})
		if got := count(from, to); got.All != 2 {
			t.Errorf("counted %d, want 2: the row at from and the one just before to, not the ones just before from or at to", got.All)
		}
	})

	t.Run("the same rows as the list", func(t *testing.T) {
		// Rows of its own, so it holds when run alone: a chain, so the list and
		// the count both have a superseded row to leave out.
		first := insert(t, d, entry{at: day(25).Add(9 * time.Hour), kind: "observation", result: "deny"})
		insert(t, d, entry{at: day(25).Add(10 * time.Hour), supersedesID: &first})
		insert(t, d, entry{at: day(26).Add(9 * time.Hour), result: "pending"})
		from, to := day(1), day(31)
		var listed int
		f := decisionlog.ListFilter{From: from, To: to, Limit: 200}
		for {
			page, next, err := r.List(t.Context(), f)
			if err != nil {
				t.Fatal(err)
			}
			listed += len(page)
			if next == nil {
				break
			}
			f.After = next
		}
		if got := count(from, to); int(got.All) != listed || listed == 0 {
			t.Errorf("counted %d, and the list holds %d", got.All, listed)
		}
	})
}
