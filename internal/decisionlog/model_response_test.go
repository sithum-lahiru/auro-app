package decisionlog_test

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
	"github.com/Type-B-Digital/auro/internal/decisionlog"
)

// The writer runs as auro_authorizer and the reader as auro_registry, so their
// grants apply. Decisions go in as the owner, through insert.
func TestAppendModelResponses(t *testing.T) {
	d := dbtest.New(t)
	d.Seed(t)
	w := decisionlog.NewWriter(d.PoolAs(t, "auro_authorizer"))
	modelX, modelY := model(t, d, "model-x"), model(t, d, "model-y")
	// The seed's case-system update_case tool (AURO-107).
	tool := uuid.MustParse("5eed0400-0000-4000-8000-00000000000a")
	// Postgres keeps microseconds.
	recent := time.Now().Add(-time.Hour).Truncate(time.Microsecond)

	t.Run("an allowed decision", func(t *testing.T) {
		id := insert(t, d, entry{at: recent, resource: &modelX})
		if n := appendOne(t, w, id, "stub-model", "stub-model-a"); n != 1 {
			t.Errorf("the writer wrote %d rows, want 1", n)
		}
		want := response{decisionAt: recent, model: modelX, requested: new("stub-model"), resolved: new("stub-model-a")}
		if got, ok := responseOf(t, d, id); !ok || got.String() != want.String() {
			t.Errorf("the row is %v (found %t), want %v", got, ok, want)
		}
	})

	for _, c := range []struct {
		name string
		e    *entry // nil for a decision the log doesn't hold
	}{
		{"a denied one", &entry{at: recent, resource: &modelX, result: "deny"}},
		{"one on the hook", &entry{at: recent, resource: &modelX, entryPoint: "hook"}},
		{"one older than a day", &entry{at: time.Now().Add(-25 * time.Hour), resource: &modelX}},
		{"one that named no model", &entry{at: recent}},
		{"a tool call", &entry{at: recent, resource: &tool}},
		{"one the log doesn't hold", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			id := uuid.Must(uuid.NewV7())
			if c.e != nil {
				id = insert(t, d, *c.e)
			}
			if n := appendOne(t, w, id, "stub-model", "stub-model-a"); n != 0 {
				t.Errorf("the writer wrote %d rows, want none", n)
			}
			if got, ok := responseOf(t, d, id); ok {
				t.Errorf("the table holds %v, want no row", got)
			}
		})
	}

	t.Run("a second report", func(t *testing.T) {
		id := insert(t, d, entry{at: recent, resource: &modelX})
		appendOne(t, w, id, "stub-model", "stub-model-a")
		if n := appendOne(t, w, id, "stub-model", "stub-model-b"); n != 0 {
			t.Errorf("the second report wrote %d rows, want none", n)
		}
		want := response{decisionAt: recent, model: modelX, requested: new("stub-model"), resolved: new("stub-model-a")}
		if got, ok := responseOf(t, d, id); !ok || got.String() != want.String() {
			t.Errorf("the row is %v (found %t), want the first report's, %v", got, ok, want)
		}
	})

	t.Run("a moved call's model", func(t *testing.T) {
		id := insert(t, d, entry{at: recent, resource: &modelX, routedTo: &modelY})
		appendOne(t, w, id, "stub-model", "stub-model-a")
		if got, ok := responseOf(t, d, id); !ok || got.model != modelY {
			t.Errorf("the row is %v (found %t), want model-y's, where the route sent the call", got, ok)
		}
	})

	t.Run("a null resolved id", func(t *testing.T) {
		id := insert(t, d, entry{at: recent, resource: &modelX})
		if n := appendOne(t, w, id, "", ""); n != 1 {
			t.Errorf("the writer wrote %d rows, want 1", n)
		}
		want := response{decisionAt: recent, model: modelX}
		if got, ok := responseOf(t, d, id); !ok || got.String() != want.String() {
			t.Errorf("the row is %v (found %t), want %v", got, ok, want)
		}
	})

	t.Run("one export counts what it wrote", func(t *testing.T) {
		a := insert(t, d, entry{at: recent, resource: &modelX})
		denied := insert(t, d, entry{at: recent, resource: &modelX, result: "deny"})
		b := insert(t, d, entry{at: recent, resource: &modelY})
		n, err := w.AppendModelResponses(t.Context(), []decisionlog.ModelResponse{
			{DecisionID: a, Resolved: "stub-model-a"},
			{DecisionID: denied, Resolved: "stub-model-a"},
			{DecisionID: a, Resolved: "stub-model-b"},
			{DecisionID: b, Resolved: "stub-model-a"},
		})
		if err != nil {
			t.Fatal(err)
		}
		if n != 2 {
			t.Errorf("the writer wrote %d rows, want 2, one for each allowed decision", n)
		}
	})

	t.Run("one export is one transaction", func(t *testing.T) {
		a := insert(t, d, entry{at: recent, resource: &modelX})
		b := insert(t, d, entry{at: recent, resource: &modelX})
		// The column's check refuses b's, so the export writes nothing.
		_, err := w.AppendModelResponses(t.Context(), []decisionlog.ModelResponse{
			{DecisionID: a, Resolved: "stub-model-a"},
			{DecisionID: b, Resolved: strings.Repeat("x", 257)},
		})
		if err == nil {
			t.Error("the writer took a resolved id of 257 characters")
		}
		if got, ok := responseOf(t, d, a); ok {
			t.Errorf("the table holds %v, want no row: the export failed", got)
		}
	})
}

