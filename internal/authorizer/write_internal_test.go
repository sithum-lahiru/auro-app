package authorizer

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/decisionlog"
	"github.com/Type-B-Digital/auro/internal/policy"
)

// recorder is the log and the hook's queue, counting what each was asked.
type recorder struct{ appended, enqueued int }

func (r *recorder) Append(context.Context, decisionlog.Record, func(pgx.Tx, decisionlog.Resolved) error) error {
	r.appended++
	return nil
}

func (r *recorder) Enqueue(decisionlog.Record) bool {
	r.enqueued++
	return true
}

// Decide never sends a hook row with a before step, so this calls write
// directly: such a row is refused, not queued with its step dropped.
func TestWriteRefusesAQueuedRowWithABeforeStep(t *testing.T) {
	rec := &recorder{}
	s := New(Config{Log: rec, Deferred: rec})
	hook := policy.Request{EntryPoint: policy.EntryPointHook}
	step := func(pgx.Tx, decisionlog.Resolved) error { return nil }

	if queued, err := s.write(t.Context(), hook, decisionlog.Record{}, step); !errors.Is(err, errQueuedBefore) || queued {
		t.Errorf("a hook row with a step: got queued %t and %v, want errQueuedBefore", queued, err)
	}
	if rec.enqueued != 0 || rec.appended != 0 {
		t.Errorf("queued %d and appended %d rows, want neither", rec.enqueued, rec.appended)
	}
	// Its own recorder, so a broken guard above doesn't fail this case too.
	plain := &recorder{}
	s = New(Config{Log: plain, Deferred: plain})
	if queued, err := s.write(t.Context(), hook, decisionlog.Record{}, nil); err != nil || !queued || plain.enqueued != 1 || plain.appended != 0 {
		t.Errorf("a hook row without one: got queued %t and %v, with %d queued and %d appended, want it queued once", queued, err, plain.enqueued, plain.appended)
	}
}
