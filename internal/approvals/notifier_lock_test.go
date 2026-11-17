package approvals_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/approvals"
)

// logs is a log buffer safe for a notifier's goroutine.
type logs struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *logs) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *logs) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

func (l *logs) events(t *testing.T, msg string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for line := range strings.Lines(l.String()) {
		var e map[string]any
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatalf("a log line isn't JSON: %q", line)
		}
		if e["msg"] == msg {
			out = append(out, e)
		}
	}
	return out
}

// notifier is a Notifier on f's database with a lock pool of its own, as a
// replica has, logging to l.
func (f *fixture) notifier(t *testing.T, sender approvals.Sender, l *logs) *approvals.Notifier {
	t.Helper()
	n := &approvals.Notifier{
		Service: f.svc, Pool: f.d.PoolAs(t, "auro_registry"), Every: 20 * time.Millisecond,
		Logger: slog.New(slog.NewJSONHandler(l, nil)), PublicURL: "https://auro.northwind.test",
	}
	if sender != nil {
		n.Sender = sender
	}
	return n
}

func mustOnce(t *testing.T, n *approvals.Notifier) {
	t.Helper()
	held, err := n.Once(t.Context())
	if err != nil || !held {
		t.Fatalf("Once: held %v, err %v", held, err)
	}
}

func TestNotifierExpires(t *testing.T) {
	t.Run("no sender expires and writes no card", func(t *testing.T) {
		f := newFixture(t)
		l := &logs{}
		n := f.notifier(t, nil, l)
		due := f.open(t, time.Hour)
		open := f.open(t, 24*time.Hour)
		f.clock.Add(2 * time.Hour)
		mustOnce(t, n)
		if f.status(t, due) != "expired" || f.status(t, open) != "pending" {
			t.Errorf("statuses %s and %s, want expired and pending", f.status(t, due), f.status(t, open))
		}
		if lines := l.events(t, "approvals.expired"); len(lines) != 1 || lines[0]["count"] != float64(1) {
			t.Errorf("approvals.expired lines: %v, want one with count 1", lines)
		}
		if n := f.count(t, `SELECT count(*) FROM approvals.notification WHERE approval_id = ANY($1)`, []uuid.UUID{due, open}); n != 0 {
			t.Errorf("%d notification rows without a sender, want none", n)
		}
	})

}

func TestOneNotifierHoldsTheLock(t *testing.T) {
	t.Run("two notifiers, and the second takes over when the first stops", func(t *testing.T) {
		f := newFixture(t)
		first, second := f.notifier(t, nil, &logs{}), f.notifier(t, nil, &logs{})
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() { done <- first.Run(ctx) }()

		deadline := time.Now().Add(5 * time.Second)
		for first.LastTick().IsZero() {
			if time.Now().After(deadline) {
				t.Fatal("the first notifier never ticked")
			}
			time.Sleep(5 * time.Millisecond)
		}
		if held, err := second.Once(t.Context()); held || err != nil {
			t.Fatalf("the second notifier: held %v, err %v, want the lock refused while the first runs", held, err)
		}
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Errorf("Run returned %v, want context.Canceled", err)
		}
		if held, err := second.Once(t.Context()); !held || err != nil {
			t.Errorf("after the first stopped, the second: held %v, err %v, want the lock", held, err)
		}
	})

	t.Run("a lost connection gives the lock up, and it's taken again", func(t *testing.T) {
		f := newFixture(t)
		l := &logs{}
		n := f.notifier(t, nil, l)
		mustOnce(t, n)
		var pid int
		if err := f.d.Pool.QueryRow(t.Context(), `SELECT pid FROM pg_locks WHERE locktype = 'advisory' AND granted`).Scan(&pid); err != nil {
			t.Fatalf("find the lock's session: %v", err)
		}
		f.exec(t, `SELECT pg_terminate_backend($1, 5000)`, pid) // waits for the session to end, and its lock with it
		mustOnce(t, n)
		var held []any
		for _, line := range l.events(t, "approvals.notifier_lock") {
			held = append(held, line["held"])
		}
		if len(held) != 3 || held[0] != true || held[1] != false || held[2] != true {
			t.Errorf("approvals.notifier_lock lines held %v, want taken, lost, taken again", held)
		}
	})
}
