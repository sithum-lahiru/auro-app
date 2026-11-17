package approvals

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// A hung query ends its tick at the step's deadline, rather than holding the
// lock for good, and the notifier keeps the lock for the next tick.
func TestATickStepHasADeadline(t *testing.T) {
	d := dbtest.New(t)
	pool := d.PoolAs(t, "auro_registry")
	var out bytes.Buffer
	n := &Notifier{
		Service: NewService(pool, time.Now), Pool: pool,
		Logger: slog.New(slog.NewJSONHandler(&out, nil)),
		within: 200 * time.Millisecond,
	}
	t.Cleanup(n.release)

	// Another session holds the table, so Expire's update waits on it.
	block, err := d.Pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = block.Rollback(context.Background()) }()
	if _, err := block.Exec(t.Context(), `LOCK TABLE approvals.approval IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}

	started := time.Now()
	held, err := n.Once(t.Context())
	if took := time.Since(started); took > 5*time.Second {
		t.Fatalf("the tick took %s, want it ended near its 200 ms step", took)
	}
	if !held || err == nil {
		t.Errorf("held %v, err %v; want the lock held and the tick failed", held, err)
	}
	if !strings.Contains(out.String(), `"error_kind":"expire"`) {
		t.Errorf("want an approvals.tick_failed line for expire, got %s", out.String())
	}

	if err := block.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	if held, err := n.Once(t.Context()); !held || err != nil {
		t.Errorf("after the table is free: held %v, err %v; want the lock still held and the tick fine", held, err)
	}
}
