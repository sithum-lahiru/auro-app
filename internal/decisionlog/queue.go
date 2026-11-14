package decisionlog

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// Queue holds the hook's records until they're written, so the hook answers
// without the database (ADR-021, ADR-023). One Run writes them in order.
type Queue struct {
	write func(context.Context, Record) error
	log   *slog.Logger

	mu    sync.Mutex
	ring  []Record
	head  int // the oldest record not yet written
	count int
	wake  chan struct{}

	tries int // writes of the oldest record so far; only Run touches it

	// How long a failed write waits before its next try, at first and at most,
	// and how long Run keeps writing once its context ends. Tests shorten them.
	backoff, maxBackoff, drain time.Duration
}

// NewQueue holds up to size records for one writer.
func NewQueue(w *Writer, size int, log *slog.Logger) *Queue {
	return newQueue(func(ctx context.Context, rec Record) error { return w.Append(ctx, rec, nil) }, size, log)
}

func newQueue(write func(context.Context, Record) error, size int, log *slog.Logger) *Queue {
	return &Queue{
		write: write, log: log, ring: make([]Record, size), wake: make(chan struct{}, 1),
		backoff: 100 * time.Millisecond, maxBackoff: 5 * time.Second, drain: 10 * time.Second,
	}
}

// Enqueue takes a record to write later. It returns false when the queue is
// full, and never blocks.
func (q *Queue) Enqueue(rec Record) bool {
	q.mu.Lock()
	full := q.count == len(q.ring)
	if !full {
		q.ring[(q.head+q.count)%len(q.ring)] = rec
		q.count++
	}
	q.mu.Unlock()
	if full {
		q.log.LogAttrs(context.Background(), slog.LevelError, "decisionlog.queue_full",
			slog.String("decision_id", rec.Decision.ID.String()))
		return false
	}
	select {
	case q.wake <- struct{}{}:
	default:
	}
	return true
}

// Oldest returns when the oldest record not yet written was decided, and
// false when every record is written. Readiness reads it (decision 13).
func (q *Queue) Oldest() (time.Time, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.count == 0 {
		return time.Time{}, false
	}
	return q.ring[q.head].At, true
}

// Run writes queued records in order until ctx ends, then for up to 10 more
// seconds. It retries a failed write, drops a row the database refuses for
// its data, and logs how many records it left (decision 10).
func (q *Queue) Run(ctx context.Context) error {
	q.writeUntil(ctx, false)

	drainCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), q.drain)
	defer cancel()
	q.writeUntil(drainCtx, true)

	if _, left := q.peek(); left > 0 {
		q.log.LogAttrs(context.Background(), slog.LevelError, "decisionlog.records_lost", slog.Int("count", left))
	}
	return nil
}

// writeUntil writes records in order until ctx ends, or, when draining, until
// none is left. A record leaves the queue only once it's written or dropped.
func (q *Queue) writeUntil(ctx context.Context, draining bool) {
	wait := q.backoff
	for ctx.Err() == nil {
		rec, n := q.peek()
		if n == 0 {
			if draining {
				return
			}
			select {
			case <-q.wake:
			case <-ctx.Done():
			}
			continue
		}

		err := q.write(ctx, rec)
		q.tries++
		if err != nil && ctx.Err() != nil {
			return // it ended mid-write, so the drain tries the record again
		}
		code := sqlstate(err)
		switch {
		case err == nil, q.tries > 1 && ownRow(err):
			// A retry that meets its own row was written by an earlier try
			// whose answer was lost.
		case strings.HasPrefix(code, "22") || strings.HasPrefix(code, "23"):
			// The database refuses the row for its data, so no retry can write
			// it, and it mustn't stop the records behind it.
			q.log.LogAttrs(ctx, slog.LevelError, "decisionlog.record_dropped",
				slog.String("decision_id", rec.Decision.ID.String()), slog.String("sqlstate", code))
		default:
			q.log.LogAttrs(ctx, slog.LevelError, "decisionlog.write_failed",
				slog.String("decision_id", rec.Decision.ID.String()), slog.String("sqlstate", code))
			select {
			case <-time.After(wait):
			case <-ctx.Done():
			}
			wait = min(2*wait, q.maxBackoff)
			continue
		}
		q.pop()
		wait = q.backoff
	}
}

func (q *Queue) peek() (Record, int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.ring[q.head], q.count
}

func (q *Queue) pop() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.ring[q.head] = Record{}
	q.head = (q.head + 1) % len(q.ring)
	q.count--
	q.tries = 0
}

// sqlstate is a Postgres error's code, and "" for an error with none, such as
// a lost connection.
func sqlstate(err error) string {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		return pg.Code
	}
	return ""
}

// ownRow is a unique violation on the table's primary key, (at, id), the only
// unique key decisions.decision has. A record's at and id are its own, so on a
// retry the row is the one an earlier try wrote.
func ownRow(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505" && strings.HasSuffix(pg.ConstraintName, "_pkey")
}
