package approvals

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"
)

// A stalled notifier is logged, not failed (unit test): Watch logs once in each
// of the second and third minutes that LastTick stays at its start, and not in
// the first. It touches nothing else, so /healthz is unchanged by it.
func TestWatchLogsAStalledNotifier(t *testing.T) {
	var (
		mu  sync.Mutex
		now = time.Date(2026, 11, 17, 9, 0, 0, 0, time.UTC)
	)
	clock := func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	advance := func(d time.Duration) { mu.Lock(); now = now.Add(d); mu.Unlock() }

	var out bytes.Buffer
	minute := make(chan time.Time)
	n := &Notifier{
		Service: NewService(nil, clock),
		Logger:  slog.New(slog.NewJSONHandler(&out, nil)),
		after:   func(time.Duration) <-chan time.Time { return minute },
	}
	n.lastTick.Store(clock().UnixNano()) // a tick at the start, then none

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { n.Watch(ctx); close(done) }()

	// Each send is received only once Watch has finished the minute before, and
	// Watch returns only after the third, so the buffer is read after it's done.
	for range 3 {
		advance(time.Minute)
		minute <- clock()
	}
	cancel()
	<-done
	total := strings.Count(out.String(), `"approvals.notifier_stalled"`)

	var lines []map[string]any
	for line := range strings.Lines(out.String()) {
		var e map[string]any
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatal(err)
		}
		lines = append(lines, e)
	}
	if total != 2 || len(lines) != 2 {
		t.Fatalf("%d approvals.notifier_stalled lines in three minutes, want 2 (minutes two and three):\n%s", total, out.String())
	}
	for _, e := range lines {
		if e["since"] == nil {
			t.Errorf("a stalled line has no since: %v", e)
		}
	}
	// The first minute: 60 seconds isn't over 60, so it logged nothing; the
	// two lines are minutes two and three.
	if since, _ := time.Parse(time.RFC3339, lines[0]["since"].(string)); !since.Equal(time.Date(2026, 11, 17, 9, 0, 0, 0, time.UTC)) {
		t.Errorf("since is %v, want the last tick, 09:00", lines[0]["since"])
	}
}

// Before the first tick, Watch counts from when it started.
func TestWatchBeforeTheFirstTick(t *testing.T) {
	now := time.Date(2026, 11, 17, 9, 0, 0, 0, time.UTC)
	var out bytes.Buffer
	minute := make(chan time.Time)
	n := &Notifier{
		Service: NewService(nil, func() time.Time { return now }),
		Logger:  slog.New(slog.NewJSONHandler(&out, nil)),
		after:   func(time.Duration) <-chan time.Time { return minute },
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { n.Watch(ctx); close(done) }()
	minute <- now // no time has passed since Watch started
	cancel()
	<-done
	if strings.Contains(out.String(), "notifier_stalled") {
		t.Errorf("Watch logged a stall before any time passed:\n%s", out.String())
	}
}