func TestLatestResolved(t *testing.T) {
	d := dbtest.New(t)
	d.Seed(t)
	w := decisionlog.NewWriter(d.PoolAs(t, "auro_authorizer"))
	r := decisionlog.NewReader(d.PoolAs(t, "auro_registry"))
	at := time.Now().Add(-time.Hour).Truncate(time.Microsecond)
	decide := func(key string, at time.Time) uuid.UUID {
		m := model(t, d, key)
		return insert(t, d, entry{at: at, resource: &m})
	}
	report := func(id uuid.UUID, requested, resolved string) {
		t.Helper()
		if n := appendOne(t, w, id, requested, resolved); n != 1 {
			t.Fatalf("the writer wrote %d rows, want 1", n)
		}
	}

	// model-x: reports arriving out of their decisions' order. The later
	// decision's arrives first.
	xEarlier, xLater := decide("model-x", at), decide("model-x", at.Add(time.Minute))
	report(xLater, "stub-model", "stub-model-b")
	report(xEarlier, "stub-model", "stub-model-a")

	// model-y: two decisions at the same time. The larger id is the later
	// decision, and its report arrives first.
	lo, hi := decide("model-y", at), decide("model-y", at)
	if bytes.Compare(lo[:], hi[:]) > 0 {
		lo, hi = hi, lo
	}
	report(hi, "stub-model", "stub-model-hi")
	report(lo, "stub-model", "stub-model-lo")

	// model-c: the later decision's response named no model, so the read
	// skips it. The earlier one's report named no requested model.
	cEarlier, cLater := decide("model-c", at), decide("model-c", at.Add(time.Minute))
	report(cEarlier, "", "stub-model-c")
	report(cLater, "stub-model", "")

	// model-e: no response named a model, so it has no entry.
	report(decide("model-e", at), "stub-model", "")

	got, err := r.LatestResolved(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	want := []decisionlog.LatestModel{
		{ModelKey: "model-c", Resolved: "stub-model-c", DecisionID: cEarlier, DecidedAt: at},
		{ModelKey: "model-x", Resolved: "stub-model-b", Requested: "stub-model", DecisionID: xLater, DecidedAt: at.Add(time.Minute)},
		{ModelKey: "model-y", Resolved: "stub-model-hi", Requested: "stub-model", DecisionID: hi, DecidedAt: at},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d entries, want %d:\n got %+v\nwant %+v", len(got), len(want), got, want)
	}
	for i := range want {
		g, e := got[i], want[i]
		if g.ModelKey != e.ModelKey || g.Resolved != e.Resolved || g.Requested != e.Requested ||
			g.DecisionID != e.DecisionID || !g.DecidedAt.Equal(e.DecidedAt) {
			t.Errorf("entry %d is %+v, want %+v", i, g, e)
		}
	}
}

// model is the id of the seed's model with key.
func model(t *testing.T, d *dbtest.DB, key string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := d.Pool.QueryRow(t.Context(),
		`SELECT id FROM registry.resource WHERE type = 'model' AND key = $1`, key).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// appendOne writes one report and returns how many rows the writer says it wrote.
func appendOne(t *testing.T, w *decisionlog.Writer, id uuid.UUID, requested, resolved string) int {
	t.Helper()
	n, err := w.AppendModelResponses(t.Context(), []decisionlog.ModelResponse{
		{DecisionID: id, Requested: requested, Resolved: resolved},
	})
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// response is a row of decisions.model_response, less the time its report
// arrived.
type response struct {
	decisionAt          time.Time
	model               uuid.UUID
	requested, resolved *string
}

func (r response) String() string {
	return fmt.Sprintf("decided %s, model %s, requested %s, resolved %s",
		r.decisionAt.UTC().Format(time.RFC3339Nano), r.model, text(r.requested), text(r.resolved))
}

// text is a nullable column's value, quoted, or null.
func text(p *string) string {
	if p == nil {
		return "null"
	}
	return strconv.Quote(*p)
}

// responseOf reads a decision's row as the owner. ok is false when the table
// holds none.
func responseOf(t *testing.T, d *dbtest.DB, id uuid.UUID) (r response, ok bool) {
	t.Helper()
	err := d.Pool.QueryRow(t.Context(), `
		SELECT decision_at, model_id, requested_model, resolved_model
		FROM decisions.model_response WHERE decision_id = $1`, id).
		Scan(&r.decisionAt, &r.model, &r.requested, &r.resolved)
	if errors.Is(err, pgx.ErrNoRows) {
		return response{}, false
	}
	if err != nil {
		t.Fatal(err)
	}
	return r, true
}
