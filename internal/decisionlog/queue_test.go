package decisionlog

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Type-B-Digital/auro/internal/policy"
)

var errLost = errors.New("connection reset by peer") // no SQLSTATE

func pgError(code string) error { return &pgconn.PgError{Code: code} }

// step is one call's outcome. written means the row was written before err,
// as when the connection drops after the commit.
type step struct {
	err     error
	written bool
}

// store writes rows in memory. Each call takes the next of steps, then
// always's error once they run out. A row written before is refused as
// Postgres refuses it, on the table's own key.
type store struct {
	mu     sync.Mutex
	steps  []step
	always error
	delay  time.Duration
	rows   []uuid.UUID
}

func (s *store) write(ctx context.Context, rec Record) error {
	if s.delay > 0 {
		select {
		case <-time.After(s.delay):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if slices.Contains(s.rows, rec.Decision.ID) {
		return &pgconn.PgError{Code: "23505", ConstraintName: "decision_2026_11_pkey"}
	}
	next := step{err: s.always}
	if len(s.steps) > 0 {
		next, s.steps = s.steps[0], s.steps[1:]
	}
	if next.err == nil || next.written {
		s.rows = append(s.rows, rec.Decision.ID)
	}
	return next.err
}

func (s *store) written() []uuid.UUID {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.rows)
}

// output is the queue's log, written from Run's goroutine.
type output struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (o *output) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.b.Write(p)
}

// events is every line logged with msg.
func (o *output) events(t *testing.T, msg string) []map[string]any {
	t.Helper()
	o.mu.Lock()
	defer o.mu.Unlock()
	var out []map[string]any
	for line := range strings.Lines(o.b.String()) {
		var l map[string]any
		if err := json.Unmarshal([]byte(line), &l); err != nil {
			t.Fatal(err)
		}
		if l["msg"] == msg {
			out = append(out, l)
		}
	}
	return out
}

// run starts a queue of size over s, with short waits, and returns a stop
// that ends Run as a signal would and waits for it.
func run(t *testing.T, s *store, size int, drain time.Duration) (q *Queue, log *output, stop func()) {
	t.Helper()
	log = &output{}
	q = newQueue(s.write, size, slog.New(slog.NewJSONHandler(log, nil)))
	q.backoff, q.maxBackoff, q.drain = 5*time.Millisecond, 20*time.Millisecond, drain
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		_ = q.Run(ctx)
		close(done)
	}()
	stop = sync.OnceFunc(func() {
		cancel()
		<-done
	})
	t.Cleanup(stop)
	return q, log, stop
}

// records are n hook records, decided a millisecond apart, in order.
func records(n int) []Record {
	out := make([]Record, n)
	at := time.Date(2026, 11, 20, 9, 30, 0, 0, time.UTC)
	for i := range out {
		out[i] = Record{At: at.Add(time.Duration(i) * time.Millisecond), Decision: policy.Decision{ID: uuid.Must(uuid.NewV7())}}
	}
	return out
}

func ids(recs []Record) []uuid.UUID {
	out := make([]uuid.UUID, len(recs))
	for i, r := range recs {
		out[i] = r.Decision.ID
	}
	return out
}

func enqueue(t *testing.T, q *Queue, recs []Record) {
	t.Helper()
	for _, r := range recs {
		if !q.Enqueue(r) {
			t.Fatal("the queue refused a record it had room for")
		}
	}
}

// eventually waits up to 2 seconds for s to hold want, in order.
func eventually(t *testing.T, s *store, want []uuid.UUID) {
	t.Helper()
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if slices.Equal(s.written(), want) {
			return
		}
	}
	t.Fatalf("the rows are %v, want %v", s.written(), want)
}

func TestQueue(t *testing.T) {
	t.Run("queued", func(t *testing.T) {
		s := &store{delay: 200 * time.Millisecond}
		q, _, _ := run(t, s, 1024, time.Second)
		recs := records(1)
		start := time.Now()
		enqueue(t, q, recs)
		if took := time.Since(start); took > 50*time.Millisecond {
			t.Errorf("Enqueue took %s, want under 50 ms", took)
		}
		eventually(t, s, ids(recs))
	})

	t.Run("a full queue", func(t *testing.T) {
		q, log, _ := run(t, &store{always: errLost}, 1024, 50*time.Millisecond)
		recs := records(1025)
		enqueue(t, q, recs[:1024])
		if q.Enqueue(recs[1024]) {
			t.Fatal("the queue took a record past 1,024")
		}
		if full := log.events(t, "decisionlog.queue_full"); len(full) != 1 || full[0]["decision_id"] != recs[1024].Decision.ID.String() {
			t.Errorf("logged %v, want one queue_full naming the refused record", full)
		}
	})

	t.Run("order and retry", func(t *testing.T) {
		s := &store{steps: []step{{err: errLost}, {err: errLost}}}
		q, log, _ := run(t, s, 1024, time.Second)
		recs := records(3)
		enqueue(t, q, recs)
		eventually(t, s, ids(recs))
		if n := len(log.events(t, "decisionlog.write_failed")); n != 2 {
			t.Errorf("logged %d write_failed, want 2", n)
		}
	})

	t.Run("a failure that isn't the connection", func(t *testing.T) {
		s := &store{steps: []step{{err: pgError("57014")}, {err: pgError("57014")}}}
		q, log, _ := run(t, s, 1024, time.Second)
		recs := records(3)
		enqueue(t, q, recs)
		eventually(t, s, ids(recs))
		failed := log.events(t, "decisionlog.write_failed")
		if len(failed) != 2 || failed[0]["sqlstate"] != "57014" || failed[1]["sqlstate"] != "57014" ||
			failed[0]["decision_id"] != recs[0].Decision.ID.String() {
			t.Errorf("logged %v, want two write_failed naming the first record and 57014", failed)
		}
		if dropped := log.events(t, "decisionlog.record_dropped"); len(dropped) != 0 {
			t.Errorf("logged %v, want nothing dropped", dropped)
		}
	})

	t.Run("a failure that never clears", func(t *testing.T) {
		q, log, _ := run(t, &store{always: pgError("42501")}, 8, 50*time.Millisecond)
		recs := records(9)
		enqueue(t, q, recs[:8])
		if q.Enqueue(recs[8]) {
			t.Fatal("the queue took a record past its size")
		}
		if at, ok := q.Oldest(); !ok || !at.Equal(recs[0].At) {
			t.Errorf("Oldest is %v, %v, want the first record's time, still queued", at, ok)
		}
		if dropped := log.events(t, "decisionlog.record_dropped"); len(dropped) != 0 {
			t.Errorf("logged %v, want nothing dropped", dropped)
		}
	})

	t.Run("a row the database refuses", func(t *testing.T) {
		s := &store{steps: []step{{err: pgError("23503")}}}
		q, log, _ := run(t, s, 1024, time.Second)
		recs := records(2)
		enqueue(t, q, recs)
		eventually(t, s, ids(recs[1:]))
		if dropped := log.events(t, "decisionlog.record_dropped"); len(dropped) != 1 ||
			dropped[0]["decision_id"] != recs[0].Decision.ID.String() || dropped[0]["sqlstate"] != "23503" {
			t.Errorf("logged %v, want the first record dropped with 23503", dropped)
		}
	})

	t.Run("a retry that meets its own row", func(t *testing.T) {
		s := &store{steps: []step{{err: errLost, written: true}}}
		q, log, _ := run(t, s, 1024, time.Second)
		recs := records(2)
		enqueue(t, q, recs)
		eventually(t, s, ids(recs))
		if dropped := log.events(t, "decisionlog.record_dropped"); len(dropped) != 0 {
			t.Errorf("logged %v, want nothing dropped", dropped)
		}

		// On a first try, the same refusal is a drop like any other.
		again := records(1)
		s.mu.Lock()
		s.rows = append(s.rows, again[0].Decision.ID)
		s.mu.Unlock()
		enqueue(t, q, again)
		for deadline := time.Now().Add(2 * time.Second); len(log.events(t, "decisionlog.record_dropped")) == 0 && time.Now().Before(deadline); {
			time.Sleep(5 * time.Millisecond)
		}
		if dropped := log.events(t, "decisionlog.record_dropped"); len(dropped) != 1 || dropped[0]["sqlstate"] != "23505" {
			t.Errorf("logged %v, want a first try's 23505 dropped", dropped)
		}
	})

	t.Run("shutdown", func(t *testing.T) {
		s := &store{delay: 20 * time.Millisecond}
		q, log, stop := run(t, s, 1024, 2*time.Second)
		recs := records(5)
		enqueue(t, q, recs)
		start := time.Now()
		stop()
		// Five writes take 100 ms, and the drain ends once they're done, not
		// when its 2 seconds are up.
		if took := time.Since(start); took > time.Second {
			t.Errorf("Run returned %s after its context ended, want it soon after the last write", took)
		}
		if got := s.written(); !slices.Equal(got, ids(recs)) {
			t.Errorf("the rows are %v when Run returns, want all five in order", got)
		}
		if _, ok := q.Oldest(); ok || len(log.events(t, "decisionlog.records_lost")) != 0 {
			t.Error("a record is still queued, or lost, after the drain")
		}
	})

	t.Run("shutdown with records it can't write", func(t *testing.T) {
		q, log, stop := run(t, &store{always: errLost}, 1024, 200*time.Millisecond)
		enqueue(t, q, records(3))
		start := time.Now()
		stop()
		if took := time.Since(start); took < 200*time.Millisecond || took > time.Second {
			t.Errorf("Run returned %s after its context ended, want after the drain's 200 ms", took)
		}
		if lost := log.events(t, "decisionlog.records_lost"); len(lost) != 1 || lost[0]["count"] != float64(3) || lost[0]["level"] != "ERROR" {
			t.Errorf("logged %v, want records_lost with a count of 3", lost)
		}
	})

	t.Run("the oldest record", func(t *testing.T) {
		s := &store{always: errLost}
		q, _, _ := run(t, s, 1024, time.Second)
		if _, ok := q.Oldest(); ok {
			t.Error("an empty queue has an oldest record")
		}
		recs := records(2)
		enqueue(t, q, recs)
		if at, ok := q.Oldest(); !ok || !at.Equal(recs[0].At) {
			t.Errorf("Oldest is %v, %v, want the first record's time", at, ok)
		}
		s.mu.Lock()
		s.always = nil
		s.mu.Unlock()
		eventually(t, s, ids(recs))
		if _, ok := q.Oldest(); ok {
			t.Error("Oldest has a record after every one was written")
		}
	})
}
